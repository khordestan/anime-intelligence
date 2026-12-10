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

func TestFreshPreviewReviewedNumberedSeasons(t *testing.T) {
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

	now := time.Now().UTC()
	checkNoPack := func() {
		t.Helper()
		var rows int
		if err := admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM data_sources WHERE provider_key=$1)
	        + (SELECT count(*) FROM anime_external_ids WHERE provider=$1)`, numberedSeasonsProvider).Scan(&rows); err != nil || rows != 0 {
			t.Fatal("broken pack left source or identity mappings", err)
		}
	}
	if err := seedNumberedSeasons(ctx, admin, now); err == nil {
		t.Fatal("accepted missing originals")
	}
	checkNoPack()

	// Prove that a failed insert in the final franchise cannot leave the first
	// two installed or an incorrect continuity edge on an original.
	const reject = "ALTER TABLE anime ADD CONSTRAINT synthetic_block_log_horizon CHECK (canonical_title <> 'Log Horizon: Destruction of the Round Table')"
	if _, err := admin.Exec(ctx, reject); err != nil {
		t.Fatal(err)
	}
	if err := seedPreviewCatalog(ctx, admin, curator, now); err == nil {
		t.Fatal("unexpected success with a late rejected edition")
	}
	checkNoPack()
	if _, err := admin.Exec(ctx, "ALTER TABLE anime DROP CONSTRAINT synthetic_block_log_horizon"); err != nil {
		t.Fatal(err)
	}
	if err := seedNumberedSeasons(ctx, admin, now); err != nil {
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
	details := func(id string) store.CatalogDetails {
		t.Helper()
		var d store.CatalogDetails
		get("/"+id+"/details", &d)
		return d
	}
	facts := [][2]struct {
		key    string
		total  int
		status string
		year   int
	}{
		{{"wistoria-s2", 12, "FINISHED", 2026}, {"wistoria-s3", 0, "ANNOUNCED", 0}},
		{{"mashle-s2", 12, "FINISHED", 2024}, {"mashle-s3", 0, "ANNOUNCED", 2027}},
		{{"log-horizon-s2", 25, "FINISHED", 2014}, {"log-horizon-s3", 12, "FINISHED", 2021}},
	}
	for i, a := range numberedSeasonAnchors() {
		original := details(a.id)
		if original.Provider != a.provider || original.SeasonNumber != 1 || original.Anime.Title != a.title ||
			original.Anime.EpisodeCount != a.total || len(original.ConfirmedEpisodeDates) != 0 || original.PremierePlan != nil {
			t.Fatalf("%s original metadata changed", a.key)
		}
		var graph store.Continuity
		get("/"+a.id+"/continuity", &graph)
		if graph.RootID != a.id || len(graph.Nodes) != 3 || len(graph.Edges) != 2 || graph.Truncated {
			t.Fatalf("incorrect continuity from %s", a.key)
		}

		prev := a.id
		for j, want := range facts[i] {
			id := previewTitleID(numberedSeasonsProvider, want.key).String()
			d := details(id)
			if d.Provider != numberedSeasonsProvider || d.SeasonNumber != int32(j+2) || d.Anime.ID != id ||
				d.Anime.MediaType != "TV" || d.Anime.Status != want.status || d.Anime.ReleaseYear != want.year || d.Anime.EpisodeCount != want.total ||
				d.Anime.EpisodeCountKnown != (want.total > 0) || len(d.Episodes) > 0 || len(d.CuratedFeatures) > 0 {
				t.Fatalf("wrong exact scope for %s", want.key)
			}
			if !slices.ContainsFunc(graph.Edges, func(e store.ContinuityEdge) bool {
				return e.FromID == prev && e.ToID == id && slices.Equal(e.Providers, []string{numberedSeasonsProvider})
			}) {
				t.Fatalf("incorrect predecessor for %s", want.key)
			}
			wantGenres := map[string][]string{
				"wistoria-s2": {"Action", "Fantasy"},
				"mashle-s2":   {"Action", "Comedy", "Fantasy"},
			}[want.key]
			if !slices.Equal(d.Genres, wantGenres) {
				t.Fatalf("wrong or inherited genres for %s", want.key)
			}
			if want.key == "wistoria-s2" {
				dates := d.ConfirmedEpisodeDates
				if len(dates) != 1 || dates[0].Number != 12 || dates[0].Date != "2026-06-28" || dates[0].Reference != wistoriaSeasonNews {
					t.Fatal("Wistoria publisher episode #24 was not kept as season-local episode 12")
				}
			} else if len(d.ConfirmedEpisodeDates) != 0 {
				t.Fatalf("unexpected day on %s", want.key)
			}
			if want.key == "mashle-s3" {
				if d.PremierePlan == nil || d.PremierePlan.Period != "2027-01" || d.PremierePlan.Reference != mashleSeasonNews {
					t.Fatal("wrong plan precision or attribution for Mashle")
				}
			} else if d.PremierePlan != nil {
				t.Fatalf("unexpected plan on %s", want.key)
			}
			prev = id
		}
	}
	var jobs int
	if err := admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM airing_schedule) + (SELECT count(*) FROM domain_events)
	    + (SELECT count(*) FROM notifications) + (SELECT count(*) FROM release_email_jobs)
	    + (SELECT count(*) FROM release_push_subscriptions) + (SELECT count(*) FROM catalog_fetch_jobs)`).Scan(&jobs); err != nil || jobs != 0 {
		t.Fatal("offline season evidence created schedule, notification or provider work", err)
	}
	t.Log("numbered seasons: exact original mappings and separate chains; Wistoria #24 is S2E12; Mashle month only; Log Horizon 25/25/12")
}
