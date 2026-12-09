package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

var expectedClassicBatch = []struct {
	key, title, previous string
	year, total          int
}{
	{"naruto-shippuden", "Naruto Shippuden", "C10296", 2007, 500},
	{"code-geass-r2", "Code Geass: Lelouch of the Rebellion R2", "C12499", 2008, 25},
	{"mob-psycho-ii", "Mob Psycho 100 II", "C15838", 2019, 13},
	{"mob-psycho-iii", "Mob Psycho 100 III", "mob-psycho-ii", 2022, 12},
	{"sailor-moon-r", "Sailor Moon R", "C8806", 1993, 43},
	{"sailor-moon-s", "Sailor Moon S", "sailor-moon-r", 1994, 38},
	{"sailor-moon-supers", "Sailor Moon SuperS", "sailor-moon-s", 1995, 39},
	{"sailor-moon-sailor-stars", "Sailor Moon Sailor Stars", "sailor-moon-supers", 1996, 34},
	{"yu-yu-hakusho-1992", "Yu Yu Hakusho", "", 1992, 112},
	{"hikaru-no-go-2001", "Hikaru no Go", "", 2001, 75},
}

func TestClassicBatchMapsTheExactRegularTelevisionRuns(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", classicBatchPath))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	s, anchors, err := decodeClassicBatch(bytes.NewReader(raw), now)
	if err != nil || s.Provider != classicBatchProvider || len(s.Titles) != len(expectedClassicBatch) || len(anchors) != 4 {
		t.Fatal("invalid reviewed batch", err)
	}
	for i, want := range expectedClassicBatch {
		title := s.Titles[i]
		if title.ExternalID != want.key || title.Title != want.title || title.ReleaseYear != want.year ||
			title.EpisodeCount == nil || *title.EpisodeCount != want.total || title.MediaType != "TV" ||
			title.Status != "UNKNOWN" || len(title.Episodes) != 0 || len(title.ConfirmedEpisodeDates) != 0 {
			t.Fatalf("incorrect exact work: %+v", title)
		}
		if want.previous == "" {
			if len(title.Relations) != 0 {
				t.Fatalf("unreviewed continuity for %s", title.Title)
			}
		} else if len(title.Relations) != 1 || title.Relations[0].ExternalID != want.previous || title.Relations[0].Type != "PREQUEL" {
			t.Fatalf("wrong previous installment: %+v", title.Relations)
		}
	}
	for name, altered := range map[string]string{
		"wrong anchor":    strings.Replace(string(raw), "C10296", "C10997", 1),
		"duplicate key":   strings.Replace(string(raw), "mob-psycho-iii", "mob-psycho-ii", 1),
		"same work":       strings.Replace(string(raw), `"title": "Naruto Shippuden"`, `"title": "Na-ruto"`, 1),
		"misordered":      strings.Replace(string(raw), "2022", "2018", 1),
		"unreviewed date": strings.Replace(string(raw), `"total": 500`, `"total": 500, "episodes": []`, 1),
		"trailing":        string(raw) + "{}",
		"oversized":       string(raw) + strings.Repeat(" ", 16<<10),
	} {
		t.Run(name, func(t *testing.T) {
			if _, _, err := decodeClassicBatch(strings.NewReader(altered), now); err == nil {
				t.Fatal("accepted out-of-scope fixture")
			}
		})
	}
}

