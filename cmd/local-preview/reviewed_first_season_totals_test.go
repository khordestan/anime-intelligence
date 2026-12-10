package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

func TestFreshPreviewReviewedFirstSeasonTotals(t *testing.T) {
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
	if err := seedPreviewCatalog(ctx, admin, curator, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if err := createSyntheticAccount(ctx, db, previewEmail, state.keys.First); err != nil {
		t.Fatal(err)
	}
	login, err := db.Login(ctx, previewEmail, state.keys.First)
	if err != nil {
		t.Fatal("could not authenticate the synthetic account")
	}

	h := httpapi.NewLocalPreviewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db, 3000)
	call := func(method, path, token string, body any, status int, out any) {
		t.Helper()
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal("could not encode fixture request")
		}
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(method, "/api/v1"+path, bytes.NewReader(data))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		h.ServeHTTP(rec, req)
		if rec.Code != status || out != nil && json.Unmarshal(rec.Body.Bytes(), out) != nil {
			t.Fatalf("%s %s: unexpected HTTP status or projection %d", method, path, rec.Code)
		}
	}
	// Publisher-confirmed counts, with stable IDs from the existing preview,
	// not a second catalog record or season-wide number inferred by the test.
	for _, w := range []struct {
		id, title   string
		year, total int
		wantStyle   bool
	}{
		{"33100000-0000-4000-8000-000000000001", "Wistoria: Wand and Sword", 2024, 12, true},
		{"33100000-0000-4000-8000-000000000002", "Mashle: Magic and Muscles", 2023, 12, true},
		{"33100000-0000-4000-8000-000000000003", "Little Witch Academia", 2017, 25, true},
		{"33100000-0000-4000-8000-000000000004", "Is It Wrong to Try to Pick Up Girls in a Dungeon?", 2015, 13, true},
		{"33100000-0000-4000-8000-000000000005", "Delicious in Dungeon", 2024, 24, true},
		{previewTitleID("offline-preview-leveling-cases", "log-horizon-s1").String(), "Log Horizon", 2013, 25, false},
	} {
		var d store.CatalogDetails
		call("GET", "/anime/"+w.id+"/details", "", nil, 200, &d)
		a := d.Anime
		if a.Title != w.title || a.ID != w.id || a.MediaType != "TV" || a.ReleaseYear != w.year || d.SeasonNumber != 1 ||
			!a.EpisodeCountKnown || a.EpisodeCount != w.total || a.Status != "FINISHED" {
			t.Fatalf("wrong completed episode total for %s", w.title)
		}
		if len(d.Episodes) > 0 || len(d.ConfirmedEpisodeDates) > 0 || d.PremierePlan != nil || (len(d.CuratedFeatures) > 0) != w.wantStyle {
			t.Fatalf("episode-total review changed the source's release or style scope for %s", w.title)
		}
		var e store.Entry
		call("POST", "/tracker", login.Token, map[string]any{
			"animeId": w.id, "watchStatus": "COMPLETED", "episodesWatched": w.total,
		}, 201, &e)
		if e.AnimeID != w.id || e.TotalEpisodes != w.total || e.EpisodesWatched != w.total || e.WatchStatus != "COMPLETED" {
			t.Fatalf("the tracker dropped the exact edition count for %s", w.title)
		}
	}
	for _, id := range []string{
		previewTitleID("offline-preview-black-clover", "second-tv-2026").String(),
		previewTitleID("offline-preview-reviewed-frieren", "frieren-s3").String(),
		previewTitleID("offline-preview-progression-continuations", "shangri-la-frontier-s3").String(),
	} {
		var d store.CatalogDetails
		call("GET", "/anime/"+id+"/details", "", nil, 200, &d)
		if d.Anime.EpisodeCountKnown {
			t.Fatal("an unfinished or announced season inherited a completed count")
		}
	}
	var alerts struct{ Items []json.RawMessage }
	call("GET", "/notifications", login.Token, nil, 200, &alerts)
	if len(alerts.Items) != 0 {
		t.Fatal("episode totals produced an alert")
	}
}
