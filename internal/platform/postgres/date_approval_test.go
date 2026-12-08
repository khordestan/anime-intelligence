package postgres_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
	"github.com/khordestan/anime-intelligence/internal/platform/catalogidentity"
	"github.com/khordestan/anime-intelligence/internal/platform/catalogsync"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

func TestApprovedDateLifecycle(t *testing.T) {
	db, owner, ownerDSN, runtimeDSN := testDB(t)
	ctx := context.Background()
	u, err := url.Parse(runtimeDSN)
	if err != nil {
		t.Fatal(err)
	}
	role := pgx.Identifier{u.User.Username() + "_dates"}.Sanitize()
	script, err := os.ReadFile("../../../deployments/date-reviewer-role.sql")
	if err != nil {
		t.Fatal(err)
	}
	queueExec(t, owner, strings.ReplaceAll(string(script), "anime_date_reviewer", role))
	t.Cleanup(func() { _, _ = owner.Exec(ctx, "DROP OWNED BY "+role); _, _ = owner.Exec(ctx, "DROP ROLE "+role) })
	reviewer, err := pgx.Connect(ctx, ownerDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer reviewer.Close(ctx)
	if _, err = reviewer.Exec(ctx, "SET ROLE "+role); err != nil {
		t.Fatal(err)
	}
	if err = catalogsync.CheckDateReviewer(ctx, reviewer); err != nil {
		t.Fatal(err)
	}
	queueExec(t, owner, `INSERT INTO data_sources(provider_key,display_name,enabled,policy_url) SELECT p,p,true,'https://example.test/policy' FROM unnest(ARRAY['primary-proof','secondary-a','secondary-b']) p`)
	now := time.Now().UTC().Add(-time.Minute).Truncate(time.Microsecond)
	total := 10
	primary := feed.Snapshot{Version: 1, ObservedAt: now, Provider: "primary-proof", Titles: []feed.Title{{ExternalID: "season", Title: "Synthetic season", SeasonNumber: 3, PartNumber: 1, MediaType: "ONA", Status: "FINISHED", EpisodeCount: &total}}}
	if _, err = catalogsync.Import(ctx, owner, primary, now); err != nil {
		t.Fatal(err)
	}
	var id string
	if err = owner.QueryRow(ctx, "SELECT anime_id::text FROM anime_external_ids WHERE provider='primary-proof'").Scan(&id); err != nil {
		t.Fatal(err)
	}
	queueExec(t, owner, `INSERT INTO anime_external_ids(anime_id,provider,external_id) VALUES($1,'secondary-a','season'),($1,'secondary-b','season')`, id)
	router := httpapi.NewPostgresRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db)
	check := func(date, provider, ref string) {
		t.Helper()
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/anime/"+id+"/details", nil))
		var detail store.CatalogDetails
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &detail) != nil || detail.Provider != "primary-proof" || len(detail.Episodes) != 0 {
			t.Fatal(w.Code, w.Body)
		}
		var want []store.CatalogConfirmedEpisodeDate
		if date != "" {
			want = []store.CatalogConfirmedEpisodeDate{{Number: 3, Date: date, Reference: ref, Provider: provider}}
		}
		if len(detail.ConfirmedEpisodeDates) != len(want) || (len(want) > 0 && !reflect.DeepEqual(detail.ConfirmedEpisodeDates, want)) {
			t.Fatalf("details got %+v want %+v", detail.ConfirmedEpisodeDates, want)
		}
		w = httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("POST", "/api/v1/analysis/catalog", strings.NewReader(`{"animeIds":["`+id+`"],"topics":["confirmedReleases"]}`)))
		var analysis struct {
			Items []struct {
				Evidence []struct {
					ConfirmedEpisodeDates []store.CatalogConfirmedEpisodeDate
				}
			}
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &analysis) != nil || len(analysis.Items) != 1 {
			t.Fatal(w.Code, w.Body)
		}
		var dates []store.CatalogConfirmedEpisodeDate
		for _, fact := range analysis.Items[0].Evidence {
			dates = append(dates, fact.ConfirmedEpisodeDates...)
		}
		if !reflect.DeepEqual(dates, want) {
			t.Fatalf("analyst got %+v want %+v", dates, want)
		}
	}
	var from, to pgtype.UUID
	if err := from.Scan(id); err != nil {
		t.Fatal(err)
	}
	if err := to.Scan("10000000-0000-4000-8000-000000000001"); err != nil {
		t.Fatal(err)
	}
	checkImpact := func(eligible, served int64) {
		t.Helper()
		report, err := catalogidentity.InspectMergeImpact(ctx, owner, from, to)
		if err != nil {
			t.Fatal(err)
		}
		want := map[string]int64{
			"public.eligible_secondary_episode_dates (accepted)": eligible,
			"public.served_secondary_episode_dates":              served,
		}
		for _, row := range report.References {
			n, ok := want[row.Dependency]
			if !ok {
				continue
			}
			if row.Source != n || row.Target != 0 {
				t.Fatalf("unexpected secondary date merge counts: %+v", row)
			}
			delete(want, row.Dependency)
		}
		if len(want) != 0 {
			t.Fatalf("missing secondary date merge counts: %+v", want)
		}
	}
	const day = "2022-09-13"
	t.Run("contradictory installment", func(t *testing.T) {
		const ref = "https://example.test/split-proof"
		for _, scope := range []struct{ season, part int32 }{{3, 2}, {4, 1}} {
			proposal := feed.Snapshot{Version: 1, ObservedAt: now, Provider: "secondary-a", Titles: []feed.Title{{ExternalID: "season", Title: "Ignored", SeasonNumber: scope.season, PartNumber: scope.part, Status: "UNKNOWN", MediaType: "UNKNOWN", ConfirmedEpisodeDates: []feed.ConfirmedEpisodeDate{{Number: 1, Date: day, Reference: ref}}}}}
			if review, err := catalogsync.ReviewSecondaryDates(ctx, reviewer, proposal, now, id, ref); !errors.Is(err, catalogsync.ErrConflict) || len(review.Comparisons) != 0 {
				t.Errorf("review: %+v %v", review, err)
			}
			if decision, err := catalogsync.PrepareSecondaryDate(ctx, reviewer, proposal, now, id, ref); !errors.Is(err, catalogsync.ErrConflict) || decision.Receipt != "" {
				t.Errorf("prepare: %+v %v", decision, err)
			}
		}
		var count int
		if err := owner.QueryRow(ctx, "SELECT count(*) FROM secondary_episode_date_reviews").Scan(&count); err != nil || count != 0 {
			t.Errorf("persisted receipts: %d %v", count, err)
		}
		check("", "", "")
	})
	prepare := func(provider, date string) string {
		t.Helper()
		ref := "https://example.test/" + provider
		proposal := feed.Snapshot{Version: 1, ObservedAt: now, Provider: provider, Titles: []feed.Title{{ExternalID: "season", Title: "Ignored", Status: "UNKNOWN", MediaType: "UNKNOWN", ConfirmedEpisodeDates: []feed.ConfirmedEpisodeDate{{Number: 3, Date: date, Reference: ref}}}}}
		if provider == "secondary-a" {
			proposal.Titles[0].SeasonNumber = 3
			proposal.Titles[0].PartNumber = 1
		}
		out, err := catalogsync.PrepareSecondaryDate(ctx, reviewer, proposal, now, id, ref)
		if err != nil || out.Receipt == "" || out.Review == nil {
			t.Fatal(out, err)
		}
		return out.Receipt
	}
	decide := func(receipt string, withdraw bool) {
		t.Helper()
		if _, err := catalogsync.DecideSecondaryDate(ctx, reviewer, receipt, withdraw); err != nil {
			t.Fatal(err)
		}
	}
	stale := func(receipt string) {
		t.Helper()
		if _, err := catalogsync.DecideSecondaryDate(ctx, reviewer, receipt, false); !errors.Is(err, catalogsync.ErrConflict) {
			t.Fatal("accepted stale receipt", err)
		}
	}
	assertRejectedTransition := func(receipt, state string) {
		t.Helper()
		_, err := reviewer.Exec(ctx, "UPDATE secondary_episode_date_reviews SET state=$2 WHERE receipt=$1", receipt, state)
		var constraint *pgconn.PgError
		if !errors.As(err, &constraint) || constraint.Code != "23514" {
			t.Fatalf("invalid review transition to %s was not rejected by the database: %v", state, err)
		}
	}
	a := prepare("secondary-a", day)
	if prepare("secondary-a", day) != a {
		t.Fatal("duplicate pending receipt")
	}
	check("", "", "")
	checkImpact(0, 0)
	decide(a, false)
	decide(a, false)
	check(day, "secondary-a", "https://example.test/secondary-a")
	checkImpact(1, 1)
	b := prepare("secondary-b", "2022-09-14")
	decide(b, false)
	check("", "", "")
	checkImpact(2, 0)
	decide(b, true)
	decide(b, true)
	stale(b)
	assertRejectedTransition(b, "pending")
	assertRejectedTransition(b, "accepted")
	check(day, "secondary-a", "https://example.test/secondary-a")
	queueExec(t, owner, "UPDATE data_sources SET enabled=false WHERE provider_key='secondary-a'")
	check("", "", "")
	stale(a)
	assertRejectedTransition(a, "accepted")
	checkImpact(0, 0)
	queueExec(t, owner, "UPDATE data_sources SET enabled=true WHERE provider_key='secondary-a'")
	check("", "", "")
	stale(a)
	decide(a, true)
	a = prepare("secondary-a", day)
	decide(a, false)
	check(day, "secondary-a", "https://example.test/secondary-a")
	queueExec(t, owner, "UPDATE anime_external_ids SET anime_id='10000000-0000-4000-8000-000000000001' WHERE provider='secondary-a'")
	check("", "", "")
	checkImpact(0, 0)
	queueExec(t, owner, "UPDATE anime_external_ids SET anime_id=$1 WHERE provider='secondary-a'", id)
	check("", "", "")
	stale(a)
	decide(a, true)
	a = prepare("secondary-a", day)
	decide(a, false)
	check(day, "secondary-a", "https://example.test/secondary-a")
	primary.ObservedAt = now.Add(time.Second)
	primary.Titles[0].ConfirmedEpisodeDates = []feed.ConfirmedEpisodeDate{{Number: 3, Date: "2022-09-15", Reference: "https://example.test/correction"}}
	if _, err = catalogsync.Import(ctx, owner, primary, primary.ObservedAt); err != nil {
		t.Fatal(err)
	}
	check("2022-09-15", "", "https://example.test/correction")
	stale(a)
	primary.Titles[0].ConfirmedEpisodeDates = nil
	primary.ObservedAt = now.Add(2 * time.Second)
	if _, err = catalogsync.Import(ctx, owner, primary, primary.ObservedAt); err != nil {
		t.Fatal(err)
	}
	check("", "", "")
	decide(a, true)
	var effects int
	if err = owner.QueryRow(ctx, `SELECT (SELECT count(*) FROM domain_events)+(SELECT count(*) FROM airing_schedule)+(SELECT count(*) FROM notifications)+(SELECT count(*) FROM release_email_jobs)`).Scan(&effects); err != nil || effects != 0 {
		t.Fatal(effects, err)
	}
}
