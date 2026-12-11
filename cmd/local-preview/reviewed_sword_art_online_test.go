package main

import (
	"bytes"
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

func TestFreshPreviewReviewedSwordArtOnline(t *testing.T) {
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
	if err := seedPreviewCatalog(ctx, admin, curator, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	router := httpapi.NewLocalPreviewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db, 3000)
	call := func(method, path, token string, input, output any, status int) {
		t.Helper()
		value, err := json.Marshal(input)
		if err != nil {
			t.Fatal("could not encode fixture")
		}
		req := httptest.NewRequest(method, "/api/v1"+path, bytes.NewReader(value))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != status || output != nil && json.Unmarshal(w.Body.Bytes(), output) != nil {
			t.Fatalf("%s %s: got %d, want %d", method, path, w.Code, status)
		}
	}
	const p = "offline-preview-reviewed-sword-art-online"
	id := func(key string) string { return previewTitleID(p, key).String() }
	want := []struct {
		key, format, link, relation string
		year, total                 int
		season, part                int32
	}{
		{"original-tv", "TV", "aria", "ALTERNATIVE", 2012, 25, 1, 0},
		{"second-tv", "TV", "original-tv", "PREQUEL", 2014, 24, 2, 0},
		{"alicization", "TV", "second-tv", "PREQUEL", 2018, 24, 3, 1},
		{"war-of-underworld", "TV", "alicization", "PREQUEL", 2019, 23, 3, 2},
		{"extra-edition", "SPECIAL", "original-tv", "PARENT", 2013, 1, 0, 0},
		{"debriefing", "SPECIAL", "second-tv", "SUMMARY", 2014, 1, 0, 0},
		{"ordinal-scale", "MOVIE", "second-tv", "PARENT", 2017, 0, 0, 0},
		{"aria", "MOVIE", "original-tv", "ALTERNATIVE", 2021, 0, 0, 0},
		{"scherzo", "MOVIE", "aria", "PREQUEL", 2022, 0, 0, 0},
	}
	var matches struct{ Items []store.Anime }
	call("GET", "/anime?limit=100&cursor=start&q=Sword+Art+Online", "", nil, &matches, 200)
	if len(matches.Items) != 9 || !slices.ContainsFunc(matches.Items, func(a store.Anime) bool { return a.ID == id("original-tv") }) {
		t.Fatalf("catalog search did not return nine exact editions including the original: %+v", matches.Items)
	}
	var movies struct{ Items []store.Anime }
	call("GET", "/anime?mediaType=MOVIE&q=Sword+Art+Online", "", nil, &movies, 200)
	if len(movies.Items) != 3 {
		t.Fatalf("the movie filter did not isolate three theatrical editions: %d", len(movies.Items))
	}
	for _, tc := range want {
		var d store.CatalogDetails
		call("GET", "/anime/"+id(tc.key)+"/details", "", nil, &d, 200)
		if d.Provider != p || d.Anime.ID != id(tc.key) || d.Anime.MediaType != tc.format ||
			d.Anime.Status != "FINISHED" || d.Anime.ReleaseYear != tc.year ||
			d.Anime.EpisodeCount != tc.total || d.Anime.EpisodeCountKnown != (tc.total != 0) ||
			d.SeasonNumber != tc.season || d.PartNumber != tc.part || d.PremierePlan != nil ||
			len(d.Episodes)+len(d.ConfirmedEpisodeDates) != 0 ||
			!slices.ContainsFunc(d.Relations, func(r store.CatalogRelation) bool {
				return r.AnimeID == id(tc.link) && r.Type == tc.relation
			}) {
			t.Fatalf("incorrect exact evidence or relation for %s: %+v", tc.key, d)
		}
		wantStyles := 0
		if tc.key == "ordinal-scale" {
			wantStyles = 2
			for _, key := range []string{generalLeveling, insideLeveling} {
				if !slices.ContainsFunc(d.CuratedFeatures, func(f store.CuratedCatalogFeature) bool {
					return f.Key == key && f.PublicReference == ordinalScaleStyleReference
				}) {
					t.Fatalf("the exact movie lacks the public reference for %s", key)
				}
			}
		}
		if len(d.CuratedFeatures) != wantStyles {
			t.Fatalf("reviewed game evidence appeared on the wrong edition or with wrong scope: %s", tc.key)
		}
	}
	for _, tc := range []struct {
		root string
		keys []string
	}{
		{"original-tv", []string{"original-tv", "second-tv", "alicization", "war-of-underworld"}},
		{"aria", []string{"aria", "scherzo"}},
		{"ordinal-scale", []string{"ordinal-scale"}},
	} {
		var c store.Continuity
		call("GET", "/anime/"+id(tc.root)+"/continuity", "", nil, &c, 200)
		if c.RootID != id(tc.root) || len(c.Nodes) != len(tc.keys) || len(c.Edges) != len(tc.keys)-1 {
			t.Fatalf("%s: wrong sequence or an alternate entered the TV chain", tc.root)
		}
		for _, k := range tc.keys {
			if !slices.ContainsFunc(c.Nodes, func(n store.ContinuityNode) bool { return n.ID == id(k) }) {
				t.Fatalf("%s: missing %s", tc.root, k)
			}
		}
	}
	for i, owner := range []struct {
		email, password, key string
		total                int
	}{{previewEmail, state.keys.First, "alicization", 24}, {secondEmail, state.keys.Second, "war-of-underworld", 23}} {
		if err := createSyntheticAccount(ctx, db, owner.email, owner.password); err != nil {
			t.Fatal("could not prepare synthetic verified account")
		}
		login, err := db.Login(ctx, owner.email, owner.password)
		if err != nil {
			t.Fatal("could not sign in as synthetic account")
		}
		call("POST", "/tracker", login.Token, map[string]any{
			"animeId": id(owner.key), "watchStatus": "WATCHING", "episodesWatched": 1 + i,
		}, nil, 201)
		var library struct{ Items []store.Entry }
		call("GET", "/tracker", login.Token, nil, &library, 200)
		if len(library.Items) != 1 || library.Items[0].AnimeID != id(owner.key) ||
			library.Items[0].EpisodesWatched != 1+i || library.Items[0].TotalEpisodes != owner.total {
			t.Fatal("identities or local progress leaked between the Alicization runs")
		}
	}
	var work int
	if err := admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM airing_schedule) + (SELECT count(*) FROM domain_events)
	    + (SELECT count(*) FROM notifications) + (SELECT count(*) FROM release_email_jobs)
	    + (SELECT count(*) FROM release_push_subscriptions) + (SELECT count(*) FROM catalog_fetch_jobs)`).Scan(&work); err != nil || work != 0 {
		t.Fatal("the metadata-only preview created schedule, notification or provider work")
	}
}
