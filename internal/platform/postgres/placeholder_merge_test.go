package postgres_test

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
	"github.com/khordestan/anime-intelligence/internal/platform/catalogidentity"
	"github.com/khordestan/anime-intelligence/internal/platform/catalogsync"
	"github.com/khordestan/anime-intelligence/internal/platform/postgres"
	"github.com/khordestan/anime-intelligence/internal/platform/releasepush"
)

func connectMergeReviewer(t *testing.T, owner *pgx.Conn, runtimeDSN string) *pgx.Conn {
	t.Helper()
	ctx := context.Background()
	u, err := url.Parse(runtimeDSN)
	if err != nil {
		t.Fatal(err)
	}
	name := u.User.Username() + "_merge"
	role := pgx.Identifier{name}.Sanitize()
	grants, err := os.ReadFile("../../../deployments/catalog-merge-reviewer-role.sql")
	if err != nil {
		t.Fatal(err)
	}
	queueExec(t, owner, strings.ReplaceAll(string(grants), "anime_catalog_merge_reviewer", role))
	t.Cleanup(func() {
		_, _ = owner.Exec(ctx, "DROP OWNED BY "+role)
		_, _ = owner.Exec(ctx, "DROP ROLE "+role)
	})
	password, _ := u.User.Password()
	queueExec(t, owner, "ALTER ROLE "+role+" PASSWORD '"+password+"'")
	u.User = url.UserPassword(name, password)
	reviewer, err := pgx.Connect(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reviewer.Close(ctx) })
	return reviewer
}

