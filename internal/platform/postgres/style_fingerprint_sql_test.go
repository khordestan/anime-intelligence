package postgres_test

import (
	"context"
	"errors"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/khordestan/anime-intelligence/internal/platform/catalogidentity"
)

func TestDatabaseStyleHistoryFingerprintParityAndScope(t *testing.T) {
	_, owner, _, runtimeDSN := testDB(t)
	ctx := context.Background()
	reviewer := connectMergeReviewer(t, owner, runtimeDSN)
	runtime, err := pgx.Connect(ctx, runtimeDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer runtime.Close(ctx)

	var from, to pgtype.UUID
	if from.Scan("30000000-0000-4000-8000-000000000621") != nil ||
		to.Scan("30000000-0000-4000-8000-000000000622") != nil {
		t.Fatal("invalid fixture UUID")
	}
	queueExec(t, owner, `INSERT INTO anime(id,canonical_title,native_title) VALUES($1,'Duplicate anime','آزمایشی'),($2,'Duplicate anime','آزمایشی')`, from, to)
	const call = `SELECT public.catalog_style_history_fingerprint($1,$2,$3)`
	fingerprint := func(a, b pgtype.UUID, at time.Time) string {
		t.Helper()
		var result string
		if err := owner.QueryRow(ctx, call, a, b, at).Scan(&result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	checkParity := func(a, b pgtype.UUID, at time.Time) string {
		t.Helper()
		report, err := catalogidentity.InspectMergeImpact(ctx, owner, a, b)
		got := fingerprint(a, b, at)
		if err != nil || got != report.StyleHistoryFingerprint {
			t.Fatalf("SQL: %s report: %s err: %v", got, report.StyleHistoryFingerprint, err)
		}
		return got
	}
	at := time.Now().UTC().Truncate(time.Microsecond)
	base := checkParity(from, to, at)
	if checkParity(to, from, at) == base {
		t.Fatal("reversing the direction did not change the digest")
	}
	queueExec(t, owner, `INSERT INTO anime_external_ids(anime_id,provider,external_id,external_url)
	  VALUES($1,'synthetic-style','season','https://example.test/season')`, from)
	queueExec(t, owner, `INSERT INTO anime_feature_observations(anime_id,feature_id,value,confidence,source_kind,evidence,observed_at)
	  SELECT $1::uuid,id,1,.75,'CURATED','{"reference":"https://example.test/a","note":"synthetic"}'::jsonb,$3::timestamptz FROM anime_features WHERE feature_key='power.progression'
	  UNION ALL SELECT $1::uuid,id,0,1,'CURATED','{"reference":"https://example.test/b"}'::jsonb,$3::timestamptz FROM anime_features WHERE feature_key='power.progression'
	  UNION ALL SELECT $2::uuid,id,1,1,'MODEL','{"reference":"https://example.test/c"}'::jsonb,$3::timestamptz FROM anime_features WHERE feature_key='power.progression'
	  UNION ALL SELECT $2::uuid,id,1,1,'CURATED','{"reference":"https://example.test/d"}'::jsonb,$3::timestamptz + interval '1 day' FROM anime_features WHERE feature_key='power.progression'`,
		from, to, at.Add(-time.Hour))
	withEvidence := checkParity(from, to, at)
	if withEvidence == base || fingerprint(from, to, at.Add(48*time.Hour)) == withEvidence {
		t.Fatal("history or later eligibility did not change the fingerprint")
	}
	queueExec(t, owner, "SET TIME ZONE 'Asia/Tokyo'")
	if checkParity(from, to, at) != withEvidence {
		t.Fatal("fingerprint changed across session time zone")
	}

	u, err := url.Parse(runtimeDSN)
	if err != nil {
		t.Fatal(err)
	}
	curatorName := u.User.Username() + "_style_curator"
	curatorRole := pgx.Identifier{curatorName}.Sanitize()
	raw, err := os.ReadFile("../../../deployments/curator-role.sql")
	if err != nil {
		t.Fatal(err)
	}
	queueExec(t, owner, strings.ReplaceAll(string(raw), "anime_curator", curatorRole))
	t.Cleanup(func() {
		_, _ = owner.Exec(ctx, "DROP OWNED BY "+curatorRole)
		_, _ = owner.Exec(ctx, "DROP ROLE "+curatorRole)
	})
	assertDenied := func(conn *pgx.Conn) {
		t.Helper()
		var result string
		var pgErr *pgconn.PgError
		err := conn.QueryRow(ctx, call, from, to, at).Scan(&result)
		if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
			t.Fatalf("expected permission denied, got %v", err)
		}
	}
	assertDenied(reviewer)
	assertDenied(runtime)
	func() {
		queueExec(t, owner, "SET ROLE "+curatorRole)
		defer func() { _, _ = owner.Exec(ctx, "RESET ROLE") }()
		assertDenied(owner)
	}()

	queueExec(t, owner, `DELETE FROM anime_feature_observations WHERE anime_id IN ($1,$2)`, from, to)
	queueExec(t, owner, `DELETE FROM anime_external_ids WHERE anime_id=$1`, from)
	queueExec(t, owner, `INSERT INTO anime_feature_observations(anime_id,feature_id,value,confidence,source_kind,observed_at)
	  SELECT $1,id,0,0,'MODEL',$2::timestamptz - i*interval '1 second'
	  FROM anime_features CROSS JOIN generate_series(1,509) i WHERE feature_key='power.progression'`, from, at)
	checkParity(from, to, at) // two titles, one taxonomy row, and 509 observations.
	queueExec(t, owner, `INSERT INTO anime_feature_observations(anime_id,feature_id,value,confidence,source_kind,observed_at)
	  SELECT $1,id,0,0,'MODEL',$2 FROM anime_features WHERE feature_key='power.progression'`, to, at)
	var result string
	if err := owner.QueryRow(ctx, call, from, to, at).Scan(&result); err == nil ||
		!strings.Contains(err.Error(), "unsupported style history review scope") {
		t.Fatalf("expected oversize rejection, got %v", err)
	}
}
