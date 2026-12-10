package postgres_test

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/premiere"
	"github.com/khordestan/anime-intelligence/internal/platform/catalogsync"
)

func TestCatalogReleaseEvidenceSeparatesCalendarPlansPredictionsAndConfirmations(t *testing.T) {
	_, owner, _, runtimeDSN := testDB(t)
	ctx := context.Background()
	now := time.Now().UTC().Add(-5 * time.Minute).Truncate(time.Microsecond)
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
		t.Fatal("dedicated diagnostics reader rejected")
	}

	const provider = "synthetic-release-evidence"
	const citation = "https://example.com/hidden-release-citation"
	queueExec(t, owner, `INSERT INTO data_sources(provider_key,display_name,enabled,policy_url)
	  VALUES($1,'Synthetic release evidence',true,$2)`, provider, citation)
	released, planned := now.Add(-time.Hour), now.Add(time.Hour)
	day := func(days int) string { return now.AddDate(0, 0, days).Format(time.DateOnly) }
	s := feed.Snapshot{Version: 1, Provider: provider, ObservedAt: now, Titles: []feed.Title{
		{ExternalID: "calendar", Title: "Historical calendar fixture", MediaType: "TV", Status: "FINISHED",
			ConfirmedEpisodeDates: []feed.ConfirmedEpisodeDate{
				{Number: 1, Date: day(-3), Reference: citation},
				{Number: 2, Date: day(-2), Reference: citation},
			}},
		{ExternalID: "month", Title: "Month plan fixture", MediaType: "TV", Status: "ANNOUNCED",
			PremierePlan: &premiere.Plan{Period: now.AddDate(0, 2, 0).Format("2006-01"), Reference: citation}},
		{ExternalID: "day", Title: "Day plan fixture", MediaType: "TV", Status: "ANNOUNCED",
			PremierePlan: &premiere.Plan{Period: day(14), Reference: citation}},
		{ExternalID: "year", Title: "Year plan fixture", MediaType: "TV", Status: "ANNOUNCED",
			PremierePlan: &premiere.Plan{Period: now.AddDate(2, 0, 0).Format("2006"), Reference: citation}},
		{ExternalID: "timed", Title: "Timed fixture", MediaType: "TV", Status: "RELEASING",
			Episodes: []feed.Episode{
				{Number: 1, Track: "SUB", ReleasedAt: &released},
				{Number: 2, Track: "SUB", ScheduledAt: &planned},
			}},
	}}
	if _, err := catalogsync.Import(ctx, owner, s, now); err != nil {
		t.Fatalf("seed failed: %v", err)
	}
	s.ObservedAt = now.Add(time.Minute)
	nextPlan := planned.Add(time.Minute)
	s.Titles = []feed.Title{s.Titles[4]}
	s.Titles[0].Episodes = []feed.Episode{{Number: 2, Track: "SUB", ScheduledAt: &nextPlan}}
	if _, err := catalogsync.Import(ctx, owner, s, s.ObservedAt); err != nil {
		t.Fatalf("prediction revision failed: %v", err)
	}
	status, err := catalogsync.Inspect(ctx, reader, s.ObservedAt, time.Hour)
	want := catalogsync.ReleaseEvidenceCoverage{PredictionRows: 1, PrimaryCalendarTitles: 1, PrimaryCalendarDates: 2, PrimaryYearPlans: 1, PrimaryMonthPlans: 1, PrimaryDayPlans: 1}
	if err != nil || status.EpisodeSchedules != 2 || status.ConfirmedEpisodes != 1 || status.ReleaseEvidence != want {
		t.Fatalf("incorrect independent release evidence counts: %+v %v", status, err)
	}
	raw, err := json.Marshal(status)
	if err != nil || !strings.Contains(string(raw), `"releaseEvidence":{`) || strings.Contains(string(raw), citation) ||
		strings.Contains(string(raw), "Historical calendar fixture") {
		t.Fatal("JSON evidence counts exposed raw references or titles, or did not render")
	}
	text, err := catalogsync.Prometheus(status)
	if err != nil || !strings.Contains(text, "anime_catalog_release_evidence_primary_calendar_dates 2\n") ||
		!strings.Contains(text, "anime_catalog_release_evidence_primary_year_plans 1\n") ||
		!strings.Contains(text, "anime_catalog_confirmed_episodes 1\n") || strings.Contains(text, provider) ||
		strings.Contains(text, citation) {
		t.Fatal("Prometheus evidence renderer did not preserve the aggregate boundary")
	}
}