func TestPlaceholderMergeRechecksMappingsAndPreservesPublicIdentity(t *testing.T) {
	db, owner, _, runtimeDSN := testDB(t)
	ctx := context.Background()
	reviewer := connectMergeReviewer(t, owner, runtimeDSN)
	runtime, err := pgx.Connect(ctx, runtimeDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer runtime.Close(ctx)

	const placeholder = "30000000-0000-4000-8000-000000000096"
	const survivor = "10000000-0000-4000-8000-000000000001"
	const occupied = "10000000-0000-4000-8000-000000000002"
	const mapping = "30000000-0000-4000-8000-000000000097"
	queueExec(t, owner, "INSERT INTO anime(id,canonical_title) VALUES($1,'Synthetic duplicate placeholder')", placeholder)
	queueExec(t, owner, `INSERT INTO anime_external_ids(id,anime_id,provider,external_id)
		VALUES($1,$2,'synthetic-merge-source','duplicate-one')`, mapping, placeholder)
	review := func(conn *pgx.Conn, retired string, expected []string, apply bool) ([]string, error) {
		var result []string
		err := conn.QueryRow(ctx, `SELECT ARRAY(SELECT id::text FROM unnest(public.review_catalog_placeholder_merge(
			$1::text::uuid,$2::text::uuid,$3::text[]::uuid[],'https://example.test/review/duplicate', $4)) AS id)`,
			retired, survivor, expected, apply).Scan(&result)
		return result, err
	}
	if ids, err := review(reviewer, placeholder, []string{}, false); err != nil || len(ids) != 1 || ids[0] != mapping {
		t.Fatalf("merge preview: %v %v", ids, err)
	}
	if _, err := review(runtime, placeholder, []string{mapping}, true); err == nil {
		t.Fatal("runtime role could execute a reviewed merge")
	}
	if _, err := review(reviewer, placeholder, []string{}, true); err == nil || !strings.Contains(err.Error(), "changed since review") {
		t.Fatalf("stale mapping list was accepted: %v", err)
	}
	session, err := db.Register(ctx, "merge-guard@example.test", "synthetic-placeholder-merge-password")
	if err != nil {
		t.Fatal(err)
	}
	verifyAccount(t, db, session.Token)
	repo := db.Repository(session.Token)
	if _, err := repo.Add(ctx, occupied, "PLANNING", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Add(ctx, survivor, "PLANNING", 0); err != nil {
		t.Fatal(err)
	}
	sourceEntry, err := repo.Add(ctx, placeholder, "PLANNING", 0)
	if err != nil {
		t.Fatal(err)
	}
	queueExec(t, owner, `UPDATE user_anime SET notes=CASE WHEN anime_id=$2 THEN 'Synthetic source note' ELSE 'Synthetic target note' END
		WHERE user_id=$1 AND anime_id IN ($2,$3)`, session.User.ID, placeholder, survivor)
	for _, apply := range []bool{false, true} {
		if _, err := review(reviewer, placeholder, []string{mapping}, apply); err == nil || !strings.Contains(err.Error(), "dependent records") {
			t.Fatalf("merge with duplicate owner tracker state, apply=%t: %v", apply, err)
		}
	}
	var retained int
	if err := owner.QueryRow(ctx, `SELECT count(*) FROM user_anime
		WHERE user_id=$1 AND (
			(anime_id=$2 AND notes='Synthetic source note') OR
			(anime_id=$3 AND notes='Synthetic target note')
		)`, session.User.ID, placeholder, survivor).Scan(&retained); err != nil || retained != 2 {
		t.Fatalf("rejected merge did not preserve both exact owner notes: count=%d err=%v", retained, err)
	}
	if removed, err := repo.Remove(ctx, sourceEntry.ID); err != nil || !removed {
		t.Fatalf("owner reconciliation: removed=%t err=%v", removed, err)
	}
	for _, id := range []string{placeholder, survivor} {
		if followed, err := repo.Follow(ctx, id, "SUB"); err != nil || !followed {
			t.Fatalf("follow %s: followed=%t err=%v", id, followed, err)
		}
	}
	for _, apply := range []bool{false, true} {
		if _, err := review(reviewer, placeholder, []string{mapping}, apply); err == nil || !strings.Contains(err.Error(), "dependent records") {
			t.Fatalf("merge with duplicate owner follows, apply=%t: %v", apply, err)
		}
	}
	if removed, err := repo.Unfollow(ctx, placeholder); err != nil || !removed {
		t.Fatalf("owner follow reconciliation: removed=%t err=%v", removed, err)
	}
	if _, err := review(reviewer, occupied, []string{}, true); err == nil || !strings.Contains(err.Error(), "dependent records") {
		t.Fatalf("merge could discard a private dependency: %v", err)
	}
	// An audit row can remain after the public relationship has been removed.
	queueExec(t, owner, `INSERT INTO catalog_continuity_retractions(prequel_id,sequel_id,removed_relation_ids,review_reference)
		VALUES($1,$2,ARRAY[gen_random_uuid()],'synthetic relationship withdrawal')`, placeholder, occupied)
	for _, apply := range []bool{false, true} {
		if _, err := review(reviewer, placeholder, []string{mapping}, apply); err == nil || !strings.Contains(err.Error(), "dependent records") {
			t.Fatalf("merge with a continuity audit, apply=%t: %v", apply, err)
		}
	}
	queueExec(t, owner, "DELETE FROM catalog_continuity_retractions WHERE prequel_id=$1 AND sequel_id=$2", placeholder, occupied)

	queueExec(t, owner, `CREATE TABLE synthetic_catalog_dependents (
		anime_id uuid NOT NULL REFERENCES anime(id) ON DELETE CASCADE
	)`)
	queueExec(t, owner, "INSERT INTO synthetic_catalog_dependents(anime_id) VALUES($1)", placeholder)
	for _, apply := range []bool{false, true} {
		if _, err := review(reviewer, placeholder, []string{mapping}, apply); err == nil || !strings.Contains(err.Error(), "dependent records") {
			t.Fatalf("merge with an unrecognized dependency, apply=%t: %v", apply, err)
		}
	}
	if err := owner.QueryRow(ctx, "SELECT count(*) FROM synthetic_catalog_dependents WHERE anime_id=$1", placeholder).Scan(&retained); err != nil || retained != 1 {
		t.Fatalf("merge refusal failed to preserve the dependent row: count=%d err=%v", retained, err)
	}
	queueExec(t, owner, "DROP TABLE synthetic_catalog_dependents")
	for range 2 {
		if ids, err := review(reviewer, placeholder, []string{mapping}, true); err != nil || len(ids) != 1 || ids[0] != mapping {
			t.Fatalf("merge and replay: %v %v", ids, err)
		}
	}
	repo = db.Repository("")
	if got, found, err := repo.GetAnime(ctx, placeholder); err != nil || !found || got.ID != survivor {
		t.Fatalf("canonical redirect: %+v %t %v", got, found, err)
	}
	if got, found, err := repo.CatalogDetails(ctx, placeholder); err != nil || !found || got.Anime.ID != survivor || len(got.ExternalIDs) != 1 {
		t.Fatalf("details after merge: %+v %t %v", got, found, err)
	}
	if got, found, err := repo.CatalogContinuity(ctx, placeholder); err != nil || !found || got.RootID != survivor {
		t.Fatalf("continuity redirect: %+v %t %v", got, found, err)
	}
	if _, err := owner.Exec(ctx, "INSERT INTO anime(id,canonical_title) VALUES($1,'Synthetic revived UUID')", placeholder); err == nil {
		t.Fatal("retired UUID was available for insertion")
	}
	if titles, err := repo.Catalog(ctx, "Synthetic duplicate placeholder", 10, 0); err != nil || len(titles) != 0 {
		t.Fatalf("retired catalog row remains discoverable: %+v %v", titles, err)
	}
}

func TestReviewedSideStoryMergePreservesRelationProvenance(t *testing.T) {
	db, owner, _, runtimeDSN := testDB(t)
	ctx := context.Background()
	reviewer := connectMergeReviewer(t, owner, runtimeDSN)
	const retired = "30000000-0000-4000-8000-000000000091"
	const survivor = "30000000-0000-4000-8000-000000000092"
	const neighbor = "10000000-0000-4000-8000-000000000001"
	const edge = "30000000-0000-4000-8000-000000000093"
	const source = "30000000-0000-4000-8000-000000000094"
	const mapping = "30000000-0000-4000-8000-000000000095"
	queueExec(t, owner, "INSERT INTO anime(id,canonical_title) VALUES($1,'Synthetic duplicate'),($2,'Synthetic duplicate')", retired, survivor)
	queueExec(t, owner, `INSERT INTO data_sources(id,provider_key,display_name,enabled,policy_url)
		VALUES($1,'synthetic-side-story','Synthetic side story source',true,'https://example.test/policy')`, source)
	queueExec(t, owner, `INSERT INTO anime_relations(id,source_anime_id,target_anime_id,relation_type,source_id,confidence)
		VALUES($1,$2,$3,'SIDE_STORY',$4,0.75)`, edge, neighbor, retired, source)
	queueExec(t, owner, `INSERT INTO anime_external_ids(id,anime_id,provider,external_id)
		VALUES($1,$2,'synthetic-side-story','old-synthetic-id')`, mapping, retired)
	review := func(expected string, apply bool, mappings []string) (string, error) {
		t.Helper()
		var digest, id string
		var archivedID *string
		var actualMappings []string
		err := reviewer.QueryRow(ctx, `SELECT relation_id::text,relation_digest,archived_relation_id::text,ARRAY(SELECT unnest(mapping_ids)::text)
			FROM public.review_catalog_side_story_merge_plan($1,$2,$3::text[]::uuid[],$4,'https://example.test/review/side-story',$5)`,
			retired, survivor, mappings, expected, apply).Scan(&id, &digest, &archivedID, &actualMappings)
		if err == nil && (id != edge || archivedID != nil || len(actualMappings) != 1 || actualMappings[0] != mapping) {
			t.Fatalf("unexpected relation or mappings: %q %v", id, actualMappings)
		}
		return digest, err
	}
	digest, err := review("", false, []string{})
	if err != nil || len(digest) != 64 {
		t.Fatalf("side story preview: %q %v", digest, err)
	}
	queueExec(t, owner, "UPDATE anime_relations SET confidence=0.85 WHERE id=$1", edge)
	if _, err := review(digest, true, []string{mapping}); err == nil || !strings.Contains(err.Error(), "changed since review") {
		t.Fatalf("stale relation review accepted: %v", err)
	}
	digest, err = review("", false, []string{})
	if err != nil {
		t.Fatal(err)
	}
	queueExec(t, owner, `INSERT INTO anime_relations(source_anime_id,target_anime_id,relation_type)
		VALUES($1,$2,'SIDE_STORY')`, neighbor, survivor)
	if _, err := review(digest, true, []string{mapping}); err == nil || !strings.Contains(err.Error(), "would conflict") {
		t.Fatalf("duplicate side story accepted: %v", err)
	}
	queueExec(t, owner, "DELETE FROM anime_relations WHERE source_anime_id=$1 AND target_anime_id=$2", neighbor, survivor)
	queueExec(t, owner, "UPDATE anime_external_ids SET external_id='reviewed-synthetic-id' WHERE id=$1", mapping)
	if _, err := review(digest, true, []string{mapping}); err == nil || !strings.Contains(err.Error(), "changed since review") {
		t.Fatalf("changed provider identity with the same mapping ID was accepted: %v", err)
	}
	digest, err = review("", false, []string{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := review(digest, true, []string{}); err == nil || !strings.Contains(err.Error(), "changed since review") {
		t.Fatalf("apply accepted a missing mapping ID: %v", err)
	}
	var endpoint string
	if err := owner.QueryRow(ctx, "SELECT target_anime_id::text FROM anime_relations WHERE id=$1", edge).Scan(&endpoint); err != nil || endpoint != retired {
		t.Fatalf("failed apply changed the relationship: %q %v", endpoint, err)
	}
	for range 2 {
		if got, err := review(digest, true, []string{mapping}); err != nil || got != digest {
			t.Fatalf("side story apply or replay: %q %v", got, err)
		}
	}
	var valid bool
	err = owner.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM anime_relations
		WHERE id=$1 AND source_anime_id=$2 AND target_anime_id=$3 AND source_id=$4 AND relation_type='SIDE_STORY' AND confidence=0.85)`,
		edge, neighbor, survivor, source).Scan(&valid)
	if err != nil || !valid {
		t.Fatalf("merge lost relation identity or provenance: %v", err)
	}
	repo := db.Repository("")
	details, found, err := repo.CatalogDetails(ctx, retired)
	if err != nil || !found || details.Anime.ID != survivor || len(details.ExternalIDs) != 1 ||
		details.ExternalIDs[0].Provider != "synthetic-side-story" || details.ExternalIDs[0].ExternalID != "reviewed-synthetic-id" {
		t.Fatalf("public redirect lost the reviewed provider mapping: %+v %v", details, err)
	}
	details, found, err = repo.CatalogDetails(ctx, neighbor)
	if err != nil || !found {
		t.Fatalf("related title unavailable: %t %v", found, err)
	}
	linked := false
	for _, relation := range details.Relations {
		if relation.AnimeID == retired {
			t.Fatal("public details still link to the retired title")
		}
		if relation.AnimeID == survivor && relation.Type == "SIDE_STORY" {
			linked = true
		}
	}
	if !linked {
		t.Fatal("side story missing from the related title's public details")
	}
	down, err := os.ReadFile("../../../migrations/000035_reviewed_side_story_merge.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, string(down)); err == nil || !strings.Contains(err.Error(), "refusing to drop") {
		t.Fatalf("rollback could discard relation audit evidence: %v", err)
	}
}

func TestReviewedSideStoryMergeArchivesOnlyEquivalentDuplicate(t *testing.T) {
	_, owner, _, runtimeDSN := testDB(t)
	ctx := context.Background()
	reviewer := connectMergeReviewer(t, owner, runtimeDSN)
	const retired = "30000000-0000-4000-8000-000000000091"
	const survivor = "30000000-0000-4000-8000-000000000092"
	const neighbor = "10000000-0000-4000-8000-000000000001"
	const retiredEdge = "30000000-0000-4000-8000-000000000093"
	const survivorEdge = "30000000-0000-4000-8000-000000000095"
	const source = "30000000-0000-4000-8000-000000000094"
	queueExec(t, owner, "INSERT INTO anime(id,canonical_title) VALUES($1,'Synthetic duplicate'),($2,'Synthetic duplicate')", retired, survivor)
	queueExec(t, owner, `INSERT INTO data_sources(id,provider_key,display_name,enabled,policy_url)
		VALUES($1,'synthetic-side-story','Synthetic side story source',true,'https://example.test/policy')`, source)
	queueExec(t, owner, `INSERT INTO anime_relations(id,source_anime_id,target_anime_id,relation_type,source_id,confidence)
		VALUES($1,$3,$5,'SIDE_STORY',$6,0.75),($2,$4,$5,'SIDE_STORY',$6,0.75)`,
		retiredEdge, survivorEdge, retired, survivor, neighbor, source)

	review := func(expected string, apply bool) (string, error) {
		t.Helper()
		var digest, id string
		var archivedID *string
		err := reviewer.QueryRow(ctx, `SELECT relation_id::text,relation_digest,archived_relation_id::text FROM public.review_catalog_side_story_merge_plan(
			$1,$2,ARRAY[]::uuid[],$3,'https://example.test/review/side-story-duplicate',$4)`, retired, survivor, expected, apply).Scan(&id, &digest, &archivedID)
		if err == nil && (id != survivorEdge || archivedID == nil || *archivedID != retiredEdge) {
			t.Fatalf("merge returned the wrong surviving or archived edge: %q %v", id, archivedID)
		}
		return digest, err
	}
	digest, err := review("", false)
	if err != nil || len(digest) != 64 {
		t.Fatalf("equivalent edge preview: %q %v", digest, err)
	}
	queueExec(t, owner, `CREATE TABLE synthetic_relation_dependents (
		relation_id uuid NOT NULL REFERENCES anime_relations(id) ON DELETE CASCADE
	)`)
	queueExec(t, owner, "INSERT INTO synthetic_relation_dependents VALUES($1)", retiredEdge)
	if _, err := review(digest, true); err == nil || !strings.Contains(err.Error(), "would conflict") {
		t.Fatalf("apply accepted a dependent relation: %v", err)
	}
	queueExec(t, owner, "DROP TABLE synthetic_relation_dependents")

	for range 2 {
		if got, err := review(digest, true); err != nil || got != digest {
			t.Fatalf("duplicate edge apply or replay: %q %v", got, err)
		}
	}
	var retained, archived bool
	err = owner.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM anime_relations WHERE id=$1 AND source_anime_id=$2)
		AND NOT EXISTS(SELECT 1 FROM anime_relations WHERE id=$3),
		EXISTS(SELECT 1 FROM anime_redirects WHERE retired_id=$4 AND transferred_relation_id=$1
			AND retired_duplicate_relation->>'id'=$3::uuid::text
			AND retired_duplicate_relation->>'source_anime_id'=$4::uuid::text
			AND retired_duplicate_relation->>'source_id'=$5::uuid::text
			AND (retired_duplicate_relation->>'confidence')::numeric=0.75)`,
		survivorEdge, survivor, retiredEdge, retired, source).Scan(&retained, &archived)
	if err != nil || !retained || !archived {
		t.Fatalf("duplicate edge audit or surviving relationship missing: %t %t %v", retained, archived, err)
	}
	down, err := os.ReadFile("../../../migrations/000036_reviewed_side_story_duplicates.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, string(down)); err == nil || !strings.Contains(err.Error(), "refusing to drop") {
		t.Fatalf("rollback could discard duplicate relation evidence: %v", err)
	}
}

func TestReviewedPredictionMergePreservesUnpublishedSchedule(t *testing.T) {
	_, owner, _, runtimeDSN := testDB(t)
	ctx := context.Background()
	reviewer := connectMergeReviewer(t, owner, runtimeDSN)
	const retired = "30000000-0000-4000-8000-000000000101"
	const survivor = "30000000-0000-4000-8000-000000000102"
	const schedule = "30000000-0000-4000-8000-000000000103"
	const mapping = "30000000-0000-4000-8000-000000000104"
	queueExec(t, owner, "INSERT INTO anime(id,canonical_title) VALUES($1,'Synthetic duplicate'),($2,'Synthetic duplicate')", retired, survivor)
	queueExec(t, owner, `INSERT INTO data_sources(provider_key,display_name,enabled,policy_url)
		VALUES('synthetic-prediction','Synthetic prediction source',true,'https://example.test/policy')`)
	queueExec(t, owner, `INSERT INTO anime_external_ids(id,anime_id,provider,external_id)
		VALUES($1,$2,'synthetic-prediction','reviewed-synthetic-id')`, mapping, retired)
	queueExec(t, owner, `INSERT INTO airing_schedule(id,anime_id,episode_number,release_track,scheduled_at,schedule_status,source_id)
		SELECT $1,$2,1,'SUB','2026-12-10T00:00:00Z','SCHEDULED',id
		FROM data_sources WHERE provider_key='synthetic-prediction'`, schedule, retired)
	review := func(expected string, apply bool) (string, error) {
		t.Helper()
		var digest, id string
		var ids []string
		err := reviewer.QueryRow(ctx, `SELECT schedule_id::text,schedule_digest,ARRAY(SELECT unnest(mapping_ids)::text)
			FROM public.review_catalog_prediction_merge($1,$2,$3::text[]::uuid[],$4,'https://example.test/review/prediction',$5)`,
			retired, survivor, []string{mapping}, expected, apply).Scan(&id, &digest, &ids)
		if err == nil && (id != schedule || len(ids) != 1 || ids[0] != mapping) {
			t.Fatalf("unexpected prediction or mappings: %q %v", id, ids)
		}
		return digest, err
	}
	before, err := review("", false)
	if err != nil {
		t.Fatal(err)
	}
	queueExec(t, owner, "UPDATE airing_schedule SET scheduled_at=scheduled_at+interval '1 hour' WHERE id=$1", schedule)
	if _, err := review(before, true); err == nil {
		t.Fatal("stale schedule digest accepted")
	}
	digest, err := review("", false)
	if err != nil || digest == before {
		t.Fatalf("updated schedule review: %q %v", digest, err)
	}
	queueExec(t, owner, `INSERT INTO domain_events(event_key,event_type,aggregate_type,aggregate_id,payload)
		VALUES('synthetic-prior-schedule','SCHEDULE_CHANGED','ANIME',$1,'{}')`, retired)
	if _, err := review(digest, true); err == nil {
		t.Fatal("prediction with a published event moved")
	}
	queueExec(t, owner, "DELETE FROM domain_events WHERE event_key='synthetic-prior-schedule'")
	for range 2 {
		if got, err := review(digest, true); err != nil || got != digest {
			t.Fatalf("apply or exact replay: %q %v", got, err)
		}
	}
	var moved bool
	if err := owner.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM airing_schedule p
		JOIN anime_external_ids i ON i.anime_id=p.anime_id
		JOIN data_sources s ON s.id=p.source_id AND s.provider_key=i.provider
		WHERE p.id=$1 AND p.anime_id=$2 AND i.id=$3 AND p.revision=1 AND p.actual_released_at IS NULL
		AND p.scheduled_at='2026-12-10T01:00:00Z'
	) AND NOT EXISTS (SELECT 1 FROM domain_events WHERE aggregate_id IN ($2,$4))`, schedule, survivor, mapping, retired).Scan(&moved); err != nil || !moved {
		t.Fatalf("prediction, source, or event history changed incorrectly: %t %v", moved, err)
	}
	down, err := os.ReadFile("../../../migrations/000038_reviewed_prediction_merge.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, string(down)); err == nil || !strings.Contains(err.Error(), "refusing to drop") {
		t.Fatalf("prediction audit may be removed by downgrade: %v", err)
	}
}

func TestReviewedPredictionHistoryPreservesEveryRevision(t *testing.T) {
	_, owner, _, runtimeDSN := testDB(t)
	ctx := context.Background()
	reviewer := connectMergeReviewer(t, owner, runtimeDSN)
	const retired = "30000000-0000-4000-8000-000000000111"
	const survivor = "30000000-0000-4000-8000-000000000112"
	const first = "30000000-0000-4000-8000-000000000113"
	const latest = "30000000-0000-4000-8000-000000000114"
	const mapping = "30000000-0000-4000-8000-000000000115"
	const dubFirst = "30000000-0000-4000-8000-000000000116"
	const dubLatest = "30000000-0000-4000-8000-000000000117"
	queueExec(t, owner, "INSERT INTO anime(id,canonical_title) VALUES($1,'Synthetic duplicate'),($2,'Synthetic duplicate')", retired, survivor)
	queueExec(t, owner, `INSERT INTO data_sources(provider_key,display_name,enabled,policy_url)
		VALUES('synthetic-prediction-history','Synthetic history',true,'https://example.test/policy')`)
	queueExec(t, owner, `INSERT INTO anime_external_ids(id,anime_id,provider,external_id)
		VALUES($1,$2,'synthetic-prediction-history','reviewed-synthetic-id')`, mapping, retired)
	queueExec(t, owner, `INSERT INTO airing_schedule(id,anime_id,episode_number,release_track,scheduled_at,schedule_status,source_id,revision)
		SELECT rows.id::uuid,$3,1,rows.track,'2026-12-10T00:00:00Z'::timestamptz+rows.revision*interval '1 hour','SCHEDULED',s.id,rows.revision
		FROM (VALUES($1::text,1,'SUB'),($2::text,2,'SUB'),($4::text,1,'DUB'),($5::text,2,'DUB')) rows(id,revision,track)
		CROSS JOIN data_sources s WHERE s.provider_key='synthetic-prediction-history'`, first, latest, retired, dubFirst, dubLatest)
	review := func(expected string, apply bool) (string, error) {
		t.Helper()
		var digest, id string
		var ids []string
		err := reviewer.QueryRow(ctx, `SELECT schedule_id::text,schedule_digest,ARRAY(SELECT unnest(schedule_ids)::text)
			FROM public.review_catalog_prediction_history_merge($1,$2,$3::text[]::uuid[],$4,'https://example.test/review/history',$5)`,
			retired, survivor, []string{mapping}, expected, apply).Scan(&id, &digest, &ids)
		if err == nil && (id != dubLatest || len(ids) != 4 || ids[0] != first || ids[1] != dubFirst || ids[2] != latest || ids[3] != dubLatest) {
			t.Fatalf("unexpected schedule history: latest=%q revisions=%v", id, ids)
		}
		return digest, err
	}
	digest, err := review("", false)
	if err != nil {
		t.Fatal(err)
	}
	queueExec(t, owner, "UPDATE airing_schedule SET revision=3 WHERE id=$1", latest)
	if _, err := review("", false); err == nil {
		t.Fatal("gapped revision history accepted")
	}
	queueExec(t, owner, "UPDATE airing_schedule SET revision=2 WHERE id=$1", latest)
	queueExec(t, owner, "UPDATE airing_schedule SET source_id=NULL WHERE id=$1", first)
	if _, err := review("", false); err == nil {
		t.Fatal("a revision with missing authority accepted")
	}
	queueExec(t, owner, `UPDATE airing_schedule SET
		source_id=(SELECT id FROM data_sources WHERE provider_key='synthetic-prediction-history'),
		scheduled_at=scheduled_at+interval '30 minutes' WHERE id=$1`, first)
	if _, err := review(digest, true); err == nil {
		t.Fatal("stale first revision accepted")
	}
	digest, err = review("", false)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if got, err := review(digest, true); err != nil || got != digest {
			t.Fatalf("apply or exact replay: %q %v", got, err)
		}
	}
	var moved int
	if err := owner.QueryRow(ctx, `SELECT count(*) FROM airing_schedule
		WHERE anime_id=$1 AND ((id IN ($2,$4) AND revision=1) OR (id IN ($3,$5) AND revision=2))`, survivor, first, latest, dubFirst, dubLatest).Scan(&moved); err != nil || moved != 4 {
		t.Fatalf("moved prediction revisions: %d %v", moved, err)
	}
	downTracks, err := os.ReadFile("../../../migrations/000040_reviewed_prediction_tracks.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, string(downTracks)); err != nil {
		t.Fatal(err)
	}
	if got, err := review(digest, true); err != nil || got != digest {
		t.Fatalf("replay after rollback: %q %v", got, err)
	}
	down, err := os.ReadFile("../../../migrations/000039_reviewed_prediction_history.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, string(down)); err == nil || !strings.Contains(err.Error(), "refusing to drop") {
		t.Fatalf("prediction history audit may be removed by downgrade: %v", err)
	}
}

func TestReviewedConfirmedSchedulePreservesReleaseWithoutPublishing(t *testing.T) {
	_, owner, _, runtimeDSN := testDB(t)
	ctx := context.Background()
	reviewer := connectMergeReviewer(t, owner, runtimeDSN)
	const retired = "30000000-0000-4000-8000-000000000121"
	const survivor = "30000000-0000-4000-8000-000000000122"
	const mapping = "30000000-0000-4000-8000-000000000123"
	queueExec(t, owner, "INSERT INTO anime(id,canonical_title) VALUES($1,'Synthetic duplicate'),($2,'Synthetic duplicate')", retired, survivor)
	queueExec(t, owner, `INSERT INTO data_sources(provider_key,display_name,enabled,policy_url)
		VALUES('synthetic-confirmed-merge','Synthetic source',true,'https://example.test/policy')`)
	queueExec(t, owner, `INSERT INTO anime_external_ids(id,anime_id,provider,external_id)
		VALUES($1,$2,'synthetic-confirmed-merge','synthetic-id')`, mapping, retired)
	queueExec(t, owner, `INSERT INTO airing_schedule(anime_id,episode_number,release_track,scheduled_at,actual_released_at,schedule_status,source_id,revision)
		SELECT $1,1,'SUB','2026-01-01',rows.released_at,rows.status,s.id,rows.revision
		FROM (VALUES(1,NULL::timestamptz,'SCHEDULED'),(2,'2026-01-02T00:00:00Z'::timestamptz,'RELEASED')) rows(revision,released_at,status)
		CROSS JOIN data_sources s WHERE s.provider_key='synthetic-confirmed-merge'`, retired)
	review := func(expected string, apply, confirmed bool) (string, error) {
		t.Helper()
		var digest string
		err := reviewer.QueryRow(ctx, `SELECT schedule_digest
			FROM public.review_catalog_schedule_history_merge($1,$2,$3::text[]::uuid[],$4,'https://example.test/review/confirmed',$5,$6)`,
			retired, survivor, []string{mapping}, expected, apply, confirmed).Scan(&digest)
		return digest, err
	}
	if _, err := review("", false, false); err == nil {
		t.Fatal("prediction-only review accepted a confirmed release")
	}
	digest, err := review("", false, true)
	if err != nil {
		t.Fatal(err)
	}
	queueExec(t, owner, `INSERT INTO domain_events(event_key,event_type,aggregate_type,aggregate_id,payload)
		VALUES('synthetic-confirmed-merge-event','EPISODE_RELEASED','ANIME',$1,'{}')`, survivor)
	if _, err := review(digest, true, true); err == nil {
		t.Fatal("published destination history allowed during apply")
	}
	queueExec(t, owner, "DELETE FROM domain_events WHERE event_key='synthetic-confirmed-merge-event'")
	for range 2 {
		if got, err := review(digest, true, true); err != nil || got != digest {
			t.Fatalf("apply or confirmed replay: %q %v", got, err)
		}
	}
	if _, err := review(digest, true, false); err == nil {
		t.Fatal("prediction-only replay accepted the confirmed review")
	}
	var retained bool
	if err := owner.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM airing_schedule WHERE anime_id=$1 AND revision=2
		AND actual_released_at='2026-01-02T00:00:00Z' AND schedule_status='RELEASED'
	) AND NOT EXISTS (SELECT 1 FROM domain_events WHERE aggregate_id IN ($1,$2))`, survivor, retired).Scan(&retained); err != nil || !retained {
		t.Fatalf("confirmed release or event history changed incorrectly: %t %v", retained, err)
	}
	queueExec(t, owner, `INSERT INTO catalog_schedule_observations(source_id,anime_id,observed_at)
		SELECT id,$1,'2026-01-01' FROM data_sources WHERE provider_key='synthetic-confirmed-merge'`, survivor)
	confirmedAt := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	snapshot := feed.Snapshot{
		Version: 1, Provider: "synthetic-confirmed-merge", ObservedAt: now,
		Titles: []feed.Title{{
			ExternalID: "synthetic-id", Title: "Synthetic duplicate", MediaType: "TV", Status: "UNKNOWN",
			Episodes: []feed.Episode{{Number: 1, Track: "SUB", ReleasedAt: &confirmedAt}},
		}},
	}
	result, err := catalogsync.ImportWithOptions(ctx, owner, snapshot, now, catalogsync.ImportOptions{SchedulesOnly: true})
	if err != nil || result.ScheduleRevisions != 1 || result.ReleaseEvents != 0 {
		t.Fatalf("later import recreated a release event or failed to refresh: %+v %v", result, err)
	}

	down, err := os.ReadFile("../../../migrations/000041_reviewed_confirmed_schedule.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, string(down)); err == nil || !strings.Contains(err.Error(), "refusing to drop") {
		t.Fatalf("confirmation review type may be removed by downgrade: %v", err)
	}
}

