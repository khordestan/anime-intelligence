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

func TestReviewedDanmachiSnapshotKeepsRegularEditions(t *testing.T) {
	now := time.Now().UTC()
	s := danmachiSnapshot(now)
	if err := s.Validate(now); err != nil || len(s.Titles) != 6 {
		t.Fatal("invalid reviewed DanMachi catalog", err)
	}
	for i, total := range []int{12, 12, 22, 15, 0, 12} {
		title := s.Titles[i]
		if total == 0 {
			if title.Status != "ANNOUNCED" || title.EpisodeCount != nil || title.ReleaseYear != 0 ||
				title.MediaType != "UNKNOWN" || len(title.Genres) > 0 {
				t.Fatal("announcement inherited an unsupported fact")
			}
		} else if title.Status != "FINISHED" || title.EpisodeCount == nil || *title.EpisodeCount != total ||
			title.MediaType != "TV" || !slices.Contains(title.Genres, "Fantasy") {
			t.Fatalf("wrong scope for %s", title.Title)
		}
		if title.PartNumber != 0 || len(title.Episodes) > 0 || len(title.ConfirmedEpisodeDates) > 0 || title.PremierePlan != nil {
			t.Fatalf("unexpected episode or plan for %s", title.Title)
		}
	}
}

func TestFreshPreviewReviewedDanmachiEditions(t *testing.T) {
	if os.Getenv("LOCAL_PREVIEW_INTEGRATION") != "1" {
		t.Skip("requires disposable PostgreSQL 17 tools")
	}
	t.Chdir("../..")
	ctx := context.Background()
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
	if err := seedPreviewDanmachi(ctx, admin, now); err == nil {
		t.Fatal("accepted a missing reviewed original")
	}
	var partial int
	if err := admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM data_sources WHERE provider_key=$1)
		+ (SELECT count(*) FROM anime_external_ids WHERE provider=$1)`, danmachiProvider).Scan(&partial); err != nil || partial != 0 {
		t.Fatal("failed import left source or identity mappings", err)
	}
	if err := seedPreviewCatalog(ctx, admin, curator, now); err != nil {
		t.Fatal(err)
	}

	router := httpapi.NewLocalPreviewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db, 3000)
	get := func(path string, value any) {
		t.Helper()
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), value) != nil {
			t.Fatalf("GET %s failed: %d", path, w.Code)
		}
	}
	animePath := "/api/v1/anime/"
	detail := func(id string) store.CatalogDetails {
		t.Helper()
		var value store.CatalogDetails
		get(animePath+id+"/details", &value)
		return value
	}
	original := detail(danmachiOriginalID)
	if original.Provider != "editorial-setting-s1" || original.SeasonNumber != 1 ||
		!original.Anime.EpisodeCountKnown || original.Anime.EpisodeCount != 13 || !slices.Contains(original.Synonyms, "DanMachi") {
		t.Fatal("original identity or facts were overwritten")
	}

	var searched struct{ Items []store.Anime }
	get("/api/v1/anime?q=DanMachi&limit=20&cursor=start", &searched)
	if len(searched.Items) != 7 || !slices.ContainsFunc(searched.Items, func(a store.Anime) bool { return a.ID == danmachiOriginalID }) {
		t.Fatal("shorthand search did not return all seven reviewed editions once")
	}

	var graph store.Continuity
	get(animePath+danmachiOriginalID+"/continuity", &graph)
	if graph.RootID != danmachiOriginalID || len(graph.Nodes) != 6 || len(graph.Edges) != 5 || graph.Truncated {
		t.Fatal("the main-season chain is not exact")
	}
	previous := danmachiOriginalID
	var sideID string
	expectedTotals := []int{12, 12, 22, 15, 0, 12}
	expectedYears := []int{2019, 2020, 2022, 2024, 0, 2017}
	for i, edition := range danmachiSnapshot(now).Titles {
		id := previewTitleID(danmachiProvider, edition.ExternalID).String()
		value := detail(id)
		total := expectedTotals[i]
		if value.Provider != danmachiProvider || value.Anime.ID != id || value.Anime.Title != edition.Title ||
			value.Anime.MediaType != edition.MediaType || value.Anime.Status != edition.Status ||
			value.Anime.ReleaseYear != expectedYears[i] || value.Anime.EpisodeCountKnown != (total != 0) ||
			value.Anime.EpisodeCount != total || value.SeasonNumber != edition.SeasonNumber ||
			len(value.Episodes) != 0 || len(value.ConfirmedEpisodeDates) != 0 || value.PremierePlan != nil ||
			!slices.Equal(value.Genres, edition.Genres) {
			t.Fatalf("incorrect exact detail for %s: %+v", edition.ExternalID, value)
		}
		if len(value.CuratedFeatures) != 0 {
			t.Fatalf("style inherited by %s", edition.ExternalID)
		}
		if edition.ExternalID == "sword-oratoria-tv" {
			sideID = id
			if len(value.Relations) != 1 || value.Relations[0].Type != "PARENT" || value.Relations[0].AnimeID != danmachiOriginalID {
				t.Fatal("side story lost its explicit separate parent")
			}
			continue
		}
		wantPrevious := previous
		if !slices.ContainsFunc(value.Relations, func(r store.CatalogRelation) bool {
			return r.Type == "PREQUEL" && r.AnimeID == wantPrevious
		}) || !slices.ContainsFunc(graph.Edges, func(e store.ContinuityEdge) bool {
			return e.FromID == wantPrevious && e.ToID == id && slices.Equal(e.Providers, []string{danmachiProvider})
		}) {
			t.Fatalf("wrong previous season for %s", edition.ExternalID)
		}
		previous = id
	}
	get(animePath+sideID+"/continuity", &graph)
	if graph.RootID != sideID || len(graph.Nodes) != 1 || len(graph.Edges) != 0 {
		t.Fatal("side story was treated as a main-season sequel")
	}
	var work int
	if err := admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM airing_schedule) + (SELECT count(*) FROM domain_events)
	    + (SELECT count(*) FROM notifications) + (SELECT count(*) FROM release_email_jobs)
	    + (SELECT count(*) FROM release_push_subscriptions) + (SELECT count(*) FROM catalog_fetch_jobs)`).Scan(&work); err != nil || work != 0 {
		t.Fatal("offline editions created release or provider work", err)
	}
	t.Log("DanMachi: six separate main seasons, 22 regular episodes across both season-four cours, season six announced without a date or total, and Sword Oratoria outside the season chain")
}
