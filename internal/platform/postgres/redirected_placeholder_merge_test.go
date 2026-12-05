package postgres_test

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestReviewedPlaceholderMergeRetargetsExistingRedirects(t *testing.T) {
	db, owner, _, runtimeDSN := testDB(t)
	ctx := context.Background()
	reviewer := connectMergeReviewer(t, owner, runtimeDSN)
	const original = "30000000-0000-4000-8000-000000000311"
	const intermediate = "30000000-0000-4000-8000-000000000312"
	const replacement = "30000000-0000-4000-8000-000000000313"
	const final = "30000000-0000-4000-8000-000000000314"
	const mapping = "30000000-0000-4000-8000-000000000315"
	queueExec(t, owner, `INSERT INTO anime(id,canonical_title)
		VALUES($1,'Synthetic duplicate'),($2,'Synthetic duplicate'),($3,'Synthetic duplicate'),($4,'Synthetic duplicate')`,
		original, intermediate, replacement, final)
	queueExec(t, owner, `INSERT INTO anime_external_ids(id,anime_id,provider,external_id)
		VALUES($1,$2,'synthetic-redirect-provider','synthetic-original')`, mapping, original)
	queueExec(t, reviewer, `SELECT public.review_catalog_placeholder_merge(
		$1,$2,ARRAY[$3::text::uuid],'https://example.test/first-review',true)`, original, intermediate, mapping)

	review := func(retired, survivor, expected string, apply bool) (string, []string, error) {
		t.Helper()
		var digest string
		var ids, maps []string
		err := reviewer.QueryRow(ctx, `SELECT redirect_digest,ARRAY(SELECT unnest(redirect_ids)::text),
			ARRAY(SELECT unnest(mapping_ids)::text)
			FROM public.review_catalog_redirected_placeholder_merge(
				$1,$2,ARRAY[$3::text::uuid],$4,'https://example.test/redirect-review',$5)`,
			retired, survivor, mapping, expected, apply).Scan(&digest, &ids, &maps)
		if err == nil && !slices.Equal(maps, []string{mapping}) {
			t.Fatalf("unexpected mappings: %v", maps)
		}
		return digest, ids, err
	}

	digest, ids, err := review(intermediate, replacement, "", false)
	if err != nil || !slices.Equal(ids, []string{original}) {
		t.Fatalf("preview: digest=%q IDs=%v err=%v", digest, ids, err)
	}
	session, err := db.Register(ctx, "redirected-merge@example.test", "synthetic-redirected-merge-password")
	if err != nil {
		t.Fatal(err)
	}
	verifyAccount(t, db, session.Token)
	repo := db.Repository(session.Token)
	entry, err := repo.Add(ctx, intermediate, "PLANNING", 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := review(intermediate, replacement, digest, true); err == nil || !strings.Contains(err.Error(), "dependent records") {
		t.Fatalf("merge with private dependency: %v", err)
	}
	if anime, found, err := db.Repository("").GetAnime(ctx, original); err != nil || !found || anime.ID != intermediate {
		t.Fatalf("failed merge moved the prior redirect: %+v %t %v", anime, found, err)
	}
	if removed, err := repo.Remove(ctx, entry.ID); err != nil || !removed {
		t.Fatalf("remove fixture tracker: %t %v", removed, err)
	}
	queueExec(t, owner, "UPDATE anime_redirects SET reviewed_at=reviewed_at+interval '1 second' WHERE retired_id=$1", original)
	if _, _, err := review(intermediate, replacement, digest, true); err == nil || !strings.Contains(err.Error(), "changed since review") {
		t.Fatalf("stale redirect review accepted: %v", err)
	}
	digest, _, err = review(intermediate, replacement, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if applied, _, err := review(intermediate, replacement, digest, true); err != nil || applied != digest {
		t.Fatalf("first retarget: %q %v", applied, err)
	}
	nextDigest, ids, err := review(replacement, final, "", false)
	if err != nil || !slices.Equal(ids, []string{original, intermediate}) {
		t.Fatalf("second retarget preview: %q %v %v", nextDigest, ids, err)
	}
	if _, _, err := review(replacement, final, nextDigest, true); err != nil {
		t.Fatal(err)
	}
	if replayed, _, err := review(intermediate, replacement, digest, true); err != nil || replayed != digest {
		t.Fatalf("prior retarget replay: %q %v", replayed, err)
	}
	var originalReplay []string
	if err := reviewer.QueryRow(ctx, `SELECT ARRAY(SELECT unnest(public.review_catalog_placeholder_merge(
		$1,$2,ARRAY[$3::text::uuid],'https://example.test/first-review',true))::text)`,
		original, intermediate, mapping).Scan(&originalReplay); err != nil || !slices.Equal(originalReplay, []string{mapping}) {
		t.Fatalf("original placeholder review replay: %v %v", originalReplay, err)
	}
	for _, old := range []string{original, intermediate, replacement} {
		anime, found, err := db.Repository("").GetAnime(ctx, old)
		if err != nil || !found || anime.ID != final {
			t.Fatalf("redirect %s: %+v %t %v", old, anime, found, err)
		}
	}
	var recorded bool
	if err := owner.QueryRow(ctx, `SELECT first_survivor_id=$2 AND anime_id=$3
		AND review_reference='https://example.test/first-review' FROM anime_redirects WHERE retired_id=$1`,
		original, intermediate, final).Scan(&recorded); err != nil || !recorded {
		t.Fatalf("original review not preserved: %t %v", recorded, err)
	}
	details, found, err := db.Repository("").CatalogDetails(ctx, original)
	if err != nil || !found || len(details.ExternalIDs) != 1 {
		t.Fatalf("catalog details lost original mapping: %+v %t %v", details, found, err)
	}
	rollback, err := os.ReadFile("../../../migrations/000061_merge_redirected_placeholders.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, string(rollback)); err == nil || !strings.Contains(err.Error(), "refusing to drop") {
		t.Fatalf("rollback could discard review audit: %v", err)
	}
}

func TestRedirectedPlaceholderMigrationRollbackAndReapply(t *testing.T) {
	testSideStoryMigrationRollbackAndReapply(t, "000061_merge_redirected_placeholders", "redirect_digest")
}

func TestReviewedRedirectedMetadataMovesObservationAndLinks(t *testing.T) {
	db, owner, _, runtimeDSN := testDB(t)
	ctx := context.Background()
	reviewer := connectMergeReviewer(t, owner, runtimeDSN)
	const original = "30000000-0000-4000-8000-000000000321"
	const intermediate = "30000000-0000-4000-8000-000000000322"
	const survivor = "30000000-0000-4000-8000-000000000323"
	const mapping = "30000000-0000-4000-8000-000000000324"
	const originalReview = "https://example.test/first-metadata-review"

	queueExec(t, owner, `INSERT INTO anime(id,canonical_title)
		VALUES($1,'Synthetic duplicate'),($2,'Synthetic duplicate'),($3,'Synthetic duplicate')`, original, intermediate, survivor)
	queueExec(t, owner, `INSERT INTO data_sources(provider_key,display_name,enabled,policy_url)
		VALUES('synthetic-redirect-metadata','Synthetic source',true,'https://example.test/policy')`)
	queueExec(t, owner, `INSERT INTO anime_external_ids(id,anime_id,provider,external_id)
		VALUES($1,$2,'synthetic-redirect-metadata','synthetic-original')`, mapping, original)
	queueExec(t, owner, `INSERT INTO catalog_base_metadata(anime_id,source_id,observed_at,payload)
		SELECT $1,id,'2026-01-02T00:00:00Z','{"externalId":"synthetic-original","genres":["Synthetic"]}'
		FROM data_sources WHERE provider_key='synthetic-redirect-metadata'`, original)
	queueExec(t, owner, `INSERT INTO catalog_metadata(anime_id,source_id,observed_at,payload)
		SELECT anime_id,source_id,observed_at,payload FROM catalog_base_metadata WHERE anime_id=$1`, original)

	firstReview := func(expected string, apply bool) (string, error) {
		t.Helper()
		var digest string
		err := reviewer.QueryRow(ctx, `SELECT observation_digest FROM public.review_catalog_metadata_merge(
			$1,$2,ARRAY[$3::text::uuid],$4,$5,$6)`, original, intermediate, mapping, expected, originalReview, apply).Scan(&digest)
		return digest, err
	}
	originalDigest, err := firstReview("", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := firstReview(originalDigest, true); err != nil {
		t.Fatal(err)
	}

	review := func(expected string, apply bool) (string, error) {
		t.Helper()
		var digest string
		var ids, maps []string
		err := reviewer.QueryRow(ctx, `SELECT redirect_digest,ARRAY(SELECT unnest(redirect_ids)::text),
			ARRAY(SELECT unnest(mapping_ids)::text)
			FROM public.review_catalog_redirected_metadata_merge(
				$1,$2,ARRAY[$3::text::uuid],$4,'https://example.test/redirect-metadata-review',$5)`,
			intermediate, survivor, mapping, expected, apply).Scan(&digest, &ids, &maps)
		if err == nil && (!slices.Equal(ids, []string{original}) || !slices.Equal(maps, []string{mapping})) {
			t.Fatalf("unexpected preview: IDs=%v mappings=%v", ids, maps)
		}
		return digest, err
	}
	digest, err := review("", false)
	if err != nil {
		t.Fatal(err)
	}
	queueExec(t, owner, `UPDATE catalog_base_metadata SET observed_at=observed_at+interval '1 second' WHERE anime_id=$1`, intermediate)
	queueExec(t, owner, `UPDATE catalog_metadata SET observed_at=observed_at+interval '1 second' WHERE anime_id=$1`, intermediate)
	if _, err := review(digest, true); err == nil || !strings.Contains(err.Error(), "changed since review") {
		t.Fatalf("stale observation accepted: %v", err)
	}
	digest, err = review("", false)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if got, err := review(digest, true); err != nil || got != digest {
			t.Fatalf("apply or replay: %q %v", got, err)
		}
	}
	if got, err := firstReview(originalDigest, true); err != nil || got != originalDigest {
		t.Fatalf("earlier metadata review replay: %q %v", got, err)
	}

	for _, old := range []string{original, intermediate} {
		details, found, err := db.Repository("").CatalogDetails(ctx, old)
		if err != nil || !found || details.Anime.ID != survivor || len(details.ExternalIDs) != 1 {
			t.Fatalf("catalog details for %s: %+v %t %v", old, details, found, err)
		}
	}
	var retained bool
	if err := owner.QueryRow(ctx, `SELECT (m.source_id,m.observed_at,m.payload)=(b.source_id,b.observed_at,b.payload)
		AND m.payload->>'externalId'='synthetic-original' AND m.observed_at='2026-01-02T00:00:01Z'::timestamptz
		FROM catalog_metadata m JOIN catalog_base_metadata b USING(anime_id) WHERE m.anime_id=$1`, survivor).
		Scan(&retained); err != nil || !retained {
		t.Fatalf("metadata no longer matches the original authority: %t %v", retained, err)
	}
	rollback, err := os.ReadFile("../../../migrations/000062_merge_redirected_metadata.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, string(rollback)); err == nil || !strings.Contains(err.Error(), "refusing to drop") {
		t.Fatalf("rollback could discard metadata redirect audit: %v", err)
	}
}

func TestRedirectedMetadataMigrationRollbackAndReapply(t *testing.T) {
	testSideStoryMigrationRollbackAndReapply(t, "000062_merge_redirected_metadata", "redirect_metadata_included")
}