func TestReviewedPublishedReleaseRetainsNoticeAndEvent(t *testing.T) {
	owner, writer, _, runtimeDSN := queuedDB(t)
	ctx := context.Background()
	db, err := postgres.Open(ctx, runtimeDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	reviewer := connectMergeReviewer(t, owner, runtimeDSN)
	account, err := db.Register(ctx, "published-merge@example.test", "synthetic-published-merge-password")
	if err != nil {
		t.Fatal(err)
	}
	verifyAccount(t, db, account.Token)
	const retired = "30000000-0000-4000-8000-000000000131"
	const survivor = "30000000-0000-4000-8000-000000000132"
	const mapping = "30000000-0000-4000-8000-000000000133"
	const event = "30000000-0000-4000-8000-000000000134"
	const secondEvent = "30000000-0000-4000-8000-000000000136"
	const changeEvent = "30000000-0000-4000-8000-000000000137"
	recentRelease := time.Now().UTC().Truncate(time.Second).Add(-time.Minute)
	const notice = "30000000-0000-4000-8000-000000000135"
	eventKey := func(episode int) string {
		identity := fmt.Sprintf(`["EPISODE_RELEASED","%s",%d,"SUB"]`, retired, episode)
		return fmt.Sprintf("episode:%x", sha256.Sum256([]byte(identity)))
	}
	queueExec(t, owner, "INSERT INTO anime(id,canonical_title) VALUES($1,'Synthetic duplicate'),($2,'Synthetic duplicate')", retired, survivor)
	queueExec(t, owner, `INSERT INTO data_sources(provider_key,display_name,enabled,policy_url)
		VALUES('synthetic-published-merge','Synthetic source',true,'https://example.test/policy')`)
	queueExec(t, owner, `INSERT INTO anime_external_ids(id,anime_id,provider,external_id)
		VALUES($1,$2,'synthetic-published-merge','synthetic-id')`, mapping, retired)
	queueExec(t, owner, `INSERT INTO airing_schedule(anime_id,episode_number,release_track,actual_released_at,schedule_status,source_id)
		SELECT $1,2,'SUB',$2,'RELEASED',id
		FROM data_sources WHERE provider_key='synthetic-published-merge'`, retired, recentRelease)
	queueExec(t, owner, `INSERT INTO airing_schedule(anime_id,episode_number,release_track,scheduled_at,schedule_status,source_id,revision)
		SELECT $1,1,'SUB','2026-01-02T00:00:00Z'::timestamptz+revision*interval '1 hour','SCHEDULED',id,revision
		FROM data_sources CROSS JOIN generate_series(1,2) revision WHERE provider_key='synthetic-published-merge'`, retired)
	delay := catalogsync.ReviewedDelay{
		Provider: "synthetic-published-merge", ExternalID: "synthetic-id", AnimeID: retired,
		Episode: 1, Track: "SUB", ExpectedRevision: 2,
		ObservedAt: time.Date(2026, 1, 1, 5, 0, 0, 0, time.UTC),
		Reference:  "https://example.test/delay?episode=1&track=sub",
	}
	if result, err := catalogsync.PublishReviewedDelay(ctx, writer, delay, delay.ObservedAt, true); err != nil || !result.Published {
		t.Fatalf("issue a reviewed delay: %+v %v", result, err)
	}
	var delayID string
	if err := owner.QueryRow(ctx, `SELECT id::text FROM domain_events WHERE aggregate_id=$1 AND event_type='EPISODE_DELAY_REPORTED'`, retired).Scan(&delayID); err != nil {
		t.Fatal(err)
	}
	queueExec(t, owner, `INSERT INTO domain_events(id,event_key,event_type,aggregate_type,aggregate_id,payload,occurred_at)
		VALUES($1,$2,'EPISODE_RELEASED','ANIME',$3,jsonb_build_object('number',2,'track','SUB','releasedAt',$4::timestamptz),$4)`,
		secondEvent, eventKey(2), retired, recentRelease)
	changeKey := "schedule:" + retired + ":1:SUB:2"
	queueExec(t, owner, `INSERT INTO domain_events(id,event_key,event_type,aggregate_type,aggregate_id,payload,occurred_at)
		VALUES($1,$2,'SCHEDULE_CHANGED','ANIME',$3,
		'{"number":1,"track":"SUB","revision":2,"provider":"synthetic-published-merge",
		  "previousSchedule":"2026-01-02T01:00:00Z","currentSchedule":"2026-01-02T02:00:00Z","direction":"LATER"}',
		  '2026-01-01T04:00:00Z')`, changeEvent, changeKey, retired)
	queueExec(t, owner, `INSERT INTO notifications(id,user_id,event_id,title,body,read_at)
		VALUES($1,$2,$3,'Synthetic published notice','Original notice body',now())`, notice, account.User.ID, secondEvent)
	queueExec(t, owner, `INSERT INTO notifications(user_id,event_id,channel,title,body) VALUES
		($1,$2,'EMAIL','Release email sent',''),($1,$2,'PUSH','Browser push accepted','')`, account.User.ID, secondEvent)

	repo := db.Repository(account.Token)
	if ok, err := repo.Follow(ctx, survivor, "SUB"); err != nil || !ok {
		t.Fatalf("follow survivor: %t %v", ok, err)
	}
	follower, err := db.Register(ctx, "published-follower@example.test", "synthetic-follower-password")
	if err != nil {
		t.Fatal(err)
	}
	verifyAccount(t, db, follower.Token)
	followerRepo := db.Repository(follower.Token)
	if ok, err := followerRepo.Follow(ctx, survivor, "SUB"); err != nil || !ok {
		t.Fatalf("follow survivor: %t %v", ok, err)
	}
	queueExec(t, owner, "UPDATE user_follows SET created_at='2026-01-01',schedule_notices_since='2026-01-01' WHERE user_id=$1", follower.User.ID)
	if _, err := followerRepo.SetReleaseEmailConsent(ctx, true); err != nil {
		t.Fatal(err)
	}
	sender, subscription := syntheticMergePush(t)
	if _, err := followerRepo.RegisterPush(ctx, sender, subscription); err != nil {
		t.Fatal(err)
	}
	queueExec(t, owner, "UPDATE users SET release_email_since=$2 WHERE id=$1", follower.User.ID, recentRelease.Add(-time.Hour))
	queueExec(t, owner, "UPDATE release_push_subscriptions SET created_at=$2 WHERE user_id=$1", follower.User.ID, recentRelease.Add(-time.Hour))

	review := func(expected string, apply bool) (string, error) {
		t.Helper()
		var digest, id string
		var ids []string
		err := reviewer.QueryRow(ctx, `SELECT schedule_digest,event_id::text,ARRAY(SELECT unnest(event_ids)::text)
			FROM public.review_catalog_schedule_events_merge($1,$2,$3::text[]::uuid[],$4,'https://example.test/review/published',$5,true,true)`,
			retired, survivor, []string{mapping}, expected, apply).Scan(&digest, &id, &ids)
		if err == nil && (len(ids) != 4 || id != ids[0] || !slices.Contains(ids, event) || !slices.Contains(ids, secondEvent) || !slices.Contains(ids, changeEvent) || !slices.Contains(ids, delayID)) {
			t.Fatalf("unexpected original event IDs: %q %v", id, ids)
		}
		return digest, err
	}
	if _, err := review("", false); err == nil {
		t.Fatal("delay notice accepted without confirmation on the same track")
	}
	queueExec(t, owner, `INSERT INTO airing_schedule(anime_id,episode_number,release_track,actual_released_at,schedule_status,source_id,revision)
		SELECT $1,1,'SUB','2026-01-02T00:00:00Z','RELEASED',id,3
		FROM data_sources WHERE provider_key='synthetic-published-merge'`, retired)
	queueExec(t, owner, `INSERT INTO domain_events(id,event_key,event_type,aggregate_type,aggregate_id,payload,occurred_at)
		VALUES($1,$2,'EPISODE_RELEASED','ANIME',$3,'{"number":1,"track":"SUB","releasedAt":"2026-01-02T00:00:00Z"}','2026-01-02T00:00:00Z')`, event, eventKey(1), retired)
	queueExec(t, owner, `UPDATE domain_events SET payload=jsonb_set(payload,'{direction}',to_jsonb('EARLIER'::text)) WHERE id=$1`, changeEvent)
	if _, err := review("", false); err == nil {
		t.Fatal("schedule notice with the wrong movement direction accepted")
	}
	queueExec(t, owner, `UPDATE domain_events SET payload=jsonb_set(payload,'{direction}',to_jsonb('LATER'::text)) WHERE id=$1`, changeEvent)
	digest, err := review("", false)
	if err != nil {
		t.Fatal(err)
	}
	queueExec(t, owner, "INSERT INTO release_email_jobs(user_id,event_id) VALUES($1,$2)", account.User.ID, secondEvent)
	if _, err := review(digest, true); err == nil {
		t.Fatal("event with pending email delivery accepted")
	}
	queueExec(t, owner, "DELETE FROM release_email_jobs WHERE user_id=$1", account.User.ID)
	queueExec(t, owner, "UPDATE release_push_subscriptions SET event_id=$2 WHERE user_id=$1", follower.User.ID, secondEvent)
	if _, err := review(digest, true); err == nil {
		t.Fatal("event with pending browser push accepted")
	}
	queueExec(t, owner, "UPDATE release_push_subscriptions SET event_id=NULL WHERE user_id=$1", follower.User.ID)

	for range 2 {
		if got, err := review(digest, true); err != nil || got != digest {
			t.Fatalf("apply or exact replay: %q %v", got, err)
		}
	}
	var preserved bool
	if err := owner.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM domain_events WHERE id=$1 AND event_key=$2 AND aggregate_id=$3
	) AND EXISTS (
		SELECT 1 FROM domain_events WHERE id=$5 AND event_key=$6 AND aggregate_id=$3
	) AND EXISTS (
		SELECT 1 FROM domain_events WHERE id=$7 AND event_key=$8 AND aggregate_id=$3
	) AND EXISTS (
		SELECT 1 FROM domain_events WHERE id=$9 AND event_type='EPISODE_DELAY_REPORTED' AND aggregate_id=$3
	) AND (
		SELECT count(*) FROM airing_schedule WHERE anime_id=$4 AND actual_released_at IS NOT NULL
	)=2`, event, eventKey(1), retired, survivor, secondEvent, eventKey(2), changeEvent, changeKey, delayID).Scan(&preserved); err != nil || !preserved {
		t.Fatalf("event identity or confirmation lost: %t %v", preserved, err)
	}
	delay.AnimeID = survivor
	delay.ExpectedRevision = 3
	if result, err := catalogsync.PublishReviewedDelay(ctx, writer, delay, delay.ObservedAt, true); !errors.Is(err, catalogsync.ErrConflict) || result.Published {
		t.Fatalf("published delay could be recreated after merge: %+v %v", result, err)
	}
	page, err := repo.NotificationHistory(ctx, "")
	if err != nil || len(page.Items) != 1 || page.Items[0].ID != notice || page.Items[0].ReadAt == nil ||
		page.Items[0].Body != "Original notice body" || page.Items[0].AnimeID != survivor {
		t.Fatalf("notice history changed incorrectly: %+v %v", page, err)
	}
	page, err = followerRepo.NotificationHistory(ctx, "")
	if err != nil || len(page.Items) != 0 {
		t.Fatalf("historical release delivered to a survivor follower: %+v %v", page, err)
	}
	var completed int
	if err := owner.QueryRow(ctx, `SELECT count(*) FROM notifications
		WHERE user_id=$1 AND event_id=$2 AND (channel,title) IN (('EMAIL','Release email sent'),('PUSH','Browser push accepted'))`,
		account.User.ID, secondEvent).Scan(&completed); err != nil || completed != 2 {
		t.Fatalf("completed delivery history changed: count=%d err=%v", completed, err)
	}
	if claim, err := db.ClaimReleaseEmail(ctx); err != nil || claim != nil {
		t.Fatalf("retained episode was eligible for email replay: %v, %v", claim, err)
	}
	if claim, err := db.ClaimPush(ctx, sender); err != nil || claim != nil {
		t.Fatalf("retained episode was eligible for push replay: %v, %v", claim, err)
	}

	assertRetainedRetractions := func(want int64) {
		t.Helper()
		var source, target pgtype.UUID
		if err := source.Scan("10000000-0000-4000-8000-000000000001"); err != nil {
			t.Fatal(err)
		}
		if err := target.Scan(survivor); err != nil {
			t.Fatal(err)
		}
		report, err := catalogidentity.InspectMergeImpact(ctx, owner, source, target)
		if err != nil {
			t.Fatal(err)
		}
		var expected []catalogidentity.MergeImpactReleaseEvent
		if want > 0 {
			expected = []catalogidentity.MergeImpactReleaseEvent{
				{Kind: "EPISODE_RELEASE_RETRACTED", TargetRetained: want},
			}
		}
		var corrections []catalogidentity.MergeImpactReleaseEvent
		for _, event := range report.ReleaseEvents {
			if event.Kind == "EPISODE_RELEASE_RETRACTED" {
				corrections = append(corrections, event)
			}
		}
		if !slices.Equal(corrections, expected) {
			t.Fatalf("merge impact corrections: got %+v, want %+v", corrections, expected)
		}
	}
	assertRetainedRetractions(0)

	revisedAt := recentRelease.Add(10 * time.Second)
	var revision string
	if err := owner.QueryRow(ctx, `INSERT INTO airing_schedule(anime_id,episode_number,release_track,actual_released_at,schedule_status,source_id,revision)
		SELECT $1,2,'SUB',$2,'RELEASED',id,2 FROM data_sources WHERE provider_key='synthetic-published-merge'
		RETURNING id::text`, survivor, revisedAt).Scan(&revision); err != nil {
		t.Fatal(err)
	}
	var candidate, candidateRevision string
	if err := reviewer.QueryRow(ctx, `SELECT event_id::text,revision_id::text
		FROM public.list_episode_release_retraction_candidates($1,NULL)`, survivor).Scan(&candidate, &candidateRevision); err != nil || candidate != secondEvent || candidateRevision != revision {
		t.Fatalf("retained release retraction candidate: %q %q %v", candidate, candidateRevision, err)
	}
	retract := func(digest string, apply bool) (string, error) {
		t.Helper()
		var result string
		err := reviewer.QueryRow(ctx, `SELECT review_digest FROM public.review_episode_release_retraction(
			$1,$2,'https://example.test/review/retained-release',$3,$4)`, secondEvent, revision, digest, apply).Scan(&result)
		return result, err
	}
	retractionDigest, err := retract("", false)
	if err != nil {
		t.Fatal(err)
	}
	queueExec(t, owner, "UPDATE airing_schedule SET last_verified_at=$2 WHERE id=$1", revision, revisedAt)
	if _, err := retract(retractionDigest, true); err == nil || !strings.Contains(err.Error(), "changed since review") {
		t.Fatalf("outdated retained retraction applied: %v", err)
	}
	retractionDigest, err = retract("", false)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if got, err := retract(retractionDigest, true); err != nil || got != retractionDigest {
			t.Fatalf("retained retraction apply or replay: %q %v", got, err)
		}
	}
	assertRetainedRetractions(1)
	page, err = repo.NotificationHistory(ctx, "")
	if err != nil || len(page.Items) != 1 || page.Items[0].ID != notice || !page.Items[0].Retracted ||
		page.Items[0].AnimeID != survivor || page.Items[0].RevisedReleaseAt == nil ||
		!page.Items[0].RevisedReleaseAt.Equal(revisedAt) {
		t.Fatalf("retained notice lost history or correction: %+v %v", page, err)
	}

	// Positive control: both workers can claim a new survivor event.
	queueExec(t, owner, `INSERT INTO domain_events(event_key,event_type,aggregate_type,aggregate_id,payload)
		VALUES('synthetic-new-survivor-release','EPISODE_RELEASED','ANIME',$1,'{"number":3,"track":"SUB"}')`, survivor)
	queueExec(t, owner, "UPDATE release_email_jobs SET available_at=now() WHERE user_id=$1", follower.User.ID)
	queueExec(t, owner, "UPDATE release_push_subscriptions SET available_at=now() WHERE user_id=$1", follower.User.ID)
	if claim, err := db.ClaimReleaseEmail(ctx); err != nil || claim == nil {
		t.Fatalf("new survivor episode could not be claimed for email: %v", err)
	}
	if claim, err := db.ClaimPush(ctx, sender); err != nil || claim == nil {
		t.Fatalf("new survivor episode could not be claimed for push: %v", err)
	}

	down, err := os.ReadFile("../../../migrations/000043_retain_published_release_events.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, string(down)); err == nil || !strings.Contains(err.Error(), "refusing to drop") {
		t.Fatalf("retained event audit may be removed by downgrade: %v", err)
	}
}

func syntheticMergePush(t *testing.T) (*releasepush.Sender, releasepush.Subscription) {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	encode := base64.RawURLEncoding.EncodeToString
	sender, err := releasepush.New(releasepush.Config{
		PublicKey: encode(key.PublicKey().Bytes()), PrivateKey: encode(key.Bytes()),
		Contact: "https://example.test/contact", StorageKey: base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{22}, 32)),
	})
	if err != nil {
		t.Fatal(err)
	}
	return sender, releasepush.Subscription{
		Endpoint: "https://fcm.googleapis.com/fcm/send/synthetic-merge",
		Keys:     releasepush.Keys{Auth: encode(bytes.Repeat([]byte{9}, 16)), P256DH: encode(key.PublicKey().Bytes())},
	}
}

func TestReviewedPublishedPredictionsPreserveScheduleChange(t *testing.T) {
	_, owner, _, runtimeDSN := testDB(t)
	ctx := context.Background()
	reviewer := connectMergeReviewer(t, owner, runtimeDSN)
	const retired = "30000000-0000-4000-8000-000000000141"
	const survivor = "30000000-0000-4000-8000-000000000142"
	const mapping = "30000000-0000-4000-8000-000000000143"
	queueExec(t, owner, "INSERT INTO anime(id,canonical_title) VALUES($1,'Synthetic duplicate'),($2,'Synthetic duplicate')", retired, survivor)
	queueExec(t, owner, `INSERT INTO data_sources(provider_key,display_name,enabled,policy_url)
		VALUES('synthetic-published-prediction','Synthetic source',true,'https://example.test/policy')`)
	queueExec(t, owner, `INSERT INTO anime_external_ids(id,anime_id,provider,external_id)
		VALUES($1,$2,'synthetic-published-prediction','synthetic-id')`, mapping, retired)
	observedAt := time.Date(2026, 1, 1, 4, 0, 0, 0, time.UTC)
	scheduledAt := time.Date(2026, 1, 2, 1, 0, 0, 0, time.UTC)
	snapshot := feed.Snapshot{
		Version: 1, Provider: "synthetic-published-prediction", ObservedAt: observedAt.Add(-time.Hour),
		Titles: []feed.Title{{
			ExternalID: "synthetic-id", Title: "Synthetic duplicate", MediaType: "TV", Status: "UNKNOWN",
			Episodes: []feed.Episode{{Number: 1, Track: "SUB", ScheduledAt: &scheduledAt}},
		}},
	}
	options := catalogsync.ImportOptions{SchedulesOnly: true, ScheduleChangeEvents: true}
	if result, err := catalogsync.ImportWithOptions(ctx, owner, snapshot, observedAt, options); err != nil || result.ScheduleRevisions != 1 {
		t.Fatalf("initial prediction import: %+v %v", result, err)
	}
	snapshot.ObservedAt = observedAt
	scheduledAt = scheduledAt.Add(time.Hour)
	if result, err := catalogsync.ImportWithOptions(ctx, owner, snapshot, observedAt, options); err != nil || result.ScheduleChangeEvents != 1 {
		t.Fatalf("changed prediction import: %+v %v", result, err)
	}
	key := "schedule:" + retired + ":1:SUB:2"
	var event string
	if err := owner.QueryRow(ctx, "SELECT id::text FROM domain_events WHERE event_key=$1", key).Scan(&event); err != nil {
		t.Fatal(err)
	}
	review := func(expected string, apply, includeConfirmed, preserveEvent bool) (string, error) {
		t.Helper()
		var digest, id string
		err := reviewer.QueryRow(ctx, `SELECT schedule_digest,event_id::text
			FROM public.review_catalog_schedule_events_merge($1,$2,$3::text[]::uuid[],$4,'https://example.test/review/prediction',$5,$6,$7)`,
			retired, survivor, []string{mapping}, expected, apply, includeConfirmed, preserveEvent).Scan(&digest, &id)
		if err == nil && id != event {
			t.Fatalf("unexpected retained prediction event: %q", id)
		}
		return digest, err
	}
	if _, err := review("", false, false, false); err == nil {
		t.Fatal("ordinary prediction mode accepted published history")
	}
	if _, err := review("", false, true, true); err == nil {
		t.Fatal("confirmed mode accepted a prediction-only history")
	}
	digest, err := review("", false, false, true)
	if err != nil {
		t.Fatal(err)
	}
	latestObservation := observedAt.Add(time.Minute)
	queueExec(t, owner, "UPDATE catalog_schedule_observations SET observed_at=$2 WHERE anime_id=$1", retired, latestObservation)
	if _, err := review(digest, true, false, true); err == nil {
		t.Fatal("review accepted after the observation timestamp changed")
	}
	digest, err = review("", false, false, true)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if got, err := review(digest, true, false, true); err != nil || got != digest {
			t.Fatalf("apply or exact replay: %q %v", got, err)
		}
	}
	var preserved bool
	if err := owner.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM domain_events WHERE id=$1 AND event_key=$2 AND aggregate_id=$3
	) AND (
		SELECT count(*) FROM airing_schedule WHERE anime_id=$4 AND actual_released_at IS NULL
	)=2`, event, key, retired, survivor).Scan(&preserved); err != nil || !preserved {
		t.Fatalf("prediction history changed incorrectly: %t %v", preserved, err)
	}
	var movedObservation time.Time
	if err := owner.QueryRow(ctx, "SELECT observed_at FROM catalog_schedule_observations WHERE anime_id=$1", survivor).Scan(&movedObservation); err != nil || !movedObservation.Equal(latestObservation) {
		t.Fatalf("schedule observation was not preserved: %v %v", movedObservation, err)
	}
	confirmedAt := time.Date(2026, 1, 2, 3, 0, 0, 0, time.UTC)
	now := confirmedAt.Add(time.Hour)
	snapshot.ObservedAt = now
	snapshot.Titles[0].Episodes[0] = feed.Episode{Number: 1, Track: "SUB", ReleasedAt: &confirmedAt}
	result, err := catalogsync.ImportWithOptions(ctx, owner, snapshot, now, catalogsync.ImportOptions{SchedulesOnly: true})
	if err != nil || result.ScheduleRevisions != 1 || result.ReleaseEvents != 1 {
		t.Fatalf("new release could not publish after prediction merge: %+v %v", result, err)
	}

	down, err := os.ReadFile("../../../migrations/000046_retain_published_predictions.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, string(down)); err == nil || !strings.Contains(err.Error(), "refusing to drop") {
		t.Fatalf("prediction event audit may be removed by downgrade: %v", err)
	}
}

