package postgres_test

import (
	"context"
	"errors"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/khordestan/anime-intelligence/internal/platform/catalogidentity"
)

func TestReviewedStyleRetirementPreservesWithdrawalAndFailsClosed(t *testing.T) {
	db, owner, _, runtimeDSN := testDB(t)
	ctx := context.Background()
	reviewer := connectMergeReviewer(t, owner, runtimeDSN)
	runtime, err := pgx.Connect(ctx, runtimeDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer runtime.Close(ctx)
	const from = "30000000-0000-4000-8000-000000000631"
	const to = "30000000-0000-4000-8000-000000000632"
	const mapID = "30000000-0000-4000-8000-000000000633"
	const reference = "https://example.test/identity"
	queueExec(t, owner, `INSERT INTO anime(id,canonical_title) VALUES($1,'Synthetic duplicate'),($2,'Synthetic duplicate')`, from, to)
	queueExec(t, owner, `INSERT INTO anime_external_ids(id,anime_id,provider,external_id) VALUES($1,$2,'synthetic-style','id')`, mapID, from)
	at := time.Now().UTC().Truncate(time.Microsecond).Add(-time.Hour)
	add := func(title, kind, key string, value int, date time.Time) string {
		t.Helper()
		var id string
		err := owner.QueryRow(ctx, `INSERT INTO anime_feature_observations(anime_id,feature_id,value,confidence,source_kind,evidence,observed_at)
		  SELECT $1,id,$2,1,$3,'{"reference":"https://example.test/style"}',$4 FROM anime_features WHERE feature_key=$5 RETURNING id::text`,
			title, value, kind, date, key).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	older := add(from, "CURATED", "power.progression", 1, at)
	withdrawal := add(from, "CURATED", "power.progression", 0, at.Add(time.Minute))
	retainedPositive := add(from, "CURATED", "power.leveling_system", 1, at)
	wantIDs := []string{older, withdrawal, retainedPositive}
	slices.Sort(wantIDs)
	var a, b pgtype.UUID
	if a.Scan(from) != nil || b.Scan(to) != nil {
		t.Fatal("invalid title IDs")
	}
	digest := func() string {
		t.Helper()
		out, err := catalogidentity.InspectMergeImpact(ctx, owner, a, b)
		if err != nil {
			t.Fatal(err)
		}
		return out.StyleHistoryFingerprint
	}
	snapshot := func(title string) string {
		t.Helper()
		var out string
		err := owner.QueryRow(ctx, `SELECT COALESCE(jsonb_agg(to_jsonb(o)-'anime_id' ORDER BY id)::text,'[]')
		  FROM anime_feature_observations o WHERE anime_id=$1`, title).Scan(&out)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	original := snapshot(from)
	args := []string{mapID}
	apply := func(conn *pgx.Conn, expected, ref string, maps []string) ([]string, error) {
		t.Helper()
		var ids []string
		err := conn.QueryRow(ctx, `SELECT ARRAY(SELECT id::text FROM unnest(public.apply_catalog_curated_style_merge(
		  $1::text::uuid,$2::text::uuid,$3::text[]::uuid[],$4,$5)) id)`, from, to, maps, expected, ref).Scan(&ids)
		return ids, err
	}
	reject := func(expected, part string, refs []string) {
		t.Helper()
		beforeA, beforeB := snapshot(from), snapshot(to)
		if _, err := apply(reviewer, expected, reference, refs); err == nil || !strings.Contains(err.Error(), part) {
			t.Fatalf("expected rejection containing %q, got %v", part, err)
		}
		if snapshot(from) != beforeA || snapshot(to) != beforeB {
			t.Fatal("rejected merge changed observations")
		}
		var redirects, receipts int
		if err := owner.QueryRow(ctx, `SELECT (SELECT COUNT(*) FROM anime_redirects WHERE retired_id=$1),
		  (SELECT COUNT(*) FROM catalog_style_merge_receipts WHERE retired_id=$1)`, from).Scan(&redirects, &receipts); err != nil || redirects != 0 || receipts != 0 {
			t.Fatalf("rejected merge left receipt or redirect: %d %d %v", redirects, receipts, err)
		}
	}

	baseline := digest()
	var pgErr *pgconn.PgError
	if _, err := apply(runtime, baseline, reference, args); !errors.As(err, &pgErr) || pgErr.Code != "42501" {
		t.Fatalf("runtime role gained write permission: %v", err)
	}
	u, err := url.Parse(runtimeDSN)
	if err != nil {
		t.Fatal(err)
	}
	role := pgx.Identifier{u.User.Username() + "_transfer_curator"}.Sanitize()
	grants, err := os.ReadFile("../../../deployments/curator-role.sql")
	if err != nil {
		t.Fatal(err)
	}
	queueExec(t, owner, strings.ReplaceAll(string(grants), "anime_curator", role))
	t.Cleanup(func() {
		_, _ = owner.Exec(ctx, "DROP OWNED BY "+role)
		_, _ = owner.Exec(ctx, "DROP ROLE "+role)
	})
	func() {
		queueExec(t, owner, "SET ROLE "+role)
		defer func() { _, _ = owner.Exec(ctx, "RESET ROLE") }()
		if _, err := apply(owner, baseline, reference, args); !errors.As(err, &pgErr) || pgErr.Code != "42501" {
			t.Fatalf("curator role gained write permission: %v", err)
		}
	}()
	var out []string
	if err := reviewer.QueryRow(ctx, `SELECT ARRAY(SELECT id::text FROM unnest(public.review_catalog_placeholder_merge(
	  $1::text::uuid,$2::text::uuid,$3::text[]::uuid[],$4,true)) id)`, from, to, args, reference).Scan(&out); err == nil ||
		!strings.Contains(err.Error(), "dependent records") {
		t.Fatalf("default merge no longer rejects the observations: %v", err)
	}
	queueExec(t, reviewer, "BEGIN ISOLATION LEVEL REPEATABLE READ")
	if _, err := apply(reviewer, baseline, reference, args); err == nil || !strings.Contains(err.Error(), "invalid curated style merge review") {
		t.Fatalf("stale transaction snapshot accepted: %v", err)
	}
	queueExec(t, reviewer, "ROLLBACK")

	// Check the digest after waiting, not in the original statement snapshot.
	writer, err := owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Rollback(ctx)
	if _, err := writer.Exec(ctx, "SELECT pg_advisory_xact_lock(742019684)"); err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Exec(ctx, `UPDATE anime_feature_observations SET confidence=.7500 WHERE id=$1`, withdrawal); err != nil {
		t.Fatal(err)
	}
	attempt := make(chan error, 1)
	pid := reviewer.PgConn().PID()
	go func() {
		_, err := apply(reviewer, baseline, reference, args)
		attempt <- err
	}()
	deadline := time.Now().Add(2 * time.Second)
	for {
		if _, err := writer.Exec(ctx, "SELECT pg_stat_clear_snapshot()"); err != nil {
			t.Fatal(err)
		}
		var waiting bool
		if err := writer.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity
		  WHERE pid=$1 AND wait_event_type='Lock' AND wait_event='advisory')`, int32(pid)).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			break
		}
		select {
		case err := <-attempt:
			t.Fatalf("merge did not wait for writer: %v", err)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("merge did not reach the catalog advisory lock")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := writer.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-attempt; err == nil || !strings.Contains(err.Error(), "style histories changed") {
		t.Fatalf("stale digest accepted after writer committed: %v", err)
	}
	queueExec(t, owner, `UPDATE anime_feature_observations SET confidence=1 WHERE id=$1`, withdrawal)
	target := add(to, "CURATED", "power.progression", 1, at)
	reject(baseline, "style histories changed", args)
	reject(digest(), "overlapping target history", args)
	queueExec(t, owner, `DELETE FROM anime_feature_observations WHERE id=$1`, target)
	unreviewed := add(from, "MODEL", "power.progression", 1, at.Add(2*time.Minute))
	reject(digest(), "compatible manual public evidence", args)
	queueExec(t, owner, `DELETE FROM anime_feature_observations WHERE id=$1`, unreviewed)
	queueExec(t, owner, `UPDATE anime_features SET spoiler_sensitive=true WHERE feature_key='power.progression'`)
	reject(baseline, "style histories changed", args)
	reject(digest(), "compatible manual public evidence", args)
	queueExec(t, owner, `UPDATE anime_features SET spoiler_sensitive=false WHERE feature_key='power.progression'`)
	reject(digest(), "mappings changed", []string{})

	queueExec(t, owner, `CREATE TABLE unanticipated_style_dependency (anime_id uuid REFERENCES anime(id) ON DELETE CASCADE);
	  INSERT INTO unanticipated_style_dependency VALUES ('30000000-0000-4000-8000-000000000631')`)
	reject(digest(), "dependent records", args)
	queueExec(t, owner, "DROP TABLE unanticipated_style_dependency")
	queueExec(t, owner, "CREATE TABLE unanticipated_observation_dependency (observation_id uuid REFERENCES anime_feature_observations(id))")
	reject(digest(), "supported dependencies", args)
	queueExec(t, owner, "DROP TABLE unanticipated_observation_dependency")
	account, err := db.Register(ctx, "synthetic-style-merge@example.test", "synthetic-style-merge-password")
	if err != nil {
		t.Fatal(err)
	}
	verifyAccount(t, db, account.Token)
	repo := db.Repository(account.Token)
	entry, err := repo.Add(ctx, from, "PLANNING", 0)
	if err != nil {
		t.Fatal(err)
	}
	reject(digest(), "dependent records", args)
	if removed, err := repo.Remove(ctx, entry.ID); err != nil || !removed {
		t.Fatalf("remove fixture tracker entry: %v %v", removed, err)
	}
	approved := digest()
	ids, err := apply(reviewer, approved, reference, args)
	if err != nil || !slices.Equal(ids, wantIDs) || snapshot(to) != original || snapshot(from) != "[]" {
		t.Fatalf("merge did not preserve style rows: %v %v", ids, err)
	}
	for _, title := range []string{from, to} {
		details, found, err := db.Repository("").CatalogDetails(ctx, title)
		if err != nil || !found || len(details.CuratedFeatures) != 1 || details.CuratedFeatures[0].Key != "power.leveling_system" {
			t.Fatalf("visible retained styles differed for %s: %v %+v", title, err, details.CuratedFeatures)
		}
	}
	ids, err = apply(reviewer, approved, reference, args)
	if err != nil || !slices.Equal(ids, wantIDs) {
		t.Fatalf("receipt replay: %v %v", ids, err)
	}
	if _, err := reviewer.Exec(ctx, "SELECT review_reference FROM catalog_style_merge_receipts"); !errors.As(err, &pgErr) || pgErr.Code != "42501" {
		t.Fatalf("reviewer can read receipt table directly: %v", err)
	}
	down, err := os.ReadFile("../../../migrations/000074_retain_curated_style_history.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, string(down)); err == nil || !strings.Contains(err.Error(), "cannot remove recorded curated style merge receipts") {
		t.Fatalf("rollback allowed discarding a durable receipt: %v", err)
	}
	if _, err := apply(reviewer, approved, "https://example.test/different", args); err == nil ||
		!strings.Contains(err.Error(), "differs from recorded style review") {
		t.Fatalf("changed replay accepted: %v", err)
	}
}