func TestFreshPreviewClassicBatchKeepsSeparateContinuityAndProgress(t *testing.T) {
	if os.Getenv("LOCAL_PREVIEW_INTEGRATION") != "1" {
		t.Skip("set LOCAL_PREVIEW_INTEGRATION=1 with disposable PostgreSQL 17 binaries on PATH")
	}
	t.Chdir("../..")
	ctx := context.Background()
	dir := t.TempDir()
	state, err := openRehearsal(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	admin, curator, db, stop, err := startDatabase(ctx, dir, cleanEnv(dir, "127.0.0.1:8080"), state)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	defer admin.Close(ctx)
	defer curator.Close(ctx)
	defer db.Close()
	now := time.Now().UTC()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := admin.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	checkNoPartial := func() {
		t.Helper()
		var partial int
		err := admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM data_sources WHERE provider_key=$1)+
			(SELECT count(*) FROM anime_external_ids WHERE provider=$1)`, classicBatchProvider).Scan(&partial)
		if err != nil || partial != 0 {
			t.Fatalf("failed import left partial authority: %d %v", partial, err)
		}
	}
	if err := seedClassicBatch(ctx, admin, now); err == nil {
		t.Fatal("accepted missing originals")
	}
	checkNoPartial()
	if err := seedReviewedTV(ctx, admin, now); err != nil {
		t.Fatal(err)
	}
	ids := map[string]string{}
	for key := range classicAnchors {
		var id string
		err := admin.QueryRow(ctx, `SELECT anime_id::text FROM anime_external_ids WHERE provider=$1 AND external_id=$2`,
			reviewedTVProvider, key).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		ids[key] = id
	}
	const lookalike = "2eb1e96a-84c0-4b9e-9dcf-942aad389b5c"
	exec("INSERT INTO anime(id,canonical_title) VALUES($1,'Sailor Moon: Sailor-Stars')", lookalike)
	if err := seedClassicBatch(ctx, admin, now); err == nil {
		t.Fatal("accepted an unmapped lookalike")
	}
	checkNoPartial()
	exec("DELETE FROM anime WHERE id=$1", lookalike)
	h := httpapi.NewLocalPreviewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db, 3000)
	get := func(path string, result any) {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), result) != nil {
			t.Fatalf("catalog request failed: %d %s", w.Code, w.Body)
		}
	}
	var before, after struct{ Items []store.Anime }
	get("/api/v1/anime?limit=100", &before)
	if err := seedClassicBatch(ctx, admin, now); err != nil {
		t.Fatal(err)
	}
	get("/api/v1/anime?limit=100", &after)
	if added := len(after.Items) - len(before.Items); added != len(expectedClassicBatch) {
		t.Fatalf("expected %d new catalog entries, got %d", len(expectedClassicBatch), added)
	}
	byTitle := map[string]store.Anime{}
	for _, title := range after.Items {
		byTitle[title.Title] = title
	}
	for key, anchor := range classicAnchors {
		var d store.CatalogDetails
		get("/api/v1/anime/"+ids[key]+"/details", &d)
		if d.Provider != reviewedTVProvider || d.Anime.ID != ids[key] || d.Anime.Title != anchor.title ||
			d.Anime.EpisodeCount != anchor.total || len(d.Relations) != 1 || d.Relations[0].Type != "SEQUEL" {
			t.Fatalf("changed original authority or continuity: %+v", d)
		}
	}
	for _, want := range expectedClassicBatch {
		title := byTitle[want.title]
		if title.ID == "" || !title.EpisodeCountKnown || title.EpisodeCount != want.total || title.ReleaseYear != want.year {
			t.Fatalf("wrong public scope: %+v", title)
		}
		ids[want.key] = title.ID
		var d store.CatalogDetails
		get("/api/v1/anime/"+title.ID+"/details", &d)
		dates := 0
		if want.key == "naruto-shippuden" {
			dates = 3
		}
		if d.Provider != classicBatchProvider || len(d.Episodes) != 0 || len(d.ConfirmedEpisodeDates) != dates {
			t.Fatalf("wrong authority or inferred availability: %+v", d)
		}
		prev := ""
		for _, rel := range d.Relations {
			if rel.Type == "PREQUEL" {
				prev = rel.AnimeID
			}
		}
		if prev != ids[want.previous] {
			t.Fatalf("%s previous = %q, want %q", want.title, prev, ids[want.previous])
		}
	}
	var g store.Continuity
	get("/api/v1/anime/"+ids["C8806"]+"/continuity", &g)
	if len(g.Nodes) != 5 || len(g.Edges) != 4 {
		t.Fatalf("wrong original Sailor Moon graph: %+v", g)
	}
	if err := createSyntheticAccount(ctx, db, previewEmail, state.keys.First); err != nil {
		t.Fatal(err)
	}
	login, err := db.Login(ctx, previewEmail, state.keys.First)
	if err != nil {
		t.Fatal(err)
	}
	repo := db.Repository(login.Token)
	for key, progress := range map[string]int{"C10296": 219, "naruto-shippuden": 499} {
		if _, err := repo.Add(ctx, ids[key], "WATCHING", progress); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := repo.Library(ctx)
	if err != nil || len(entries) != 2 {
		t.Fatalf("could not track both exact titles: %v", err)
	}
	progress := make(map[string]int)
	for _, entry := range entries {
		progress[entry.AnimeID] = entry.EpisodesWatched
	}
	if progress[ids["C10296"]] != 219 || progress[ids["naruto-shippuden"]] != 499 {
		t.Fatalf("progress was combined: %+v", progress)
	}
	var effects int
	if err := admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM airing_schedule)+(SELECT count(*) FROM domain_events)+
		(SELECT count(*) FROM notifications)+(SELECT count(*) FROM release_email_jobs)`).Scan(&effects); err != nil || effects != 0 {
		t.Fatalf("created release side effects: %d %v", effects, err)
	}
}