func TestReviewedSeasonAnnouncementPreservesOriginalEvent(t *testing.T) {
	owner, writer, _, runtimeDSN := queuedDB(t)
	ctx := context.Background()
	reviewer := connectMergeReviewer(t, owner, runtimeDSN)
	const retired = "30000000-0000-4000-8000-000000000151"
	const survivor = "30000000-0000-4000-8000-000000000152"
	const mapping = "30000000-0000-4000-8000-000000000153"
	queueExec(t, owner, `INSERT INTO anime(id,canonical_title,media_type,status)
		VALUES($1,'Synthetic duplicate','TV','ANNOUNCED'),($2,'Synthetic duplicate','TV','ANNOUNCED')`, retired, survivor)
	queueExec(t, owner, `INSERT INTO data_sources(provider_key,display_name,enabled,policy_url)
		VALUES('synthetic-announcement','Synthetic source',true,'https://example.test/policy')`)
	queueExec(t, owner, `INSERT INTO anime_external_ids(id,anime_id,provider,external_id)
		VALUES($1,$2,'synthetic-announcement','synthetic-id')`, mapping, retired)

	now := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	snapshot := feed.Snapshot{
		Version: 1, Provider: "synthetic-announcement", ObservedAt: now.Add(-time.Hour),
		Titles: []feed.Title{{ExternalID: "synthetic-id", Title: "Synthetic duplicate", MediaType: "TV", Status: "UNKNOWN"}},
	}
	if _, err := catalogsync.Import(ctx, writer, snapshot, now); err != nil {
		t.Fatal(err)
	}
	snapshot.ObservedAt = now
	snapshot.Titles[0].Status = "ANNOUNCED"
	if out, err := catalogsync.Import(ctx, writer, snapshot, now); err != nil || out.SeasonAnnouncements != 1 {
		t.Fatalf("initial announcement: %+v %v", out, err)
	}
	key := "season-announced:" + retired
	var event string
	if err := owner.QueryRow(ctx, "SELECT id::text FROM domain_events WHERE event_key=$1", key).Scan(&event); err != nil {
		t.Fatal(err)
	}
	review := func(expected string, apply bool) (string, error) {
		t.Helper()
		var digest, id string
		err := reviewer.QueryRow(ctx, `SELECT observation_digest,event_id::text
			FROM public.review_catalog_announcement_merge($1,$2,$3::text[]::uuid[],$4,'https://example.test/review/announcement',$5)`,
			retired, survivor, []string{mapping}, expected, apply).Scan(&digest, &id)
		if err == nil && id != event {
			t.Fatalf("unexpected retained announcement: %q", id)
		}
		return digest, err
	}
	digest, err := review("", false)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if got, err := review(digest, true); err != nil || got != digest {
			t.Fatalf("apply or exact replay: %q %v", got, err)
		}
	}
	for _, status := range []string{"UNKNOWN", "ANNOUNCED"} {
		snapshot.ObservedAt = snapshot.ObservedAt.Add(time.Hour)
		snapshot.Titles[0].Status = status
		if out, err := catalogsync.Import(ctx, writer, snapshot, snapshot.ObservedAt); err != nil || out.SeasonAnnouncements != 0 {
			t.Fatalf("announcement replayed during refresh: %+v %v", out, err)
		}
	}
	var preserved bool
	if err := owner.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM domain_events WHERE id=$1 AND event_key=$2 AND aggregate_id=$3
	) AND NOT EXISTS (
		SELECT 1 FROM domain_events WHERE event_key='season-announced:'||$4::uuid
	) AND EXISTS (
		SELECT 1 FROM catalog_metadata WHERE anime_id=$4 AND payload->>'status'='ANNOUNCED'
	)`, event, key, retired, survivor).Scan(&preserved); err != nil || !preserved {
		t.Fatalf("announcement identity or metadata changed incorrectly: %t %v", preserved, err)
	}
	down, err := os.ReadFile("../../../migrations/000048_retain_season_announcement.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, string(down)); err == nil || !strings.Contains(err.Error(), "refusing to drop") {
		t.Fatalf("retained announcement audit may be removed by downgrade: %v", err)
	}
}

func TestReviewedCorrectedCancellationRetainsBothEventsWithoutReplay(t *testing.T) {
	owner, writer, _, runtimeDSN := queuedDB(t)
	ctx := context.Background()
	reviewer := connectMergeReviewer(t, owner, runtimeDSN)
	const retired = "30000000-0000-4000-8000-000000000161"
	const survivor = "30000000-0000-4000-8000-000000000162"
	const mapping = "30000000-0000-4000-8000-000000000163"
	queueExec(t, owner, `INSERT INTO anime(id,canonical_title,media_type,status)
		VALUES($1,'Synthetic duplicate','TV','RELEASING'),($2,'Synthetic duplicate','TV','RELEASING')`, retired, survivor)
	queueExec(t, owner, `INSERT INTO data_sources(provider_key,display_name,enabled,policy_url)
		VALUES('synthetic-corrected-cancellation','Synthetic source',true,'https://example.test/policy')`)
	queueExec(t, owner, `INSERT INTO anime_external_ids(id,anime_id,provider,external_id)
		VALUES($1,$2,'synthetic-corrected-cancellation','synthetic-id')`, mapping, retired)

	snapshot := feed.Snapshot{
		Version: 1, Provider: "synthetic-corrected-cancellation", ObservedAt: time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC),
		Titles: []feed.Title{{ExternalID: "synthetic-id", Title: "Synthetic duplicate", MediaType: "TV", Status: "RELEASING"}},
	}
	options := catalogsync.ImportOptions{CancellationEvents: true, CancellationCorrectionEvents: true}
	refresh := func(status string, cancellations, corrections int) {
		t.Helper()
		snapshot.ObservedAt = snapshot.ObservedAt.Add(time.Hour)
		snapshot.Titles[0].Status = status
		out, err := catalogsync.ImportWithOptions(ctx, writer, snapshot, snapshot.ObservedAt, options)
		if err != nil || out.CancellationEvents != cancellations || out.CancellationCorrectionEvents != corrections {
			t.Fatalf("%s refresh: %+v %v", status, out, err)
		}
	}
	refresh("RELEASING", 0, 0)
	refresh("CANCELLED", 1, 0)

	review := func(expected string, apply bool) (string, []string, error) {
		t.Helper()
		var digest string
		var ids []string
		err := reviewer.QueryRow(ctx, `SELECT observation_digest,ARRAY(SELECT unnest(event_ids)::text)
			FROM public.review_catalog_corrected_cancellation_merge($1,$2,$3::text[]::uuid[],$4,'https://example.test/review/cancellation',$5)`,
			retired, survivor, []string{mapping}, expected, apply).Scan(&digest, &ids)
		return digest, ids, err
	}
	if _, _, err := review("", false); err == nil {
		t.Fatal("cancellation accepted before correction")
	}
	refresh("RELEASING", 0, 1)
	digest, eventIDs, err := review("", false)
	if err != nil || len(eventIDs) != 2 || eventIDs[0] == eventIDs[1] {
		t.Fatalf("unexpected corrected cancellation review: %v %v", eventIDs, err)
	}
	for range 2 {
		if got, ids, err := review(digest, true); err != nil || got != digest || !slices.Equal(ids, eventIDs) {
			t.Fatalf("apply or exact replay: %q %v %v", got, ids, err)
		}
	}
	refresh("CANCELLED", 0, 0)
	refresh("RELEASING", 0, 0)

	var preserved bool
	if err := owner.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM domain_events WHERE id=$1 AND event_type='TITLE_CANCELLED' AND aggregate_id=$3
	) AND EXISTS (
		SELECT 1 FROM domain_events WHERE id=$2 AND event_type='TITLE_CANCELLATION_CORRECTED' AND aggregate_id=$3
		AND payload->>'cancellationEventId'=$1::uuid::text
	) AND NOT EXISTS (
		SELECT 1 FROM domain_events WHERE aggregate_id=$4 AND event_type IN ('TITLE_CANCELLED','TITLE_CANCELLATION_CORRECTED')
	)`, eventIDs[0], eventIDs[1], retired, survivor).Scan(&preserved); err != nil || !preserved {
		t.Fatalf("cancellation and correction identity changed incorrectly: %t %v", preserved, err)
	}
	down, err := os.ReadFile("../../../migrations/000049_retain_corrected_cancellation.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, string(down)); err == nil || !strings.Contains(err.Error(), "refusing to drop") {
		t.Fatalf("retained cancellation audit may be removed by downgrade: %v", err)
	}
}

