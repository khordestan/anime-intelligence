package postgres_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/khordestan/anime-intelligence/internal/platform/catalogsync"
)

func TestReviewedStyleCoverageWithoutRawAccess(t *testing.T) {
	db, owner, _, runtimeDSN := testDB(t)
	ctx := context.Background()
	u, err := url.Parse(runtimeDSN)
	if err != nil {
		t.Fatal(err)
	}
	roleName := u.User.Username() + "_catalog_reader"
	role := pgx.Identifier{roleName}.Sanitize()
	grants, err := os.ReadFile("../../../deployments/catalog-reader-role.sql")
	if err != nil {
		t.Fatal(err)
	}
	queueExec(t, owner, strings.ReplaceAll(string(grants), "anime_catalog_reader", role))
	t.Cleanup(func() {
		_, _ = owner.Exec(ctx, "DROP OWNED BY "+role)
		_, _ = owner.Exec(ctx, "DROP ROLE "+role)
	})
	password, _ := u.User.Password()
	queueExec(t, owner, "ALTER ROLE "+role+" PASSWORD '"+password+"'")
	u.User = url.UserPassword(roleName, password)
	reader, err := pgx.Connect(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close(ctx)

	if err := catalogsync.CheckDiagnosticsReader(ctx, reader); err != nil {
		t.Fatalf("dedicated diagnostics reader rejected: %v", err)
	}
	if err := catalogsync.CheckWriter(ctx, reader); err == nil {
		t.Fatal("writer accepted aggregate view permission")
	}
	if err := catalogsync.CheckDiagnosticsReader(ctx, owner); err == nil {
		t.Fatal("diagnostics accepted migration owner")
	}
	blank, err := catalogsync.InspectReviewedStyleCoverage(ctx, reader)
	if err != nil || blank.Titles != 8 || blank.TitlesWithoutEligibleReview != 8 || blank.TitlesWithPositive != 0 || blank.TitlesWithWithdrawalsOnly != 0 {
		t.Fatalf("starter coverage: %+v %v", blank, err)
	}

	const positives = "30000000-0000-4000-8000-000000000641"
	const withdrawn = "30000000-0000-4000-8000-000000000642"
	const ineligible = "30000000-0000-4000-8000-000000000643"
	const combined = "30000000-0000-4000-8000-000000000644"
	queueExec(t, owner, `INSERT INTO anime(id,canonical_title)
	  VALUES($1,'Synthetic visible'),($2,'Synthetic withdrawn'),($3,'Synthetic unreviewed'),($4,'Synthetic combined')`,
		positives, withdrawn, ineligible, combined)
	queueExec(t, owner, `INSERT INTO anime_features(feature_key,display_name,category,active,spoiler_sensitive)
	  VALUES ('style.synthetic_spoiler','Synthetic spoiler','POWER',true,true),
	         ('style.synthetic_inactive','Synthetic inactive','POWER',false,false)`)
	at := time.Now().UTC().Truncate(time.Microsecond).Add(-time.Hour)
	type observation struct {
		id, title, feature, kind, evidence string
		value                              int
		observed                           time.Time
	}
	const cited = `{"reference":"https://example.test/hidden-raw-citation"}`
	for _, o := range []observation{
		{"30000000-0000-4000-8000-000000000651", positives, "power.progression", "CURATED", cited, 1, at},
		{"30000000-0000-4000-8000-000000000652", positives, "power.progression", "CURATED", cited, 0, at.Add(24 * time.Hour)},
		{"30000000-0000-4000-8000-000000000653", withdrawn, "power.progression", "CURATED", cited, 1, at},
		{"30000000-0000-4000-8000-000000000654", withdrawn, "power.progression", "CURATED", cited, 0, at},
		{"30000000-0000-4000-8000-000000000655", withdrawn, "power.progression", "MODEL", cited, 1, at.Add(time.Minute)},
		{"30000000-0000-4000-8000-000000000656", ineligible, "power.progression", "CURATED", `{"note":"no citation"}`, 1, at},
		{"30000000-0000-4000-8000-000000000657", ineligible, "power.leveling_system", "MODEL", cited, 1, at},
		{"30000000-0000-4000-8000-000000000658", ineligible, "style.synthetic_spoiler", "CURATED", cited, 1, at},
		{"30000000-0000-4000-8000-000000000659", ineligible, "style.synthetic_inactive", "CURATED", cited, 1, at},
		{"30000000-0000-4000-8000-000000000660", combined, "power.progression", "CURATED", cited, 0, at},
		{"30000000-0000-4000-8000-000000000661", combined, "power.leveling_system", "CURATED", cited, 1, at},
		{"30000000-0000-4000-8000-000000000662", combined, "power.leveling_outside_game", "CURATED", cited, 1, at},
	} {
		tag, err := owner.Exec(ctx, `INSERT INTO anime_feature_observations
		  (id,anime_id,feature_id,value,confidence,source_kind,evidence,observed_at)
		  SELECT $1,$2,id,$3,1,$4,$5,$6 FROM anime_features WHERE feature_key=$7`,
			o.id, o.title, o.value, o.kind, o.evidence, o.observed, o.feature)
		if err != nil || tag.RowsAffected() != 1 {
			t.Fatalf("synthetic observation: %v %v", tag, err)
		}
	}

	status, err := catalogsync.InspectReviewedStyleCoverage(ctx, reader)
	if err != nil || status.Titles != 12 || status.TitlesWithPositive != 2 ||
		status.TitlesWithWithdrawalsOnly != 1 || status.TitlesWithoutEligibleReview != 9 {
		t.Fatalf("unexpected reviewed style counts: %+v %v", status, err)
	}
	for _, item := range []struct {
		id   string
		want int
	}{{positives, 1}, {withdrawn, 0}, {ineligible, 0}, {combined, 2}} {
		details, found, err := db.Repository("").CatalogDetails(ctx, item.id)
		if err != nil || !found || len(details.CuratedFeatures) != item.want {
			t.Fatalf("public visibility disagreed with fixture for %s: %v, %v", item.id, details.CuratedFeatures, err)
		}
	}
	body, err := json.Marshal(status)
	if err != nil || strings.Contains(string(body), "hidden-raw-citation") || strings.Contains(string(body), positives) {
		t.Fatalf("diagnostic exposed raw information: %s %v", body, err)
	}
	originalStatus, err := catalogsync.Inspect(ctx, reader, time.Now(), time.Hour)
	if err != nil || originalStatus.Titles != 12 {
		t.Fatalf("existing diagnostics broke using the updated role: %+v %v", originalStatus, err)
	}
	for _, query := range []string{
		"SELECT evidence FROM anime_feature_observations",
		"SELECT feature_key FROM anime_features",
		"SELECT * FROM user_anime",
		"DELETE FROM anime WHERE false",
	} {
		_, err := reader.Exec(ctx, query)
		var denied *pgconn.PgError
		if !errors.As(err, &denied) || denied.Code != "42501" {
			t.Fatalf("reader unexpectedly allowed %q: %v", query, err)
		}
	}
	queueExec(t, owner, "CREATE VIEW synthetic_unapproved_catalog_view AS SELECT id FROM anime; GRANT SELECT ON synthetic_unapproved_catalog_view TO "+role)
	if err := catalogsync.CheckDiagnosticsReader(ctx, reader); err == nil {
		t.Fatal("diagnostics accepted an unrelated view")
	}
}
