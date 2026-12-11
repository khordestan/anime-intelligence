package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

func TestFreshPreviewReviewedReturningIsekai(t *testing.T) {
	if os.Getenv("LOCAL_PREVIEW_INTEGRATION") != "1" {
		t.Skip("requires disposable PostgreSQL 17 tools")
	}
	t.Chdir("../..")
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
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
	get := func(path string, value any) {
		t.Helper()
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/anime"+path, nil))
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), value) != nil {
			t.Fatalf("GET %s failed: %d", path, w.Code)
		}
	}
	type edition struct {
		id, title, provider string
		season, part        int32
		year, total         int
		plan                string
		episode             int
		day, daySource      string
	}
	id := func(provider, key string) string { return previewTitleID(provider, key).String() }
	for _, family := range []struct {
		query  string
		titles []edition
	}{
		{"The+Rising+of+the+Shield+Hero", []edition{
			{id: "7a99a543-b460-4fd0-abb6-763df31e76a9", title: "The Rising of the Shield Hero", season: 1, year: 2019, total: 25},
			{id: id(progressionContinuationsProvider, "shield-hero-s2"), title: "The Rising of the Shield Hero Season 2",
				provider: progressionContinuationsProvider, season: 2, year: 2022, total: 13},
			{id: id(progressionContinuationsProvider, shieldSeasonThreeKey), title: "The Rising of the Shield Hero Season 3",
				provider: progressionContinuationsProvider, season: 3, year: 2023, total: 12},
			{id: id(shieldReturnProvider, "season-4"), title: "The Rising of the Shield Hero Season 4",
				provider: shieldReturnProvider, season: 4, year: 2025, total: 12, episode: 12, day: "2025-09-24", daySource: shieldFinaleSource},
			{id: id(shieldReturnProvider, "season-5"), title: "The Rising of the Shield Hero Season 5",
				provider: shieldReturnProvider, season: 5, year: 2027, plan: shieldPlanSource},
		}},
		{"Mushoku+Tensei", []edition{
			{id: id(mushokuPreviewProvider, "season-1"), title: "Mushoku Tensei: Jobless Reincarnation",
				provider: mushokuPreviewProvider, season: 1, year: 2021, total: 23, episode: 1, day: "2021-01-10", daySource: mushokuFirstDaySource},
			{id: id(mushokuPreviewProvider, "season-2"), title: "Mushoku Tensei: Jobless Reincarnation Season 2",
				provider: mushokuPreviewProvider, season: 2, year: 2023, total: 24},
			{id: id(mushokuPreviewProvider, "season-3-part-1"), title: "Mushoku Tensei: Jobless Reincarnation Season 3 Part 1",
				provider: mushokuPreviewProvider, season: 3, part: 1, year: 2026, total: 14},
			{id: id(mushokuPreviewProvider, "season-3-part-2"), title: "Mushoku Tensei: Jobless Reincarnation Season 3 Part 2",
				provider: mushokuPreviewProvider, season: 3, part: 2, year: 2027, plan: mushokuPartTwoSource},
		}},
	} {
		var result struct{ Items []store.Anime }
		get("?q="+family.query+"&mediaType=TV", &result)
		if len(result.Items) != len(family.titles) {
			t.Fatalf("search for %s returned %d results; want %d", family.query, len(result.Items), len(family.titles))
		}
		var graph store.Continuity
		get("/"+family.titles[0].id+"/continuity", &graph)
		if graph.RootID != family.titles[0].id || len(graph.Nodes) != len(family.titles) || graph.Truncated ||
			len(graph.Edges) != len(family.titles)-1 {
			t.Fatalf("wrong continuity for %s: %+v", family.query, graph)
		}
		for i, want := range family.titles {
			if !slices.ContainsFunc(result.Items, func(a store.Anime) bool { return a.ID == want.id }) {
				t.Fatalf("search lost exact ID for %s", want.title)
			}
			var got store.CatalogDetails
			get("/"+want.id+"/details", &got)
			status := "FINISHED"
			if want.plan != "" {
				status = "ANNOUNCED"
			}
			if got.Anime.ID != want.id || got.Anime.Title != want.title ||
				(want.provider != "" && got.Provider != want.provider) ||
				got.Anime.Status != status || got.Anime.MediaType != "TV" || got.Anime.ReleaseYear != want.year ||
				got.Anime.EpisodeCount != want.total || got.Anime.EpisodeCountKnown != (want.total > 0) ||
				got.SeasonNumber != want.season || got.PartNumber != want.part || len(got.Episodes) > 0 {
				t.Fatalf("wrong details for %s: %+v", want.title, got)
			}
			if i > 0 && !slices.ContainsFunc(graph.Edges, func(e store.ContinuityEdge) bool {
				return e.FromID == family.titles[i-1].id && e.ToID == want.id &&
					slices.Equal(e.Providers, []string{want.provider})
			}) {
				t.Fatalf("unexpected predecessor for %s", want.title)
			}
			if want.plan != "" {
				if got.PremierePlan == nil || got.PremierePlan.Period != "2027" || got.PremierePlan.Reference != want.plan {
					t.Fatalf("wrong year-only plan for %s: %+v", want.title, got.PremierePlan)
				}
			} else if got.PremierePlan != nil {
				t.Fatalf("unreviewed plan on %s", want.title)
			}
			dates := got.ConfirmedEpisodeDates
			if want.day != "" {
				if len(dates) != 1 || dates[0].Number != want.episode || dates[0].Date != want.day || dates[0].Reference != want.daySource {
					t.Fatalf("wrong historical days for %s: %+v", want.title, dates)
				}
			} else if len(dates) != 0 {
				t.Fatalf("unreviewed episode date on %s", want.title)
			}
		}
	}
	if err := seedReturningIsekai(ctx, admin, now.Add(time.Second)); err != nil {
		t.Fatalf("recheck the complete packs: %v", err)
	}
	var outbound int
	err = admin.QueryRow(ctx, `SELECT
	    (SELECT count(*) FROM airing_schedule) + (SELECT count(*) FROM domain_events)
	    + (SELECT count(*) FROM notifications) + (SELECT count(*) FROM release_email_jobs)
	    + (SELECT count(*) FROM release_push_subscriptions) + (SELECT count(*) FROM catalog_fetch_jobs)`).Scan(&outbound)
	if err != nil || outbound != 0 {
		t.Fatal("fresh seed or repeated pack verification created release or provider work")
	}
}
