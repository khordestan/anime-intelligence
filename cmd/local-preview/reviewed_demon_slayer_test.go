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

func TestFreshPreviewSeparatesDemonSlayerArcsAndFilm(t *testing.T) {
	if os.Getenv("LOCAL_PREVIEW_INTEGRATION") != "1" {
		t.Skip("set LOCAL_PREVIEW_INTEGRATION=1 with disposable PostgreSQL 17 tools")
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
	if err := seedPreviewCatalog(ctx, admin, curator, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	h := httpapi.NewLocalPreviewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db, 3000)
	get := func(path string, out any) {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1"+path, nil))
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), out) != nil {
			t.Fatalf("catalog request failed: %s %d", path, w.Code)
		}
	}
	var list struct{ Items []store.Anime }
	get("/anime?q=Demon+Slayer&limit=100", &list)
	if len(list.Items) != 6 {
		t.Fatalf("expected five Demon Slayer TV arcs and one theatrical film, got %d titles", len(list.Items))
	}
	const franchise = "Demon Slayer: Kimetsu no Yaiba"
	const provider = "offline-preview-reviewed-demon-slayer"
	wants := []struct {
		key, name, format string
		year, total       int
		edges             map[int]string
	}{
		{"tanjiro-unwavering-resolve", franchise, "TV", 2019, 26, map[int]string{1: "SEQUEL"}},
		{"mugen-train-tv", franchise + " Mugen Train Arc", "TV", 2021, 7, map[int]string{0: "PREQUEL", 2: "SEQUEL", 5: "ALTERNATIVE"}},
		{"entertainment-district", franchise + " Entertainment District Arc", "TV", 2021, 11, map[int]string{1: "PREQUEL", 3: "SEQUEL"}},
		{"swordsmith-village", franchise + " Swordsmith Village Arc", "TV", 2023, 11, map[int]string{2: "PREQUEL", 4: "SEQUEL"}},
		{"hashira-training", franchise + " Hashira Training Arc", "TV", 2024, 8, map[int]string{3: "PREQUEL"}},
		{"mugen-train-film", franchise + " - The Movie: Mugen Train", "MOVIE", 2020, 0, map[int]string{1: "ALTERNATIVE"}},
	}
	id := func(i int) string { return previewTitleID(provider, wants[i].key).String() }
	for i, want := range wants {
		if !slices.ContainsFunc(list.Items, func(a store.Anime) bool { return a.ID == id(i) && a.Title == want.name }) {
			t.Fatalf("missing exact installment %s", want.name)
		}
		var d store.CatalogDetails
		get("/anime/"+id(i)+"/details", &d)
		if d.Provider != provider || d.Anime.MediaType != want.format || d.Anime.ReleaseYear != want.year || d.Anime.Status != "FINISHED" ||
			d.Anime.EpisodeCountKnown != (want.format == "TV") || d.Anime.EpisodeCount != want.total ||
			d.SeasonNumber != 0 || !slices.Equal(d.Genres, []string{"Action", "Fantasy"}) || len(d.Episodes) != 0 || len(d.ConfirmedEpisodeDates) != 0 || len(d.Relations) != len(want.edges) {
			t.Fatalf("wrong scope, evidence or relation count for %s: %+v", want.name, d)
		}
		for j, relation := range want.edges {
			if !slices.ContainsFunc(d.Relations, func(r store.CatalogRelation) bool { return r.AnimeID == id(j) && r.Type == relation }) {
				t.Fatalf("missing %s connection from %s to %s", relation, want.name, wants[j].name)
			}
		}
	}
	for _, match := range []struct {
		format string
		i      int
	}{{"MOVIE", 5}, {"TV", 1}} {
		get("/anime?q=Mugen+Train&genre=Action&mediaType="+match.format+"&limit=100", &list)
		if len(list.Items) != 1 || list.Items[0].ID != id(match.i) {
			t.Fatalf("Action and %s did not select the exact Mugen Train edition", match.format)
		}
	}
	get("/anime?q=Demon+Slayer&confirmedRelease=true", &list)
	if len(list.Items) != 0 {
		t.Fatal("offline catalog claims appeared as timed release availability")
	}
	if err := createSyntheticAccount(ctx, db, previewEmail, state.keys.First); err != nil {
		t.Fatal(err)
	}
	login, err := db.Login(ctx, previewEmail, state.keys.First)
	if err != nil {
		t.Fatal(err)
	}
	repo := db.Repository(login.Token)
	for _, tc := range []struct {
		i        int
		status   string
		progress int
	}{{1, "WATCHING", 7}, {2, "WATCHING", 2}, {5, "COMPLETED", 0}} {
		if _, err := repo.Add(ctx, id(tc.i), tc.status, tc.progress); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := repo.Library(ctx)
	if err != nil || len(entries) != 3 {
		t.Fatalf("could not track both arcs and the separate movie: %v", err)
	}
	for _, tc := range []struct{ i, n int }{{1, 7}, {2, 2}, {5, 0}} {
		if !slices.ContainsFunc(entries, func(e store.Entry) bool { return e.AnimeID == id(tc.i) && e.EpisodesWatched == tc.n }) {
			t.Fatalf("wrong progress for %s", wants[tc.i].name)
		}
	}
	var effects int
	if err := admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM airing_schedule)+(SELECT count(*) FROM domain_events)+
  (SELECT count(*) FROM notifications)+(SELECT count(*) FROM release_email_jobs)`).Scan(&effects); err != nil || effects != 0 {
		t.Fatalf("offline arc metadata generated release effects: %d %v", effects, err)
	}
}