func TestReviewedActiveCancellationAllowsOneLaterCorrection(t *testing.T) {
	owner, writer, _, runtimeDSN := queuedDB(t)
	ctx := context.Background()
	reviewer := connectMergeReviewer(t, owner, runtimeDSN)
	const retired = "30000000-0000-4000-8000-000000000171"
	const survivor = "30000000-0000-4000-8000-000000000172"
	const mapping = "30000000-0000-4000-8000-000000000173"
	queueExec(t, owner, `INSERT INTO anime(id,canonical_title,media_type,status)
		VALUES($1,'Synthetic duplicate','TV','CANCELLED'),($2,'Synthetic duplicate','TV','CANCELLED')`, retired, survivor)
	queueExec(t, owner, `INSERT INTO data_sources(provider_key,display_name,enabled,policy_url)
		VALUES('synthetic-active-cancellation','Synthetic source',true,'https://example.test/policy')`)
	queueExec(t, owner, `INSERT INTO anime_external_ids(id,anime_id,provider,external_id)
		VALUES($1,$2,'synthetic-active-cancellation','synthetic-id')`, mapping, retired)

	snapshot := feed.Snapshot{
		Version: 1, Provider: "synthetic-active-cancellation", ObservedAt: time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC),
		Titles: []feed.Title{{ExternalID: "synthetic-id", Title: "Synthetic duplicate", MediaType: "TV", Status: "RELEASING"}},
	}
	options := catalogsync.ImportOptions{CancellationEvents: true, CancellationCorrectionEvents: true}
	refresh := func(status string, cancellations, corrections int) {
		t.Helper()
		snapshot.ObservedAt = snapshot.ObservedAt.Add(time.Hour)
		snapshot.Titles[0].Status = status
		out, err := catalogsync.ImportWithOptions(ctx, writer, snapshot, snapshot.ObservedAt, options)
		if err != nil || out.CancellationEvents != cancellations || out.CancellationCorrectionEvents != corrections {
			t.Fatalf("%s refresh: %+v %v", status, out, err)
		}
	}
	refresh("RELEASING", 0, 0)
	refresh("CANCELLED", 1, 0)
	review := func(expected string, apply bool) (string, string, error) {
		t.Helper()
		var digest, id string
		err := reviewer.QueryRow(ctx, `SELECT observation_digest,event_ids[1]::text
			FROM public.review_catalog_active_cancellation_merge($1,$2,$3::text[]::uuid[],$4,'https://example.test/review/active',$5)`,
			retired, survivor, []string{mapping}, expected, apply).Scan(&digest, &id)
		return digest, id, err
	}
	digest, event, err := review("", false)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if got, id, err := review(digest, true); err != nil || got != digest || id != event {
			t.Fatalf("apply or exact replay: %q %q %v", got, id, err)
		}
	}
	refresh("RELEASING", 0, 1)
	refresh("CANCELLED", 0, 0)
	refresh("RELEASING", 0, 0)
	var count int
	if err := owner.QueryRow(ctx, `SELECT count(*) FROM domain_events WHERE aggregate_id=$2
		AND event_type='TITLE_CANCELLATION_CORRECTED' AND event_key='title-cancellation-corrected:'||$1::uuid
		AND payload->>'cancellationEventId'=$1::uuid::text`, event, survivor).Scan(&count); err != nil || count != 1 {
		t.Fatalf("new correction did not refer to the original event: %d %v", count, err)
	}
	if _, err := writer.Exec(ctx, "SELECT review_reference FROM anime_redirects"); err == nil {
		t.Fatal("catalog writer gained access to merge review references")
	}
	var writerRole string
	if err := writer.QueryRow(ctx, "SELECT current_user").Scan(&writerRole); err != nil {
		t.Fatal(err)
	}
	queueExec(t, owner, "GRANT SELECT(review_reference) ON anime_redirects TO "+pgx.Identifier{writerRole}.Sanitize())
	if err := catalogsync.CheckWriter(ctx, writer); err == nil {
		t.Fatal("catalog writer with review reference access passed the privilege check")
	}
}

