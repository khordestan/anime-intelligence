package postgres_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/khordestan/anime-intelligence/internal/platform/catalogidentity"
	"github.com/khordestan/anime-intelligence/internal/platform/curation"
)

func TestPlaceholderMergePreservesWithdrawnStyleHistory(t *testing.T) {
	db, owner, _, runtimeDSN := testDB(t)
	reviewer := connectMergeReviewer(t, owner, runtimeDSN)
	ctx := context.Background()
	const source = "30000000-0000-4000-8000-000000000601"
	const target = "30000000-0000-4000-8000-000000000602"
	const mapping = "30000000-0000-4000-8000-000000000603"
	queueExec(t, owner, `INSERT INTO anime(id,canonical_title) VALUES($1,'Synthetic exact title'),($2,'Synthetic exact title')`, source, target)
	queueExec(t, owner, `INSERT INTO anime_external_ids(id,anime_id,provider,external_id) VALUES($1,$2,'synthetic-style','exact-season')`, mapping, source)
	review := func(conn *pgx.Conn, apply bool) error {
		t.Helper()
		var ids []string
		err := conn.QueryRow(ctx, `SELECT ARRAY(SELECT id::text FROM unnest(review_catalog_placeholder_merge($1,$2,$3::text[]::uuid[],'https://example.test/identity',$4)) id)`, source, target, []string{mapping}, apply).Scan(&ids)
		if err == nil && (len(ids) != 1 || ids[0] != mapping) {
			t.Fatalf("unexpected mappings: %v", ids)
		}
		return err
	}
	if err := review(reviewer, false); err != nil {
		t.Fatal(err)
	}
	at := time.Now().UTC().Truncate(time.Microsecond).Add(-time.Hour)
	add := func(id string, value float64, observed time.Time) {
		t.Helper()
		confidence := 1.0
		s := curation.Snapshot{Version: 1, ObservedAt: observed, Records: []curation.Record{{AnimeID: id, FeatureKey: "power.progression", Value: &value, Confidence: &confidence, Reference: "https://example.test/style"}}}
		if result, err := curation.Apply(ctx, owner, s, time.Now()); err != nil || result.Inserted != 1 {
			t.Fatalf("curation: %+v %v", result, err)
		}
	}
	add(source, 1, at)
	add(source, 0, at.Add(time.Minute))
	snapshot := func() string {
		t.Helper()
		var rows string
		if err := owner.QueryRow(ctx, `SELECT jsonb_agg(to_jsonb(o) ORDER BY observed_at,id)::text FROM anime_feature_observations o WHERE anime_id IN ($1,$2)`, source, target).Scan(&rows); err != nil {
			t.Fatal(err)
		}
		return rows
	}
	before := snapshot()
	// Use the same catalog lock as feature-import. A concurrent apply must not
	// proceed based on its earlier bare preview while another writer holds it.
	writer, err := owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Rollback(ctx)
	if _, err = writer.Exec(ctx, "SELECT pg_advisory_xact_lock(742019684)"); err != nil {
		t.Fatal(err)
	}
	if _, err = reviewer.Exec(ctx, "SET lock_timeout='150ms'"); err != nil {
		t.Fatal(err)
	}
	var lockErr *pgconn.PgError
	if err := review(reviewer, true); !errors.As(err, &lockErr) || lockErr.Code != "55P03" {
		t.Fatalf("concurrent merge escaped lock: %v", err)
	}
	if err = writer.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err = reviewer.Exec(ctx, "RESET lock_timeout"); err != nil {
		t.Fatal(err)
	}

	for _, apply := range []bool{false, true, true} {
		if err := review(reviewer, apply); err == nil || !strings.Contains(err.Error(), "retired title has dependent records") {
			t.Fatalf("apply=%t: %v", apply, err)
		}
	}
	if snapshot() != before {
		t.Fatal("rejected merge changed style history")
	}
	for _, id := range []string{source, target} {
		details, found, err := db.Repository("").CatalogDetails(ctx, id)
		styles := details.CuratedFeatures
		if err != nil || !found || len(styles) != 0 {
			t.Fatalf("style resurrected on %s: %+v %v", id, styles, err)
		}
	}
	var from, to pgtype.UUID
	if from.Scan(source) != nil || to.Scan(target) != nil {
		t.Fatal("invalid fixture IDs")
	}
	checkImpact := func(want catalogidentity.MergeStyleImpact) {
		t.Helper()
		impact, err := catalogidentity.InspectMergeImpact(ctx, owner, from, to)
		if err != nil || impact.StyleEvidence != want {
			t.Fatalf("style impact: got %+v want %+v err=%v", impact.StyleEvidence, want, err)
		}
	}
	want := catalogidentity.MergeStyleImpact{EligibleSourceRows: 2, LatestSourceWithdrawals: 1}
	checkImpact(want)
	// A newer model observation is excluded before selecting the latest curated value.
	queueExec(t, owner, `INSERT INTO anime_feature_observations(anime_id,feature_id,value,confidence,source_kind,evidence,observed_at)
 SELECT $1,id,1,1,'MODEL','{"reference":"https://example.test/model"}',$2 FROM anime_features WHERE feature_key='power.progression'`, source, at.Add(2*time.Minute))
	want.OtherSourceRows = 1
	checkImpact(want)
	add(target, 1, at)
	want.SourceFeaturesWithTargetHistory = 1
	want.OpposingCurrentStyles = 1
	checkImpact(want)
	add(target, 0, at.Add(time.Minute))
	want.OpposingCurrentStyles = 0
	checkImpact(want)

}
