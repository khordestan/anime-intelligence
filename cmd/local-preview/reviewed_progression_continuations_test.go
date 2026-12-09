package main

import (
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

var expectedContinuationTotal = map[string]int{
	"Solo Leveling Season 2: Arise from the Shadow":                          13,
	"Shangri-La Frontier Season 2":                                           25,
	"BOFURI: I Don't Want to Get Hurt, so I'll Max Out My Defense. Season 2": 12,
	"The Rising of the Shield Hero Season 2":                                 13,
	"The Rising of the Shield Hero Season 3":                                 12,
	"One-Punch Man Season 2":                                                 12,
}

func TestPreviewContinuationSnapshotKeepsRegularSeasonTotals(t *testing.T) {
	now := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	s := progressionContinuationSnapshot(now)
	if len(s.Titles) != len(expectedContinuationTotal) || s.Validate(now) != nil {
		t.Fatal("invalid reviewed continuations")
	}
	for _, title := range s.Titles {
		want, ok := expectedContinuationTotal[title.Title]
		if !ok || title.EpisodeCount == nil || *title.EpisodeCount != want || title.PartNumber != 0 ||
			len(title.Episodes) != 0 || len(title.ConfirmedEpisodeDates) != 0 || title.Synopsis != "" ||
			len(title.Relations) != 1 || title.Relations[0].Type != "PREQUEL" {
			t.Fatalf("wrong scope for %s", title.Title)
		}
	}
}

func TestFreshPreviewContinuationsRespectExactAnchorsAndStyles(t *testing.T) {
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
	checkFailedImport := func() {
		t.Helper()
		if err := seedProgressionContinuations(ctx, admin, now); err == nil {
			t.Fatal("accepted a missing exact original or unknown lookalike")
		}
		var partial int
		if err := admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM data_sources WHERE provider_key=$1)+
			(SELECT count(*) FROM anime_external_ids WHERE provider=$1)`, progressionContinuationsProvider).Scan(&partial); err != nil || partial != 0 {
			t.Fatalf("failed continuation import left partial authority: %d %v", partial, err)
		}
	}
	checkFailedImport()
	if err := seedPreviewProgression(ctx, admin, curator, now); err != nil {
		t.Fatal(err)
	}
	const collision = "7fd2d3ff-cf90-4226-8173-561ab5ede697"
	if _, err := admin.Exec(ctx, "INSERT INTO anime(id,canonical_title) VALUES($1,'One Punch Man: Season 2')", collision); err != nil {
		t.Fatal(err)
	}
	checkFailedImport()
	if _, err := admin.Exec(ctx, "DELETE FROM anime WHERE id=$1", collision); err != nil {
		t.Fatal(err)
	}
	if err := seedProgressionContinuations(ctx, admin, now); err != nil {
		t.Fatal(err)
	}
	h := httpapi.NewLocalPreviewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db, 3000)
	get := func(path string, value any) {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), value) != nil {
			t.Fatalf("catalog request failed: %d %s", w.Code, w.Body)
		}
	}
	ids := map[string]string{}
	for _, edition := range previewProgression {
		var d store.CatalogDetails
		get("/api/v1/anime/"+edition.id+"/details", &d)
		if d.Provider != progressionProvider || d.SeasonNumber != 1 || d.Anime.ID != edition.id ||
			!d.Anime.EpisodeCountKnown || d.Anime.EpisodeCount != edition.total ||
			len(d.CuratedFeatures) != len(edition.styles) {
			t.Fatalf("original metadata or style attribution changed: %+v", d)
		}
		ids[edition.key] = edition.id
	}
	for _, edition := range progressionContinuations {
		id := previewTitleID(progressionContinuationsProvider, edition.key).String()
		var d store.CatalogDetails
		get("/api/v1/anime/"+id+"/details", &d)
		if d.Provider != progressionContinuationsProvider || d.SeasonNumber != edition.season || d.Anime.ID != id ||
			d.Anime.Title != edition.title || d.Anime.ReleaseYear != edition.year || !d.Anime.EpisodeCountKnown ||
			d.Anime.EpisodeCount != expectedContinuationTotal[edition.title] || len(d.Episodes) != 0 ||
			len(d.ConfirmedEpisodeDates) != 0 || len(d.CuratedFeatures) != 0 || d.Anime.Synopsis != "" {
			t.Fatalf("wrong continuation detail or inherited fact: %+v", d)
		}
		previous := ""
		for _, rel := range d.Relations {
			if rel.Type == "PREQUEL" {
				previous = rel.AnimeID
			}
		}
		if previous == "" || previous != ids[edition.prequel] {
			t.Fatalf("%s linked to %q instead of %q", edition.title, previous, ids[edition.prequel])
		}
		ids[edition.key] = id
	}
	var graph store.Continuity
	get("/api/v1/anime/"+ids["shield-hero-s1"]+"/continuity", &graph)
	if len(graph.Nodes) != 3 || len(graph.Edges) != 2 {
		t.Fatalf("wrong Shield Hero continuity: %+v", graph)
	}
	if err := createSyntheticAccount(ctx, db, previewEmail, state.keys.First); err != nil {
		t.Fatal(err)
	}
	login, err := db.Login(ctx, previewEmail, state.keys.First)
	if err != nil {
		t.Fatal(err)
	}
	repo := db.Repository(login.Token)
	for key, progress := range map[string]int{"solo-leveling-s1": 12, "solo-leveling-s2": 1} {
		if _, err := repo.Add(ctx, ids[key], "WATCHING", progress); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := repo.Library(ctx)
	if err != nil || len(entries) != 2 {
		t.Fatalf("expected separate tracker records: %v", err)
	}
	progress := map[string]int{}
	for _, entry := range entries {
		progress[entry.AnimeID] = entry.EpisodesWatched
	}
	if progress[ids["solo-leveling-s1"]] != 12 || progress[ids["solo-leveling-s2"]] != 1 {
		t.Fatal("original and sequel tracker progress combined")
	}
	var effects int
	if err := admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM airing_schedule)+(SELECT count(*) FROM domain_events)+
		(SELECT count(*) FROM notifications)+(SELECT count(*) FROM release_email_jobs)`).Scan(&effects); err != nil || effects != 0 {
		t.Fatalf("regular season counts caused release side effects: %d %v", effects, err)
	}
}