func TestReviewedMetadataPredictionMergePreservesFullImport(t *testing.T) {
	owner, writer, _, runtimeDSN := queuedDB(t)
	ctx := context.Background()
	reviewer := connectMergeReviewer(t, owner, runtimeDSN)
	const retired = "30000000-0000-4000-8000-000000000181"
	const survivor = "30000000-0000-4000-8000-000000000182"
	const mapping = "30000000-0000-4000-8000-000000000183"
	queueExec(t, owner, `INSERT INTO anime(id,canonical_title,media_type,status)
		VALUES($1,'Synthetic duplicate','TV','UNKNOWN'),($2,'Synthetic duplicate','TV','UNKNOWN')`, retired, survivor)
	queueExec(t, owner, `INSERT INTO data_sources(provider_key,display_name,enabled,policy_url)
		VALUES('synthetic-full-prediction','Synthetic source',true,'https://example.test/policy')`)
	queueExec(t, owner, `INSERT INTO anime_external_ids(id,anime_id,provider,external_id)
		VALUES($1,$2,'synthetic-full-prediction','synthetic-id')`, mapping, retired)

	now := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	prediction := now.Add(24 * time.Hour)
	snapshot := feed.Snapshot{
		Version: 1, Provider: "synthetic-full-prediction", ObservedAt: now,
		Titles: []feed.Title{{
			ExternalID: "synthetic-id", Title: "Synthetic duplicate", MediaType: "TV", Status: "UNKNOWN",
			Genres: []string{"Synthetic adventure"}, Episodes: []feed.Episode{{Number: 1, Track: "SUB", ScheduledAt: &prediction}},
		}},
	}
	if result, err := catalogsync.Import(ctx, writer, snapshot, now); err != nil || result.ScheduleRevisions != 1 || result.ReleaseEvents != 0 {
		t.Fatalf("full import: %+v %v", result, err)
	}
	var schedule string
	if err := owner.QueryRow(ctx, "SELECT id::text FROM airing_schedule WHERE anime_id=$1", retired).Scan(&schedule); err != nil {
		t.Fatal(err)
	}
	review := func(expected string, apply bool) (string, error) {
		t.Helper()
		var digest, id string
		err := reviewer.QueryRow(ctx, `SELECT schedule_digest,schedule_id::text
			FROM public.review_catalog_metadata_prediction_merge($1,$2,$3::text[]::uuid[],$4,'https://example.test/review/full-import',$5)`,
			retired, survivor, []string{mapping}, expected, apply).Scan(&digest, &id)
		if err == nil && id != schedule {
			t.Fatalf("unexpected prediction ID: %q", id)
		}
		return digest, err
	}
	digest, err := review("", false)
	if err != nil {
		t.Fatal(err)
	}
	snapshot.ObservedAt = now.Add(time.Hour)
	snapshot.Titles[0].Genres = []string{"Synthetic mystery"}
	if _, err := catalogsync.Import(ctx, writer, snapshot, snapshot.ObservedAt); err != nil {
		t.Fatal(err)
	}
	if _, err := review(digest, true); err == nil {
		t.Fatal("stale full catalog review accepted")
	}
	digest, err = review("", false)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if got, err := review(digest, true); err != nil || got != digest {
			t.Fatalf("apply or exact replay: %q %v", got, err)
		}
	}
	var preserved bool
	if err := owner.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM catalog_metadata m
		JOIN catalog_base_metadata b USING(anime_id,source_id,observed_at,payload)
		JOIN airing_schedule a USING(anime_id,source_id)
		WHERE m.anime_id=$1 AND a.id=$2 AND a.scheduled_at=$3 AND a.actual_released_at IS NULL
		  AND m.payload->'genres'='["Synthetic mystery"]'::jsonb
	) AND NOT EXISTS (SELECT 1 FROM domain_events WHERE aggregate_id IN ($1,$4))`,
		survivor, schedule, prediction, retired).Scan(&preserved); err != nil || !preserved {
		t.Fatalf("metadata or prediction was lost: %t %v", preserved, err)
	}
	snapshot.ObservedAt = snapshot.ObservedAt.Add(time.Hour)
	if result, err := catalogsync.Import(ctx, writer, snapshot, snapshot.ObservedAt); err != nil || result.ScheduleRevisions != 0 || result.ReleaseEvents != 0 {
		t.Fatalf("later refresh duplicated transferred history: %+v %v", result, err)
	}
}

func TestReviewedMetadataReleaseMergePreservesFullImport(t *testing.T) {
	for _, published := range []bool{false, true} {
		t.Run(fmt.Sprintf("published=%t", published), func(t *testing.T) {
			testReviewedMetadataReleaseMerge(t, published)
		})
	}
}

func testReviewedMetadataReleaseMerge(t *testing.T, published bool) {
	owner, writer, _, runtimeDSN := queuedDB(t)
	ctx := context.Background()
	reviewer := connectMergeReviewer(t, owner, runtimeDSN)
	const retired = "30000000-0000-4000-8000-000000000191"
	const survivor = "30000000-0000-4000-8000-000000000192"
	const mapping = "30000000-0000-4000-8000-000000000193"
	queueExec(t, owner, `INSERT INTO anime(id,canonical_title)
		VALUES($1,'Synthetic duplicate'),($2,'Synthetic duplicate')`, retired, survivor)
	queueExec(t, owner, `INSERT INTO data_sources(provider_key,display_name,enabled,policy_url)
		VALUES('synthetic-full-release','Synthetic source',true,'https://example.test/policy')`)
	queueExec(t, owner, `INSERT INTO anime_external_ids(id,anime_id,provider,external_id)
		VALUES($1,$2,'synthetic-full-release','synthetic-id')`, mapping, retired)

	confirmedAt := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	now := confirmedAt.Add(time.Hour)
	snapshot := feed.Snapshot{
		Version: 1, Provider: "synthetic-full-release", ObservedAt: confirmedAt.Add(-time.Hour),
		Titles: []feed.Title{{
			ExternalID: "synthetic-id", Title: "Synthetic duplicate", MediaType: "TV", Status: "UNKNOWN",
			Episodes: []feed.Episode{{Number: 1, Track: "SUB", ScheduledAt: &confirmedAt}},
		}},
	}
	if published {
		if result, err := catalogsync.Import(ctx, writer, snapshot, now); err != nil || result.ScheduleRevisions != 1 {
			t.Fatalf("initial prediction: %+v %v", result, err)
		}
	}
	snapshot.ObservedAt = now
	snapshot.Titles[0].Episodes[0].ReleasedAt = &confirmedAt
	result, err := catalogsync.Import(ctx, writer, snapshot, now)
	if err != nil || result.ScheduleRevisions != 1 || (result.ReleaseEvents == 1) != published {
		t.Fatalf("confirmed full import: %+v %v", result, err)
	}
	var schedule string
	if err := owner.QueryRow(ctx, "SELECT id::text FROM airing_schedule WHERE anime_id=$1 AND actual_released_at IS NOT NULL", retired).Scan(&schedule); err != nil {
		t.Fatal(err)
	}
	review := func(expected string, apply, preserve bool) (string, error) {
		t.Helper()
		var digest, id string
		var events []string
		err := reviewer.QueryRow(ctx, `SELECT schedule_digest,schedule_id::text,ARRAY(SELECT unnest(event_ids)::text)
			FROM public.review_catalog_metadata_schedule_merge($1,$2,$3::text[]::uuid[],$4,'https://example.test/review/full-release',$5,true,$6)`,
			retired, survivor, []string{mapping}, expected, apply, preserve).Scan(&digest, &id, &events)
		if err == nil && (id != schedule || (len(events) == 1) != published) {
			t.Fatalf("unexpected schedule or events: %q %v", id, events)
		}
		return digest, err
	}
	if _, err := review("", false, !published); err == nil {
		t.Fatal("review accepted the wrong event mode")
	}
	digest, err := review("", false, published)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if got, err := review(digest, true, published); err != nil || got != digest {
			t.Fatalf("apply or exact replay: %q %v", got, err)
		}
	}
	var preserved bool
	if err := owner.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM catalog_metadata m
		JOIN catalog_base_metadata b USING(anime_id,source_id,observed_at,payload)
		JOIN airing_schedule a USING(anime_id,source_id)
		WHERE m.anime_id=$1 AND a.id=$2 AND a.actual_released_at=$3
	) AND NOT EXISTS (SELECT 1 FROM domain_events WHERE aggregate_id=$1)
	  AND (EXISTS (SELECT 1 FROM domain_events WHERE aggregate_id=$4 AND event_type='EPISODE_RELEASED'))=$5`,
		survivor, schedule, confirmedAt, retired, published).Scan(&preserved); err != nil || !preserved {
		t.Fatalf("metadata, confirmation, or original event not preserved: %t %v", preserved, err)
	}
	snapshot.ObservedAt = now.Add(time.Hour)
	if result, err := catalogsync.Import(ctx, writer, snapshot, snapshot.ObservedAt); err != nil || result.ScheduleRevisions != 0 || result.ReleaseEvents != 0 {
		t.Fatalf("refresh duplicated a transferred episode: %+v %v", result, err)
	}
}

func TestReviewedLabelMergePreservesChoiceAndAuditPayloads(t *testing.T) {
	owner, writer, curator, _, runtimeDSN := fieldReviewDB(t)
	ctx := context.Background()
	reviewer := connectMergeReviewer(t, owner, runtimeDSN)
	retired, baseline, observedAt := fieldFixture(t, owner)
	const survivor = "30000000-0000-4000-8000-000000000201"
	queueExec(t, owner, "INSERT INTO anime(id,canonical_title) VALUES($1,'Synthetic Field Title')", survivor)

	var mappings []string
	if err := owner.QueryRow(ctx, "SELECT array_agg(id::text ORDER BY id) FROM anime_external_ids WHERE anime_id=$1", retired).Scan(&mappings); err != nil {
		t.Fatal(err)
	}
	first := labelReview(retired, "genres", []string{"First reviewed genre"}, 0, observedAt.Add(time.Hour))
	if _, err := catalogsync.ReviewFields(ctx, curator, first, time.Now(), true); err != nil {
		t.Fatal(err)
	}
	review := func(expected string, apply bool) (string, error) {
		t.Helper()
		var digest, field string
		err := reviewer.QueryRow(ctx, `SELECT observation_digest,reviewed_field
			FROM public.review_catalog_field_choice_merge($1,$2,$3::text[]::uuid[],$4,'https://example.test/review/genre',$5)`,
			retired, survivor, mappings, expected, apply).Scan(&digest, &field)
		if err == nil && field != "genres" {
			t.Fatalf("unexpected reviewed field: %q", field)
		}
		return digest, err
	}
	digest, err := review("", false)
	if err != nil {
		t.Fatal(err)
	}
	second := labelReview(retired, "genres", []string{"Second reviewed genre"}, 1, observedAt.Add(2*time.Hour))
	if _, err := catalogsync.ReviewFields(ctx, curator, second, time.Now(), true); err != nil {
		t.Fatal(err)
	}
	if _, err := review(digest, true); err == nil {
		t.Fatal("stale curated choice accepted")
	}
	digest, err = review("", false)
	if err != nil {
		t.Fatal(err)
	}
	var originalAudits string
	if err := owner.QueryRow(ctx, `SELECT jsonb_agg(payload ORDER BY revision)::text
		FROM catalog_field_choice_audits WHERE anime_id=$1`, retired).Scan(&originalAudits); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if got, err := review(digest, true); err != nil || got != digest {
			t.Fatalf("apply or exact replay: %q %v", got, err)
		}
	}
	var movedAudits string
	if err := owner.QueryRow(ctx, `SELECT jsonb_agg(payload ORDER BY revision)::text
		FROM catalog_field_choice_audits WHERE anime_id=$1`, survivor).Scan(&movedAudits); err != nil || movedAudits != originalAudits {
		t.Fatalf("audit payloads changed when moving the choice: %v", err)
	}
	baseline.ObservedAt = observedAt.Add(3 * time.Hour)
	baseline.Titles[0].Genres = []string{"Refreshed primary genre"}
	if _, err := catalogsync.Import(ctx, writer, baseline, time.Now()); err != nil {
		t.Fatal(err)
	}
	var retained bool
	if err := owner.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM catalog_metadata m JOIN catalog_base_metadata b USING(anime_id)
		JOIN catalog_field_choices c USING(anime_id)
		WHERE m.anime_id=$1 AND c.field='genres' AND c.revision=2
		  AND m.payload->'genres'='["Second reviewed genre"]'::jsonb
		  AND b.payload->'genres'='["Refreshed primary genre"]'::jsonb
	)`, survivor).Scan(&retained); err != nil || !retained {
		t.Fatalf("later refresh lost selected genre or primary metadata: %t %v", retained, err)
	}
}

func TestReviewedFieldsMergePreservesCombinedProjectionAndAuditPayloads(t *testing.T) {
	owner, writer, curator, _, runtimeDSN := fieldReviewDB(t)
	ctx := context.Background()
	reviewer := connectMergeReviewer(t, owner, runtimeDSN)
	retired, baseline, observedAt := fieldFixture(t, owner)
	const survivor = "30000000-0000-4000-8000-000000000202"
	queueExec(t, owner, "INSERT INTO anime(id,canonical_title,episode_count) VALUES($1,'Synthetic Field Title',0)", survivor)

	var mappings []string
	if err := owner.QueryRow(ctx, "SELECT array_agg(id::text ORDER BY id) FROM anime_external_ids WHERE anime_id=$1", retired).Scan(&mappings); err != nil {
		t.Fatal(err)
	}
	first := labelReview(retired, "genres", []string{"First reviewed genre"}, 0, observedAt.Add(time.Hour))
	zero := scalarReview(retired, "episodeCount", "0", 0, first.ReviewedAt)
	studio := labelReview(retired, "studios", []string{"Selected studio"}, 0, first.ReviewedAt)
	first.Selections = append(first.Selections, zero.Selections[0], studio.Selections[0])
	if _, err := catalogsync.ReviewFields(ctx, curator, first, time.Now(), true); err != nil {
		t.Fatal(err)
	}
	review := func(expected string, apply bool) (string, error) {
		t.Helper()
		var digest string
		var fields []string
		err := reviewer.QueryRow(ctx, `SELECT observation_digest,reviewed_fields
			FROM public.review_catalog_field_choices_merge($1,$2,$3::text[]::uuid[],$4,'https://example.test/review/genre',$5)`,
			retired, survivor, mappings, expected, apply).Scan(&digest, &fields)
		if err == nil && !slices.Equal(fields, []string{"episodeCount", "genres", "studios"}) {
			t.Fatalf("unexpected reviewed fields: %q", fields)
		}
		return digest, err
	}
	digest, err := review("", false)
	if err != nil {
		t.Fatal(err)
	}
	second := labelReview(retired, "genres", []string{"Second reviewed genre"}, 1, observedAt.Add(2*time.Hour))
	one := 1
	second.Selections = append(second.Selections, catalogsync.FieldSelection{AnimeID: retired, Field: "studios", Mode: "BASE", ExpectedRevision: &one})
	if _, err := catalogsync.ReviewFields(ctx, curator, second, time.Now(), true); err != nil {
		t.Fatal(err)
	}
	if _, err := review(digest, true); err == nil {
		t.Fatal("stale curated choice accepted")
	}
	digest, err = review("", false)
	if err != nil {
		t.Fatal(err)
	}
	var originalAudits string
	if err := owner.QueryRow(ctx, `SELECT jsonb_agg(payload ORDER BY field,revision)::text
		FROM catalog_field_choice_audits WHERE anime_id=$1`, retired).Scan(&originalAudits); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if got, err := review(digest, true); err != nil || got != digest {
			t.Fatalf("apply or exact replay: %q %v", got, err)
		}
	}
	var movedAudits string
	if err := owner.QueryRow(ctx, `SELECT jsonb_agg(payload ORDER BY field,revision)::text
		FROM catalog_field_choice_audits WHERE anime_id=$1`, survivor).Scan(&movedAudits); err != nil || movedAudits != originalAudits {
		t.Fatalf("audit payloads changed when moving the choice: %v", err)
	}
	baseline.ObservedAt = observedAt.Add(3 * time.Hour)
	baseline.Titles[0].Studios = []string{"Refreshed primary studio"}
	baseline.Titles[0].Genres = []string{"Refreshed primary genre"}
	if _, err := catalogsync.Import(ctx, writer, baseline, time.Now()); err != nil {
		t.Fatal(err)
	}
	var retained bool
	if err := owner.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM catalog_metadata m JOIN catalog_base_metadata b USING(anime_id)
		JOIN catalog_field_choices c USING(anime_id)
		WHERE m.anime_id=$1 AND c.field='genres' AND c.revision=2
		  AND EXISTS (SELECT 1 FROM catalog_field_choices WHERE anime_id=$1 AND field='studios' AND mode='BASE' AND revision=2)
		  AND m.payload->'episodeCount'='0'::jsonb
		  AND m.payload->'studios'='["Refreshed primary studio"]'::jsonb
		  AND m.payload->'genres'='["Second reviewed genre"]'::jsonb
		  AND b.payload->'genres'='["Refreshed primary genre"]'::jsonb
	)`, survivor).Scan(&retained); err != nil || !retained {
		t.Fatalf("later refresh lost selected genre or primary metadata: %t %v", retained, err)
	}
}

