package postgres_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/premiere"
	"github.com/khordestan/anime-intelligence/internal/platform/catalogsync"
	"github.com/khordestan/anime-intelligence/internal/platform/postgres"
)

func TestReviewedStatusAndYearHideConflictingPremierePlan(t *testing.T) {
	owner, _, curator, _, runtimeDSN := fieldReviewDB(t)
	ctx := context.Background()
	for _, source := range []string{"premiere-base", "premiere-review"} {
		queueExec(t, owner, `INSERT INTO data_sources(provider_key,display_name,enabled,policy_url)
			VALUES($1,$1,true,'https://example.com/policy')`, source)
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	baseAt := now.Add(-time.Hour)
	want := premiere.Plan{Period: "2027-10", Reference: "https://example.com/announcement"}
	input := feed.Snapshot{Version: 1, ObservedAt: baseAt, Provider: "premiere-base", Titles: []feed.Title{{
		ExternalID: "one", Title: "Synthetic announced installment", MediaType: "TV", Status: "ANNOUNCED",
		SeasonNumber: 3, ReleaseYear: 2027, PremierePlan: &want,
	}}}
	if imported, err := catalogsync.Import(ctx, owner, input, now); err != nil || imported.Titles != 1 || imported.SeasonAnnouncements+imported.ScheduleRevisions+imported.ReleaseEvents != 0 {
		t.Fatalf("plan import unexpectedly changed release state: %+v %v", imported, err)
	}
	var id string
	if err := owner.QueryRow(ctx, `SELECT anime_id::text FROM anime_external_ids WHERE provider='premiere-base' AND external_id='one'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	queueExec(t, owner, `INSERT INTO anime_external_ids(anime_id,provider,external_id) VALUES($1,'premiere-review','other')`, id)

	db, err := postgres.Open(ctx, runtimeDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	read := func(expectPlan bool, status string, year int) {
		t.Helper()
		d, found, err := db.Repository("").CatalogDetails(ctx, id)
		if err != nil || !found || d.Anime.Status != status || d.Anime.ReleaseYear != year ||
			(expectPlan && (d.PremierePlan == nil || *d.PremierePlan != want)) || (!expectPlan && d.PremierePlan != nil) || len(d.Episodes) > 0 {
			t.Fatalf("unexpected public premiere projection: %+v %v", d, err)
		}
	}
	read(true, "ANNOUNCED", 2027)
	apply := func(field, scalar string, expected int, at time.Time) {
		t.Helper()
		choice := catalogsync.FieldSelection{AnimeID: id, Field: field, Mode: "BASE", ExpectedRevision: &expected}
		if scalar != "" {
			choice.Mode, choice.Provider, choice.ExternalID = "SELECT", "premiere-review", "other"
			choice.Scalar, choice.ObservedAt = json.RawMessage(scalar), at.Add(-time.Minute)
		}
		review := catalogsync.FieldReview{Version: 1, ReviewedAt: at, Reference: "https://example.com/review", Selections: []catalogsync.FieldSelection{choice}}
		if result, err := catalogsync.ReviewFields(ctx, curator, review, now, true); err != nil || !result.Applied {
			t.Fatalf("review failed for %s: %+v %v", field, result, err)
		}
	}
	apply("status", `"CANCELLED"`, 0, baseAt.Add(10*time.Minute))
	read(false, "CANCELLED", 2027)
	apply("releaseYear", `2028`, 0, baseAt.Add(20*time.Minute))
	apply("status", "", 1, baseAt.Add(30*time.Minute))
	read(false, "ANNOUNCED", 2028)
	apply("releaseYear", "", 1, baseAt.Add(40*time.Minute))
	read(true, "ANNOUNCED", 2027)
}
