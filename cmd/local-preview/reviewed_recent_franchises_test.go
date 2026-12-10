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

func TestFreshPreviewReviewedRecentFranchises(t *testing.T) {
	if os.Getenv("LOCAL_PREVIEW_INTEGRATION") != "1" {
		t.Skip("requires disposable PostgreSQL 17 tools")
	}
	t.Chdir("../..")
	ctx, root := context.Background(), t.TempDir()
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
	now := time.Now().UTC().Truncate(time.Microsecond)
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
		title, format, status string
		year, total           int
		season                int32
	}
	for _, cohort := range []struct {
		query, provider string
		editions        []edition
	}{
		{"Jujutsu+Kaisen&mediaType=TV", "offline-preview-reviewed-jujutsu-kaisen", []edition{
			{"Jujutsu Kaisen", "TV", "FINISHED", 2020, 24, 1},
			{"Jujutsu Kaisen Season 2", "TV", "FINISHED", 2023, 23, 2},
			{"Jujutsu Kaisen Season 3", "TV", "FINISHED", 2026, 12, 3},
			{"Jujutsu Kaisen Season 4", "TV", "ANNOUNCED", 0, 0, 4},
		}},
		{"Fire+Force", "offline-preview-reviewed-fire-force", []edition{
			{"Fire Force", "TV", "FINISHED", 2019, 24, 1},
			{"Fire Force Season 2", "TV", "FINISHED", 2020, 24, 2},
			{"Fire Force Season 3", "TV", "FINISHED", 2025, 25, 3},
		}},
		{"Dr.+Stone", "offline-preview-reviewed-dr-stone", []edition{
			{"Dr. Stone", "TV", "FINISHED", 2019, 24, 1},
			{"Dr. Stone: Stone Wars", "TV", "FINISHED", 2021, 11, 2},
			{"Dr. Stone: Ryusui", "SPECIAL", "FINISHED", 2022, 1, 0},
			{"Dr. Stone: New World", "TV", "FINISHED", 2023, 22, 3},
			{"Dr. Stone: Science Future", "TV", "FINISHED", 2025, 37, 4},
			{"Dr. Stone: Terraforming", "UNKNOWN", "ANNOUNCED", 0, 0, 0},
		}},
	} {
		var result struct{ Items []store.Anime }
		get("?q="+cohort.query, &result)
		if len(result.Items) != len(cohort.editions) {
			t.Fatalf("search %s returned %d editions; want %d", cohort.query, len(result.Items), len(cohort.editions))
		}
		ids := make(map[string]string, len(result.Items))
		for _, a := range result.Items {
			ids[a.Title] = a.ID
		}

		var graph store.Continuity
		get("/"+ids[cohort.editions[0].title]+"/continuity", &graph)
		if graph.RootID != ids[cohort.editions[0].title] || len(graph.Nodes) != len(cohort.editions) ||
			len(graph.Edges) != len(cohort.editions)-1 || graph.Truncated {
			t.Fatalf("incorrect exact chain for %s", cohort.query)
		}
		for i, want := range cohort.editions {
			id := ids[want.title]
			var got store.CatalogDetails
			get("/"+id+"/details", &got)
			if id == "" || got.Anime.ID != id || got.Provider != cohort.provider ||
				got.Anime.Title != want.title || got.Anime.MediaType != want.format || got.Anime.Status != want.status ||
				got.Anime.ReleaseYear != want.year || got.Anime.EpisodeCount != want.total ||
				got.Anime.EpisodeCountKnown != (want.total > 0) || got.SeasonNumber != want.season || got.PartNumber != 0 ||
				len(got.Episodes) > 0 || got.PremierePlan != nil || len(got.CuratedFeatures) != 0 {
				t.Fatalf("unexpected details for %s", want.title)
			}
			if i > 0 && !slices.ContainsFunc(graph.Edges, func(e store.ContinuityEdge) bool {
				return e.FromID == ids[cohort.editions[i-1].title] && e.ToID == id &&
					slices.Equal(e.Providers, []string{cohort.provider})
			}) {
				t.Fatalf("wrong predecessor for %s", want.title)
			}
			dates := got.ConfirmedEpisodeDates
			if want.title == "Dr. Stone: Science Future" {
				if len(dates) != 1 || dates[0].Number != 37 || dates[0].Date != "2026-06-25" ||
					dates[0].Reference != "https://dr-stone.jp/news/6340/" {
					t.Fatal("wrong Science Future finale day/source")
				}
			} else if len(dates) != 0 {
				t.Fatalf("unreviewed date added for %s", want.title)
			}
		}
	}
	for _, search := range []struct{ query, title string }{
		{"?q=Dr.+Stone+Season+2", "Dr. Stone: Stone Wars"},
		{"?q=Dr.+Stone&mediaType=SPECIAL", "Dr. Stone: Ryusui"},
		{"?q=Enen+no+Shouboutai%3A+San+no+Shou", "Fire Force Season 3"},
	} {
		var result struct{ Items []store.Anime }
		get(search.query, &result)
		if len(result.Items) != 1 || result.Items[0].Title != search.title {
			t.Fatalf("exact search %s did not isolate %s", search.query, search.title)
		}
	}
	var movies struct{ Items []store.Anime }
	get("?q=Jujutsu+Kaisen&mediaType=MOVIE", &movies)
	if len(movies.Items) != 1 || movies.Items[0].Title != "Jujutsu Kaisen 0" {
		t.Fatal("the movie filter did not isolate Jujutsu Kaisen 0")
	}
	var film, first store.CatalogDetails
	get("/"+movies.Items[0].ID+"/details", &film)
	get("/"+previewTitleID("offline-preview-reviewed-jujutsu-kaisen", "season-1").String()+"/details", &first)
	if film.Provider != "offline-preview-reviewed-jujutsu-kaisen" || film.Anime.MediaType != "MOVIE" ||
		film.Anime.ReleaseYear != 2021 || film.Anime.EpisodeCountKnown || film.SeasonNumber != 0 ||
		film.PremierePlan != nil || len(film.Episodes)+len(film.ConfirmedEpisodeDates) != 0 ||
		!slices.ContainsFunc(first.Relations, func(r store.CatalogRelation) bool {
			return r.AnimeID == film.Anime.ID && r.Type == "SIDE_STORY" && r.MediaType == "MOVIE"
		}) {
		t.Fatal("the original film acquired TV numbering, timing, or the wrong relation")
	}
	var sideEffects int
	if err := admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM airing_schedule)
		+ (SELECT count(*) FROM domain_events) + (SELECT count(*) FROM notifications)
		+ (SELECT count(*) FROM release_email_jobs) + (SELECT count(*) FROM release_push_subscriptions)
		+ (SELECT count(*) FROM catalog_fetch_jobs)`).Scan(&sideEffects); err != nil || sideEffects != 0 {
		t.Fatal("offline packs added timing or notice/source work", err)
	}
	if added, err := refreshPreviewCatalog(ctx, admin, now.Add(time.Minute)); err != nil || added != 0 {
		t.Fatalf("refresh rewrote the full fresh packs: %d %v", added, err)
	}
	t.Log("reviewed franchises: Fire Force 24/24/25; Dr. Stone 24/11/1/22/37 plus undated Terraforming; Jujutsu Kaisen 24/23/12, separate undated Season 4 and film; zero external work")
}
