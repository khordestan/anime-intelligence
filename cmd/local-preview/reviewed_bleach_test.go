package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

func TestFreshPreviewBleachClassicAndContinuationAreDistinct(t *testing.T) {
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
	defer state.close()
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
	if err := seedBleachContinuation(ctx, admin, now); err == nil {
		t.Fatal("accepted missing exact classic authority")
	}
	if err := seedReviewedTV(ctx, admin, now); err != nil {
		t.Fatal(err)
	}
	var classic string
	if err := admin.QueryRow(ctx, `SELECT anime_id::text FROM anime_external_ids WHERE provider=$1 AND external_id='C10997'`, reviewedTVProvider).Scan(&classic); err != nil {
		t.Fatal(err)
	}
	const lookalike = "32b16230-eed7-4e31-b276-6983ec18b65c"
	exec("INSERT INTO anime(id,canonical_title) VALUES($1,'Bleach Thousand Year Blood War')", lookalike)
	if err := seedBleachContinuation(ctx, admin, now); err == nil {
		t.Fatal("accepted an unmapped lookalike")
	}
	var partial int
	if err := admin.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM data_sources WHERE provider_key=$1)+
		(SELECT count(*) FROM anime_external_ids WHERE provider=$1)`, bleachPreviewProvider).Scan(&partial); err != nil || partial != 0 {
		t.Fatalf("rejected import left partial authority: %d %v", partial, err)
	}
	exec("DELETE FROM anime WHERE id=$1", lookalike)
	if err := seedBleachContinuation(ctx, admin, now); err != nil {
		t.Fatal(err)
	}

	h := httpapi.NewLocalPreviewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db, 3000)
	call := func(method, path, token, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w
	}
	read := func(path string, result any) {
		t.Helper()
		w := call("GET", path, "", "")
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), result) != nil {
			t.Fatalf("catalog request failed: %d %s", w.Code, w.Body)
		}
	}
	var search struct{ Items []store.Anime }
	read("/api/v1/anime?q=Bleach", &search)
	if len(search.Items) != 2 {
		t.Fatalf("expected exactly two televised identities, got %+v", search.Items)
	}
	var sequel string
	for _, item := range search.Items {
		switch {
		case item.ID == classic && item.Title == "Bleach" && item.EpisodeCountKnown && item.EpisodeCount == 366:
		case item.ID != classic && item.Title == bleachWarTitle && item.EpisodeCountKnown && item.EpisodeCount == 50:
			sequel = item.ID
		default:
			t.Fatalf("ambiguous classic or sequel: %+v", item)
		}
	}
	if sequel == "" {
		t.Fatal("no sequel result")
	}
	read("/api/v1/anime?q=Bleach+TYBW", &search)
	if len(search.Items) != 1 || search.Items[0].ID != sequel {
		t.Fatal("TYBW alias did not preserve the exact identity")
	}

	for _, expected := range []struct {
		id, provider, related, relation string
		year, count                     int
	}{
		{classic, reviewedTVProvider, sequel, "SEQUEL", 2004, 366},
		{sequel, bleachPreviewProvider, classic, "PREQUEL", 2022, 50},
	} {
		var d store.CatalogDetails
		read("/api/v1/anime/"+expected.id+"/details", &d)
		if d.Provider != expected.provider || d.Anime.ID != expected.id || d.Anime.ReleaseYear != expected.year ||
			d.Anime.EpisodeCount != expected.count || !d.Anime.EpisodeCountKnown ||
			len(d.Relations) != 1 || d.Relations[0].AnimeID != expected.related || d.Relations[0].Type != expected.relation ||
			len(d.ConfirmedEpisodeDates) != 3 || len(d.Episodes) != 0 {
			t.Fatalf("wrong scope, relation, or invented release evidence: %+v", d)
		}
	}
	var g store.Continuity
	read("/api/v1/anime/"+classic+"/continuity", &g)
	if g.RootID != classic || len(g.Nodes) != 2 || len(g.Edges) != 1 || g.Edges[0].FromID != classic || g.Edges[0].ToID != sequel {
		t.Fatalf("not an exact two-record chronology: %+v", g)
	}
	if err := createSyntheticAccount(ctx, db, previewEmail, state.keys.First); err != nil {
		t.Fatal(err)
	}
	login, err := db.Login(ctx, previewEmail, state.keys.First)
	if err != nil {
		t.Fatal(err)
	}
	repo := db.Repository(login.Token)
	for _, e := range []struct {
		id   string
		last int
	}{{classic, 365}, {sequel, 49}} {
		if _, err := repo.Add(ctx, e.id, "WATCHING", e.last); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := repo.Library(ctx)
	if err != nil || len(entries) != 2 {
		t.Fatalf("watch scopes were combined: %v", err)
	}
	progress := make(map[string]int)
	for _, e := range entries {
		progress[e.AnimeID] = e.EpisodesWatched
	}
	if progress[classic] != 365 || progress[sequel] != 49 {
		t.Fatalf("watch scopes were combined: %v", progress)
	}

	if err := admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM airing_schedule)+(SELECT count(*) FROM domain_events)+
		(SELECT count(*) FROM notifications)+(SELECT count(*) FROM release_email_jobs)`).Scan(&partial); err != nil || partial != 0 {
		t.Fatalf("offline release side effects: %d %v", partial, err)
	}
}