func TestReviewedSideStoriesMergePreservesBothDirections(t *testing.T) {
	_, owner, _, runtimeDSN := testDB(t)
	ctx := context.Background()
	reviewer := connectMergeReviewer(t, owner, runtimeDSN)
	const retired = "30000000-0000-4000-8000-000000000221"
	const survivor = "30000000-0000-4000-8000-000000000222"
	const neighbor = "10000000-0000-4000-8000-000000000001"
	const other = "30000000-0000-4000-8000-000000000223"
	const incoming = "30000000-0000-4000-8000-000000000224"
	const outgoing = "30000000-0000-4000-8000-000000000225"
	const source = "30000000-0000-4000-8000-000000000226"
	const mapping = "30000000-0000-4000-8000-000000000227"
	queueExec(t, owner, "INSERT INTO anime(id,canonical_title) VALUES($1,'Synthetic duplicate'),($2,'Synthetic duplicate'),($3,'Synthetic side story')", retired, survivor, other)
	queueExec(t, owner, `INSERT INTO data_sources(id,provider_key,display_name,enabled,policy_url)
		VALUES($1,'synthetic-side-story','Synthetic side story source',true,'https://example.test/policy')`, source)
	queueExec(t, owner, `INSERT INTO anime_relations(id,source_anime_id,target_anime_id,relation_type,source_id,confidence)
		VALUES($1,$2,$3,'SIDE_STORY',$4,0.75),($5,$3,$6,'SIDE_STORY',$4,0.95)`, incoming, neighbor, retired, source, outgoing, other)
	queueExec(t, owner, `INSERT INTO anime_external_ids(id,anime_id,provider,external_id)
		VALUES($1,$2,'synthetic-side-story','old-synthetic-id')`, mapping, retired)
	review := func(expected string, apply bool) (string, error) {
		t.Helper()
		var digest string
		var ids, maps []string
		err := reviewer.QueryRow(ctx, `SELECT relation_digest, ARRAY(SELECT unnest(relation_ids)::text), ARRAY(SELECT unnest(mapping_ids)::text)
			FROM public.review_catalog_side_stories_merge($1,$2,ARRAY[$3::text::uuid],$4,'https://example.test/review/side-stories',$5)`,
			retired, survivor, mapping, expected, apply).Scan(&digest, &ids, &maps)
		if err == nil && (!slices.Equal(ids, []string{incoming, outgoing}) || !slices.Equal(maps, []string{mapping})) {
			t.Fatalf("unexpected side story review %v %v", ids, maps)
		}
		return digest, err
	}
	digest, err := review("", false)
	if err != nil {
		t.Fatal(err)
	}
	queueExec(t, owner, "UPDATE anime_relations SET confidence=0.8 WHERE id=$1", incoming)
	if _, err := review(digest, true); err == nil || !strings.Contains(err.Error(), "changed since review") {
		t.Fatalf("stale review result: %v", err)
	}
	digest, err = review("", false)
	if err != nil {
		t.Fatal(err)
	}
	queueExec(t, owner, "INSERT INTO anime_relations(source_anime_id,target_anime_id,relation_type) VALUES($1,$2,'SIDE_STORY')", survivor, other)
	if _, err := review(digest, true); err == nil || !strings.Contains(err.Error(), "would conflict") {
		t.Fatalf("colliding review result: %v", err)
	}
	queueExec(t, owner, "DELETE FROM anime_relations WHERE source_anime_id=$1 AND target_anime_id=$2", survivor, other)
	for range 2 {
		if got, err := review(digest, true); err != nil || got != digest {
			t.Fatalf("apply or exact replay: %q %v", got, err)
		}
	}
	var transferred int
	if err := owner.QueryRow(ctx, `SELECT count(*) FROM anime_relations r
		WHERE r.source_id=$1 AND r.relation_type='SIDE_STORY' AND
			((r.id=$2 AND r.source_anime_id=$3 AND r.target_anime_id=$4 AND r.confidence=0.8) OR
			 (r.id=$5 AND r.source_anime_id=$4 AND r.target_anime_id=$6 AND r.confidence=0.95))`,
		source, incoming, neighbor, survivor, outgoing, other).Scan(&transferred); err != nil || transferred != 2 {
		t.Fatalf("edge provenance or direction changed: %d %v", transferred, err)
	}
}

func TestReviewedMetadataSideStoriesPreserveImportAndRefresh(t *testing.T) {
	owner, writer, _, runtimeDSN := queuedDB(t)
	ctx := context.Background()
	reviewer := connectMergeReviewer(t, owner, runtimeDSN)
	const retired = "30000000-0000-4000-8000-000000000231"
	const survivor = "30000000-0000-4000-8000-000000000232"
	const mapping = "30000000-0000-4000-8000-000000000233"
	const provider = "synthetic-imported-side-stories"
	queueExec(t, owner, `INSERT INTO anime(id,canonical_title,media_type,status)
		VALUES($1,'Synthetic duplicate','TV','UNKNOWN'),($2,'Synthetic duplicate','TV','UNKNOWN')`, retired, survivor)
	queueExec(t, owner, `INSERT INTO data_sources(provider_key,display_name,enabled,policy_url)
		VALUES($1,'Synthetic source',true,'https://example.test/policy')`, provider)
	queueExec(t, owner, `INSERT INTO anime_external_ids(id,anime_id,provider,external_id)
		VALUES($1,$2,$3,'synthetic-main')`, mapping, retired, provider)

	now := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	snapshot := feed.Snapshot{Version: 1, Provider: provider, ObservedAt: now, Titles: []feed.Title{
		{ExternalID: "synthetic-main", Title: "Synthetic duplicate", MediaType: "TV", Status: "UNKNOWN", Relations: []feed.Relation{
			{ExternalID: "synthetic-one", Type: "SIDE_STORY"}, {ExternalID: "synthetic-two", Type: "SIDE_STORY"},
		}},
		{ExternalID: "synthetic-one", Title: "Synthetic first side story", MediaType: "TV", Status: "UNKNOWN"},
		{ExternalID: "synthetic-two", Title: "Synthetic second side story", MediaType: "TV", Status: "UNKNOWN"},
	}}
	if _, err := catalogsync.Import(ctx, writer, snapshot, now); err != nil {
		t.Fatal(err)
	}
	var originalIDs []string
	if err := owner.QueryRow(ctx, "SELECT array_agg(id::text ORDER BY id) FROM anime_relations WHERE source_anime_id=$1", retired).Scan(&originalIDs); err != nil || len(originalIDs) != 2 {
		t.Fatalf("imported relation IDs: %v %v", originalIDs, err)
	}
	review := func(expected string, apply bool) (string, error) {
		t.Helper()
		var digest string
		var ids []string
		err := reviewer.QueryRow(ctx, `SELECT relation_digest, ARRAY(SELECT unnest(relation_ids)::text)
			FROM public.review_catalog_metadata_side_stories_merge($1,$2,ARRAY[$3::text::uuid],$4,'https://example.test/review/imported-side-stories',$5)`,
			retired, survivor, mapping, expected, apply).Scan(&digest, &ids)
		if err == nil && !slices.Equal(ids, originalIDs) {
			t.Fatalf("relation IDs changed: %v", ids)
		}
		return digest, err
	}
	digest, err := review("", false)
	if err != nil {
		t.Fatal(err)
	}
	snapshot.ObservedAt = now.Add(time.Hour)
	snapshot.Titles[0].Genres = []string{"Synthetic adventure"}
	if _, err := catalogsync.Import(ctx, writer, snapshot, snapshot.ObservedAt); err != nil {
		t.Fatal(err)
	}
	if _, err := review(digest, true); err == nil || !strings.Contains(err.Error(), "changed since review") {
		t.Fatalf("changed metadata accepted: %v", err)
	}
	claims := snapshot.Titles[0].Relations
	snapshot.ObservedAt = now.Add(2 * time.Hour)
	snapshot.Titles[0].Relations = append(claims, feed.Relation{ExternalID: "synthetic-unresolved", Type: "SIDE_STORY"})
	if _, err := catalogsync.Import(ctx, writer, snapshot, snapshot.ObservedAt); err != nil {
		t.Fatal(err)
	}
	if _, err := review("", false); err == nil || !strings.Contains(err.Error(), "claims do not match") {
		t.Fatalf("unresolved claim was accepted: %v", err)
	}
	snapshot.ObservedAt = now.Add(3 * time.Hour)
	snapshot.Titles[0].Relations = claims
	if _, err := catalogsync.Import(ctx, writer, snapshot, snapshot.ObservedAt); err != nil {
		t.Fatal(err)
	}
	digest, err = review("", false)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if got, err := review(digest, true); err != nil || got != digest {
			t.Fatalf("apply or exact replay: %q %v", got, err)
		}
	}
	snapshot.ObservedAt = now.Add(4 * time.Hour)
	snapshot.Titles[0].Genres = []string{"Synthetic refreshed genre"}
	if _, err := catalogsync.Import(ctx, writer, snapshot, snapshot.ObservedAt); err != nil {
		t.Fatal(err)
	}
	var refreshed bool
	var ids []string
	if err := owner.QueryRow(ctx, `SELECT b.payload=m.payload AND b.observed_at=$2 AND m.observed_at=$2 AND
		m.payload->'genres'='["Synthetic refreshed genre"]'::jsonb,
		ARRAY(SELECT r.id::text FROM anime_relations r WHERE r.source_anime_id=$1 ORDER BY r.id)
		FROM catalog_metadata m JOIN catalog_base_metadata b USING(anime_id) WHERE m.anime_id=$1`,
		survivor, snapshot.ObservedAt).Scan(&refreshed, &ids); err != nil || !refreshed || !slices.Equal(ids, originalIDs) {
		t.Fatalf("refresh failed or replaced relation IDs: %v %v %v", refreshed, ids, err)
	}
}

