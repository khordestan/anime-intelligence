package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

func TestFreshPreviewReviewedTheatricalContinuations(t *testing.T) {
	if os.Getenv("LOCAL_PREVIEW_INTEGRATION") != "1" {
		t.Skip("requires disposable PostgreSQL 17 tools")
	}
	t.Chdir("../..")
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	root := t.TempDir()
	state, err := openRehearsal(root, "")
	if err != nil {
		t.Fatal(err)
	}
	defer state.close()
	admin, curator, db, stop, err := startDatabase(ctx, root, cleanEnv(root, "127.0.0.1:8080"), state)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	defer admin.Close(ctx)
	defer curator.Close(ctx)
	defer db.Close()
	now := time.Now().UTC()
	if err := seedPreviewCatalog(ctx, admin, curator, now); err != nil {
		t.Fatal(err)
	}
	router := httpapi.NewLocalPreviewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db, 3000)
	get := func(path string, into any) {
		t.Helper()
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/anime"+path, nil))
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), into) != nil {
			t.Fatalf("GET %s: %d %s", path, w.Code, w.Body)
		}
	}
	id := func(p, k string) string { return previewTitleID(p, k).String() }
	soloOne := "10000000-0000-4000-8000-000000000001"
	soloTwo := id(progressionContinuationsProvider, "solo-leveling-s2")
	kaijuOne := id(reviewedTVNumberingProvider, "kaiju-no-8-2024-tv")
	kaijuTwo := id(reviewedTVNumberingProvider, "kaiju-no-8-2025-tv")

	for _, tc := range []struct {
		provider, key, title, format, status, root, relation string
		year, total                                          int
		day, reference, plan                                 string
	}{
		{soloTheatricalProvider, "reawakening", "Solo Leveling: ReAwakening", "MOVIE", "FINISHED", soloOne, "SUMMARY", 2024, 0, "", "", ""},
		{soloTheatricalProvider, "beyond-the-system", "Solo Leveling: Beyond the System", "MOVIE", "ANNOUNCED", soloTwo, "PREQUEL", 0, 0, "", "", ""},
		{kaijuTheatricalProvider, "mission-recon", "Kaiju No. 8: Mission Recon", "MOVIE", "FINISHED", kaijuOne, "SUMMARY", 2025, 0, "", "", ""},
		{kaijuTheatricalProvider, "final-chapter", "Kaiju No. 8 Final Chapter", "MOVIE", "ANNOUNCED", kaijuTwo, "PREQUEL", 2027, 0, "", kaijuFilmPlanSource, "2027"},
		{kaijuTheatricalProvider, "hoshinas-day-off", "Kaiju No. 8: Hoshina's Day Off", "SPECIAL", "FINISHED", kaijuOne, "PARENT", 2025, 1, "2025-03-28", hoshinaSeparateSource, ""},
		{kaijuTheatricalProvider, "narumis-week-at-work", "Kaiju No. 8: Narumi's Week at Work", "ONA", "FINISHED", kaijuTwo, "PARENT", 2026, 4, "2026-09-05", narumiReleaseSource, ""},
	} {
		var d store.CatalogDetails
		animeID := id(tc.provider, tc.key)
		get("/"+animeID+"/details", &d)
		if d.Anime.ID != animeID || d.Anime.Title != tc.title || d.Anime.MediaType != tc.format || d.Anime.Status != tc.status ||
			d.Anime.ReleaseYear != tc.year || d.Anime.EpisodeCount != tc.total || d.Anime.EpisodeCountKnown != (tc.total > 0) ||
			d.Provider != tc.provider || d.SeasonNumber != 0 || d.PartNumber != 0 || len(d.Episodes) != 0 || len(d.Relations) != 1 ||
			d.Relations[0].Type != tc.relation || d.Relations[0].AnimeID != tc.root || len(d.CuratedFeatures) != 0 {
			t.Fatalf("unexpected evidence for %s: %+v", tc.key, d)
		}
		if tc.day == "" && len(d.ConfirmedEpisodeDates) != 0 || tc.day != "" &&
			(len(d.ConfirmedEpisodeDates) != 1 || d.ConfirmedEpisodeDates[0].Number != 1 ||
				d.ConfirmedEpisodeDates[0].Date != tc.day || d.ConfirmedEpisodeDates[0].Reference != tc.reference) {
			t.Fatalf("%s leaked or lost exact date scope: %+v", tc.key, d.ConfirmedEpisodeDates)
		}
		if tc.plan == "" && d.PremierePlan != nil || tc.plan != "" &&
			(d.PremierePlan == nil || d.PremierePlan.Period != tc.plan || d.PremierePlan.Reference != tc.reference) {
			t.Fatalf("%s leaked or lost exact plan: %+v", tc.key, d.PremierePlan)
		}
	}
	for _, tc := range []struct {
		q, format string
		want      []string
	}{
		{"Solo+Leveling", "TV", []string{soloOne, soloTwo}},
		{"Solo+Leveling", "MOVIE", []string{id(soloTheatricalProvider, "reawakening"), id(soloTheatricalProvider, "beyond-the-system")}},
		{"Kaiju+No.+8", "TV", []string{kaijuOne, kaijuTwo}},
		{"Kaiju+No.+8", "MOVIE", []string{id(kaijuTheatricalProvider, "mission-recon"), id(kaijuTheatricalProvider, "final-chapter")}},
	} {
		var rows struct{ Items []store.Anime }
		get("?q="+tc.q+"&mediaType="+tc.format, &rows)
		got := make([]string, 0, len(rows.Items))
		for _, row := range rows.Items {
			got = append(got, row.ID)
		}
		slices.Sort(got)
		slices.Sort(tc.want)
		if !slices.Equal(got, tc.want) {
			t.Fatalf("wrong %s %s search: %v", tc.q, tc.format, got)
		}
	}
	if err := seedReviewedTheatricalContinuations(ctx, admin, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	var effects int
	if err := admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM airing_schedule)+(SELECT count(*) FROM domain_events)
    +(SELECT count(*) FROM notifications)+(SELECT count(*) FROM release_email_jobs)
    +(SELECT count(*) FROM release_push_subscriptions)+(SELECT count(*) FROM catalog_fetch_jobs)`).Scan(&effects); err != nil || effects != 0 {
		t.Fatalf("catalog pack generated timed release or outbound work: %d %v", effects, err)
	}
}
