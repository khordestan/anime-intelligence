package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

func TestFreshPreviewReviewsOnlyExactContinuationStyles(t *testing.T) {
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
	get := func(path string, value any) {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), value) != nil {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body)
		}
	}
	label := map[string]string{
		"power.leveling_in_game":      "In-game progression",
		"power.leveling_outside_game": "Leveling outside a game",
	}
	for _, tc := range []struct {
		key, query, expected, opposite string
		season                         int32
	}{
		{"solo-leveling-s2", "Solo Leveling", "power.leveling_outside_game", "power.leveling_in_game", 2},
		{"shangri-la-frontier-s2", "Shangri-La Frontier", "power.leveling_in_game", "power.leveling_outside_game", 2},
		{"shangri-la-frontier-s3", "Shangri-La Frontier", "", "power.leveling_in_game", 3},
		{"bofuri-s2", "BOFURI", "power.leveling_in_game", "power.leveling_outside_game", 2},
		{"shield-hero-s2", "Rising of the Shield Hero", "power.leveling_outside_game", "power.leveling_in_game", 2},
		{"shield-hero-s3", "Rising of the Shield Hero", "", "power.leveling_outside_game", 3},
	} {
		id := previewTitleID("offline-preview-progression-continuations", tc.key).String()
		var d store.CatalogDetails
		get("/api/v1/anime/"+id+"/details", &d)
		if d.SeasonNumber != tc.season {
			t.Fatalf("%s: wrong season %d", tc.key, d.SeasonNumber)
		}
		var keys []string
		for _, f := range d.CuratedFeatures {
			keys = append(keys, f.Key)
			if tc.key == "bofuri-s2" && f.PublicReference != "https://bofuri.jp/story/episode.html" ||
				tc.key == "shield-hero-s2" && f.PublicReference != "https://shieldhero-anime.jp/2nd/" {
				t.Errorf("%s: wrong exact public style source %q", tc.key, f.PublicReference)
			}
		}
		slices.Sort(keys)
		var want []string
		if tc.expected != "" {
			want = []string{tc.expected, "power.leveling_system"}
			slices.Sort(want)
		}
		if !slices.Equal(keys, want) {
			t.Errorf("%s: style keys %v, want %v", tc.key, keys, want)
		}
		for _, style := range []string{tc.expected, tc.opposite} {
			if style == "" {
				continue
			}
			var response struct{ Items []store.Anime }
			get("/api/v1/anime?q="+url.QueryEscape(tc.query)+"&style="+url.QueryEscape(label[style]), &response)
			got := slices.ContainsFunc(response.Items, func(a store.Anime) bool { return a.ID == id })
			if got != (style == tc.expected) {
				t.Errorf("%s: membership in %s = %v", tc.key, style, got)
			}
		}
	}
	// These are two controlled intent judgments, not representative ranking
	// metrics. No history or ratings other than a synthetic tracked original.
	for _, tc := range []struct {
		email, password, feature, original, sequel, other string
	}{
		{previewEmail, state.keys.First, "power.leveling_outside_game", "10000000-0000-4000-8000-000000000001", "solo-leveling-s2", "shangri-la-frontier-s2"},
		{secondEmail, state.keys.Second, "power.leveling_in_game", "47a42743-31f7-461d-bcc5-9b0af6cc8d56", "shangri-la-frontier-s2", "solo-leveling-s2"},
	} {
		if err := createSyntheticAccount(ctx, db, tc.email, tc.password); err != nil {
			t.Fatal(err)
		}
		login, err := db.Login(ctx, tc.email, tc.password)
		if err != nil {
			t.Fatal(err)
		}
		repo := db.Repository(login.Token)
		if _, err := repo.Add(ctx, tc.original, "COMPLETED", 0); err != nil {
			t.Fatal(err)
		}
		weight := 1.0
		if found, err := repo.SetFeaturePreference(ctx, tc.feature, &weight); err != nil || !found {
			t.Fatalf("preference not saved: %v", err)
		}
		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/v1/recommendations?limit=20", nil)
		req.Header.Set("Authorization", "Bearer "+login.Token)
		h.ServeHTTP(w, req)
		var matches struct{ Items []struct{ AnimeID string } }
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &matches) != nil {
			t.Fatalf("Personal Match: %d", w.Code)
		}
		var ids []string
		for _, match := range matches.Items {
			ids = append(ids, match.AnimeID)
		}
		want := previewTitleID("offline-preview-progression-continuations", tc.sequel).String()
		other := previewTitleID("offline-preview-progression-continuations", tc.other).String()
		if !slices.Contains(ids, want) || slices.Contains(ids, other) || slices.Contains(ids, tc.original) {
			t.Errorf("%s: wrong sequel or tracked-original judgment: %v", tc.feature, ids)
		}
	}
}