func TestReviewedIncomingSideStoriesKeepOriginalClaims(t *testing.T) {
	owner, writer, _, runtimeDSN := queuedDB(t)
	ctx := context.Background()
	reviewer := connectMergeReviewer(t, owner, runtimeDSN)
	const retired = "30000000-0000-4000-8000-000000000241"
	const survivor = "30000000-0000-4000-8000-000000000242"
	const mapping = "30000000-0000-4000-8000-000000000243"
	const provider = "synthetic-incoming-side-stories"
	queueExec(t, owner, `INSERT INTO anime(id,canonical_title)
		VALUES($1,'Synthetic duplicate'),($2,'Synthetic duplicate')`, retired, survivor)
	queueExec(t, owner, `INSERT INTO data_sources(provider_key,display_name,enabled,policy_url)
		VALUES($1,'Synthetic source',true,'https://example.test/policy')`, provider)
	queueExec(t, owner, `INSERT INTO anime_external_ids(id,anime_id,provider,external_id)
		VALUES($1,$2,$3,'synthetic-target')`, mapping, retired, provider)

	now := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	snapshot := feed.Snapshot{Version: 1, Provider: provider, ObservedAt: now, Titles: []feed.Title{
		{ExternalID: "synthetic-one", Title: "Synthetic first story", MediaType: "TV", Status: "UNKNOWN", Relations: []feed.Relation{{ExternalID: "synthetic-target", Type: "SIDE_STORY"}}},
		{ExternalID: "synthetic-two", Title: "Synthetic second story", MediaType: "TV", Status: "UNKNOWN", Relations: []feed.Relation{{ExternalID: "synthetic-target", Type: "SIDE_STORY"}}},
	}}
	if _, err := catalogsync.Import(ctx, writer, snapshot, now); err != nil {
		t.Fatal(err)
	}

	var originalIDs []string
	if err := owner.QueryRow(ctx, "SELECT array_agg(id::text ORDER BY id) FROM anime_relations WHERE target_anime_id=$1", retired).Scan(&originalIDs); err != nil || len(originalIDs) != 2 {
		t.Fatalf("imported relation IDs: %v %v", originalIDs, err)
	}
	review := func(expected string, apply bool) (string, error) {
		t.Helper()
		var digest string
		var ids, maps []string
		err := reviewer.QueryRow(ctx, `SELECT relation_digest, ARRAY(SELECT unnest(relation_ids)::text), ARRAY(SELECT unnest(mapping_ids)::text)
			FROM public.review_catalog_claimed_side_story_merge($1,$2,ARRAY[$3::text::uuid],$4,'https://example.test/review/incoming-side-stories',$5,'incoming')`,
			retired, survivor, mapping, expected, apply).Scan(&digest, &ids, &maps)
		if err == nil && (!slices.Equal(ids, originalIDs) || !slices.Equal(maps, []string{mapping})) {
			t.Fatalf("review IDs changed: %v %v", ids, maps)
		}
		return digest, err
	}
	digest, err := review("", false)
	if err != nil {
		t.Fatal(err)
	}
	snapshot.ObservedAt = now.Add(time.Hour)
	if _, err := catalogsync.Import(ctx, writer, snapshot, snapshot.ObservedAt); err != nil {
		t.Fatal(err)
	}
	if _, err := review(digest, true); err == nil || !strings.Contains(err.Error(), "changed since review") {
		t.Fatalf("changed metadata accepted: %v", err)
	}
	digest, err = review("", false)
	if err != nil {
		t.Fatal(err)
	}
	queueExec(t, owner, "CREATE TABLE synthetic_title_dependency (anime_id uuid REFERENCES anime(id))")
	queueExec(t, owner, "INSERT INTO synthetic_title_dependency VALUES ($1)", retired)
	if _, err := review(digest, true); err == nil || !strings.Contains(err.Error(), "has dependent records") {
		t.Fatalf("unhandled dependency was accepted: %v", err)
	}
	var unmoved bool
	if err := owner.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM anime_external_ids WHERE anime_id=$1 AND id=$2)
		AND (SELECT count(*) FROM anime_relations WHERE target_anime_id=$1)=2`,
		retired, mapping).Scan(&unmoved); err != nil || !unmoved {
		t.Fatalf("failed merge left partial changes: %v %v", unmoved, err)
	}
	queueExec(t, owner, "DROP TABLE synthetic_title_dependency")
	for range 2 {
		if got, err := review(digest, true); err != nil || got != digest {
			t.Fatalf("apply or exact replay: %q %v", got, err)
		}
	}
	snapshot.ObservedAt = now.Add(2 * time.Hour)
	if _, err := catalogsync.Import(ctx, writer, snapshot, snapshot.ObservedAt); err != nil {
		t.Fatal(err)
	}
	var ids []string
	if err := owner.QueryRow(ctx, `SELECT array_agg(r.id::text ORDER BY r.id)
		FROM anime_relations r JOIN catalog_metadata m ON m.anime_id=r.source_anime_id AND m.source_id=r.source_id
		WHERE r.target_anime_id=$1 AND m.observed_at=$2 AND m.payload->'relations'->0->>'externalId'='synthetic-target'`,
		survivor, snapshot.ObservedAt).Scan(&ids); err != nil || !slices.Equal(ids, originalIDs) {
		t.Fatalf("refresh altered claims or replaced relation IDs: %v %v", ids, err)
	}
}

func TestReviewedMetadataIncomingSideStoriesPreserveBothDependencies(t *testing.T) {
	testReviewedMetadataSideStoryClaims(t, false)
}

func TestReviewedBidirectionalSideStoriesPreserveClaims(t *testing.T) {
	testReviewedMetadataSideStoryClaims(t, true)
}

func testReviewedMetadataSideStoryClaims(t *testing.T, bidirectional bool) {
	t.Helper()
	mode := "metadata-incoming"
	migration := "000058_retain_metadata_incoming_side_stories"
	expectedRelations := 2
	if bidirectional {
		mode = "bidirectional"
		migration = "000059_retain_bidirectional_side_stories"
		expectedRelations++
	}
	owner, writer, _, runtimeDSN := queuedDB(t)
	ctx := context.Background()
	reviewer := connectMergeReviewer(t, owner, runtimeDSN)
	const retired = "30000000-0000-4000-8000-000000000251"
	const survivor = "30000000-0000-4000-8000-000000000252"
	const mapping = "30000000-0000-4000-8000-000000000253"
	const provider = "synthetic-metadata-incoming-side-stories"
	queueExec(t, owner, `INSERT INTO anime(id,canonical_title)
		VALUES($1,'Synthetic duplicate'),($2,'Synthetic duplicate')`, retired, survivor)
	queueExec(t, owner, `INSERT INTO data_sources(provider_key,display_name,enabled,policy_url)
		VALUES($1,'Synthetic source',true,'https://example.test/policy')`, provider)
	queueExec(t, owner, `INSERT INTO anime_external_ids(id,anime_id,provider,external_id)
		VALUES($1,$2,$3,'synthetic-target')`, mapping, retired, provider)

	now := time.Date(2026, 2, 3, 0, 0, 0, 0, time.UTC)
	snapshot := feed.Snapshot{Version: 1, Provider: provider, ObservedAt: now, Titles: []feed.Title{
		{ExternalID: "synthetic-one", Title: "Synthetic first story", MediaType: "TV", Status: "UNKNOWN", Relations: []feed.Relation{{ExternalID: "synthetic-target", Type: "SIDE_STORY"}}},
		{ExternalID: "synthetic-two", Title: "Synthetic second story", MediaType: "TV", Status: "UNKNOWN", Relations: []feed.Relation{{ExternalID: "synthetic-target", Type: "SIDE_STORY"}}},
	}}
	if _, err := catalogsync.Import(ctx, writer, snapshot, now); err != nil {
		t.Fatal(err)
	}
	var sourceID string
	if err := owner.QueryRow(ctx, "SELECT id::text FROM data_sources WHERE provider_key=$1", provider).Scan(&sourceID); err != nil {
		t.Fatal(err)
	}
	queueExec(t, owner, `INSERT INTO catalog_base_metadata(anime_id,source_id,observed_at,payload)
		VALUES($1,$2,$3,'{"externalId":"synthetic-target","relations":[],"episodes":[],"genres":["Synthetic"]}')`,
		retired, sourceID, now)
	queueExec(t, owner, `INSERT INTO catalog_metadata(anime_id,source_id,observed_at,payload)
		SELECT anime_id,source_id,observed_at,payload FROM catalog_base_metadata WHERE anime_id=$1`, retired)

	if bidirectional {
		queueExec(t, owner, `UPDATE catalog_base_metadata SET payload=payload ||
			'{"relations":[{"externalId":"synthetic-one","type":"SIDE_STORY"}]}' WHERE anime_id=$1`, retired)
		queueExec(t, owner, `UPDATE catalog_metadata m SET payload=b.payload
			FROM catalog_base_metadata b WHERE m.anime_id=$1 AND b.anime_id=m.anime_id`, retired)
		queueExec(t, owner, `INSERT INTO anime_relations(source_anime_id,target_anime_id,source_id,relation_type)
			SELECT $1,anime_id,$2,'SIDE_STORY' FROM anime_external_ids WHERE provider=$3 AND external_id='synthetic-one'`,
			retired, sourceID, provider)
	}

	review := func(expected string, apply bool) (string, []string, error) {
		t.Helper()
		var digest string
		var relations, mappings []string
		err := reviewer.QueryRow(ctx, `SELECT relation_digest,
			ARRAY(SELECT unnest(relation_ids)::text), ARRAY(SELECT unnest(mapping_ids)::text)
			FROM public.review_catalog_claimed_side_story_merge(
				$1,$2,ARRAY[$3::text::uuid],$4,'https://example.test/review/combined-incoming-side-stories',$5,$6)`,
			retired, survivor, mapping, expected, apply, mode).Scan(&digest, &relations, &mappings)
		if err == nil && (!slices.Equal(mappings, []string{mapping}) || len(relations) != expectedRelations) {
			t.Fatalf("unexpected reviewed dependencies: mappings=%v relations=%v", mappings, relations)
		}
		return digest, relations, err
	}

	queueExec(t, owner, "INSERT INTO users(email) VALUES('private-side-story-review@example.test')")
	queueExec(t, owner, `INSERT INTO personal_match_dismissals(user_id,anime_id)
		SELECT id,$1 FROM users WHERE email='private-side-story-review@example.test'`, retired)
	if _, _, err := review("", false); err == nil || !strings.Contains(err.Error(), "retired title has dependent records") ||
		strings.Contains(err.Error(), "personal_match_dismissals") {
		t.Fatalf("private dependency was missed or exposed: %v", err)
	}
	queueExec(t, owner, "DELETE FROM personal_match_dismissals WHERE anime_id=$1", retired)
	queueExec(t, owner, `INSERT INTO domain_events(event_key,event_type,aggregate_type,aggregate_id,payload)
		VALUES('synthetic-side-story-preview','EPISODE_RELEASED','ANIME',$1,'{}')`, retired)
	if _, _, err := review("", false); err == nil || !strings.Contains(err.Error(), "retired title has indirect catalog dependencies") {
		t.Fatalf("published event did not block preview: %v", err)
	}
	queueExec(t, owner, "DELETE FROM domain_events WHERE event_key='synthetic-side-story-preview'")
	digest, relationIDs, err := review("", false)
	if err != nil {
		t.Fatal(err)
	}
	if bidirectional {
		queueExec(t, owner, `UPDATE anime_relations SET source_id=NULL WHERE source_anime_id=$1`, retired)
		if _, _, err := review(digest, true); err == nil || !strings.Contains(err.Error(), "provenance") {
			t.Fatalf("changed outgoing provenance accepted: %v", err)
		}
		queueExec(t, owner, `UPDATE anime_relations SET source_id=$2 WHERE source_anime_id=$1`, retired, sourceID)
	}
	queueExec(t, owner, `UPDATE catalog_metadata SET observed_at=$2,payload=payload || '{"genres":["Changed"]}'
		WHERE anime_id=$1`, retired, now.Add(time.Hour))
	queueExec(t, owner, `UPDATE catalog_base_metadata SET observed_at=$2,payload=payload || '{"genres":["Changed"]}'
		WHERE anime_id=$1`, retired, now.Add(time.Hour))
	if _, _, err := review(digest, true); err == nil || !strings.Contains(err.Error(), "changed since review") {
		t.Fatalf("changed metadata accepted: %v", err)
	}

	digest, relationIDs, err = review("", false)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if got, appliedRelations, err := review(digest, true); err != nil || got != digest || !slices.Equal(appliedRelations, relationIDs) {
			t.Fatalf("apply or replay: digest=%q relations=%v err=%v", got, appliedRelations, err)
		}
	}
	var retained bool
	if err := owner.QueryRow(ctx, `SELECT m.anime_id=$1 AND b.anime_id=$1
		AND m.source_id=b.source_id AND m.observed_at=b.observed_at AND m.payload=b.payload
		FROM catalog_metadata m JOIN catalog_base_metadata b USING(anime_id) WHERE m.anime_id=$1`,
		survivor).Scan(&retained); err != nil || !retained {
		t.Fatalf("primary metadata was not preserved: retained=%t err=%v", retained, err)
	}
	var mappingCount, incomingCount, outgoingCount int
	if err := owner.QueryRow(ctx, "SELECT count(*) FROM anime_external_ids WHERE anime_id=$1 AND id=$2", survivor, mapping).Scan(&mappingCount); err != nil {
		t.Fatal(err)
	}
	if err := owner.QueryRow(ctx, `SELECT count(*) FILTER (WHERE target_anime_id=$1),
		count(*) FILTER (WHERE source_anime_id=$1)
		FROM anime_relations WHERE id::text=ANY($2) AND source_id=$3`, survivor, relationIDs, sourceID).
		Scan(&incomingCount, &outgoingCount); err != nil {
		t.Fatal(err)
	}
	if mappingCount != 1 || incomingCount != 2 || outgoingCount != expectedRelations-2 {
		t.Fatalf("combined dependencies were not preserved: mappings=%d incoming=%d outgoing=%d", mappingCount, incomingCount, outgoingCount)
	}
	rollbackSQL, err := os.ReadFile("../../../migrations/" + migration + ".down.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, string(rollbackSQL)); err == nil || !strings.Contains(err.Error(), "refusing to drop") {
		t.Fatalf("rollback discarded the recorded merge: %v", err)
	}
}

func TestIncomingMetadataMergeMigrationRollbackAndReapply(t *testing.T) {
	testSideStoryMigrationRollbackAndReapply(t, "000058_retain_metadata_incoming_side_stories", "includes_incoming_side_story_metadata")
}

func TestBidirectionalSideStoryMigrationRollbackAndReapply(t *testing.T) {
	testSideStoryMigrationRollbackAndReapply(t, "000059_retain_bidirectional_side_stories", "includes_bidirectional_side_story_claims")
}

func testSideStoryMigrationRollbackAndReapply(t *testing.T, migration, auditColumn string) {
	t.Helper()
	_, owner, _, _ := testDB(t)
	ctx := context.Background()
	rollbackSQL, err := os.ReadFile("../../../migrations/" + migration + ".down.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, string(rollbackSQL)); err != nil {
		t.Fatalf("rollback migration: %v", err)
	}
	upSQL, err := os.ReadFile("../../../migrations/" + migration + ".up.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, string(upSQL)); err != nil {
		t.Fatalf("reapply migration: %v", err)
	}
	var present bool
	if err := owner.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM pg_attribute WHERE attrelid='public.anime_redirects'::regclass
		AND attname=$1 AND NOT attisdropped
	)`, auditColumn).Scan(&present); err != nil || !present {
		t.Fatalf("migration was not reapplied: present=%t err=%v", present, err)
	}
}

func TestClaimedSideStoryPreviewMigrationRollbackAndReapply(t *testing.T) {
	_, owner, _, _ := testDB(t)
	ctx := context.Background()
	for _, direction := range []string{"down", "up"} {
		migration, err := os.ReadFile("../../../migrations/000060_claimed_side_story_preview_dependencies." + direction + ".sql")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := owner.Exec(ctx, string(migration)); err != nil {
			t.Fatalf("migration %s: %v", direction, err)
		}
	}
	var present bool
	if err := owner.QueryRow(ctx, `SELECT to_regprocedure(
		'public.review_catalog_claimed_side_story_merge(uuid,uuid,uuid[],text,text,boolean,text)'
	) IS NOT NULL`).Scan(&present); err != nil || !present {
		t.Fatalf("preview wrapper was not restored: present=%t err=%v", present, err)
	}
}
