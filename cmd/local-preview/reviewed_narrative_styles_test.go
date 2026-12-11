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
	"github.com/khordestan/anime-intelligence/internal/platform/postgres"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

// Verify published references and exact public and verified-owner filters.
// This is an evidence projection check, not a held-out ranking evaluation.
func TestFreshPreviewReviewedNarrativeStyles(t *testing.T) {
	if os.Getenv("LOCAL_PREVIEW_INTEGRATION") != "1" {
		t.Skip("requires disposable PostgreSQL 17 tools")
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
	if err := createSyntheticAccount(ctx, db, previewEmail, state.keys.First); err != nil {
		t.Fatal(err)
	}
	login, err := db.Login(ctx, previewEmail, state.keys.First)
	if err != nil {
		t.Fatal("could not authenticate the synthetic preview account")
	}

	h := httpapi.NewLocalPreviewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db, 3000)
	get := func(path, token string, status int, out any) {
		t.Helper()
		w := httptest.NewRecorder()
		q := httptest.NewRequest("GET", "/api/v1"+path, nil)
		if token != "" {
			q.Header.Set("Authorization", "Bearer "+token)
		}
		h.ServeHTTP(w, q)
		if w.Code != status || out != nil && json.Unmarshal(w.Body.Bytes(), out) != nil {
			t.Fatalf("unexpected public or authenticated response: %s (%d)", path, w.Code)
		}
	}
	const death = "10000000-0000-4000-8000-000000000003"
	const steins = "10000000-0000-4000-8000-000000000007"
	const titan = "10000000-0000-4000-8000-000000000002"
	geass := previewTitleID("offline-preview-reviewed-tv", "C12499").String()
	monster := previewTitleID("offline-preview-reviewed-broadcaster", "monster-original-tv").String()
	berserk := previewTitleID("offline-preview-reviewed-broadcaster", "berserk-original-tv").String()
	eminence := previewTitleID(eminencePreviewProvider, "season-1").String()
	for _, w := range []struct {
		id, source string
		keys       []string
	}{
		{death, "https://www.ntv.co.jp/english/pc/2011/03/death-note-1.html", []string{"protagonist.hidden_identity", "protagonist.morally_ambiguous"}},
		{steins, "https://kadokawa-animation.jp/lineup/steinsgate", []string{"narrative.conspiracy"}},
		{geass, "https://geass.jp/first/story_04.html", []string{"protagonist.hidden_identity"}},
		{monster, "https://www.ntv.co.jp/english/pc/2011/02/monster.html", []string{"narrative.mystery", "narrative.psychological"}},
		{berserk, "https://www.vap.co.jp/berserk/story.html", []string{"world.dark_fantasy"}},
		{overlordOriginalID, "https://overlord-anime.com/_season1/introduction.html", []string{"power.magic", "protagonist.overpowered", "world.dark_fantasy"}},
		{eminence, "https://shadow-garden.jp/1st/story/", []string{"power.magic", "protagonist.hidden_identity", "protagonist.overpowered"}},
		{titan, "https://www.shingeki.tv/season1/story/", []string{"theme.survival"}},
	} {
		var d store.CatalogDetails
		get("/anime/"+w.id+"/details", "", 200, &d)
		var keys []string
		for _, f := range d.CuratedFeatures {
			keys = append(keys, f.Key)
			if f.PublicReference != w.source {
				t.Fatal("the public review lost its exact source")
			}
		}
		slices.Sort(keys)
		if d.Anime.ID != w.id || !slices.Equal(keys, w.keys) || len(d.Episodes) > 0 {
			t.Fatalf("exact edition %s did not expose its reviewed styles: %v", w.id, keys)
		}
	}
	for _, id := range []string{
		previewTitleID(overlordPreviewProvider, "season-2").String(),
		previewTitleID(overlordPreviewProvider, "recap-undead-king").String(),
		previewTitleID(overlordPreviewProvider, "sacred-kingdom").String(),
		previewTitleID(eminencePreviewProvider, "season-2").String(),
		previewTitleID(eminencePreviewProvider, "lost-echoes").String(),
		previewTitleID(classicBatchProvider, "code-geass-r2").String(),
		previewTitleID("offline-preview-titan", "C16209").String(),
		previewTitleID("offline-preview-reviewed-broadcaster", "nana-original-tv").String(),
	} {
		var detail store.CatalogDetails
		get("/anime/"+id+"/details", "", 200, &detail)
		if len(detail.CuratedFeatures) != 0 {
			t.Fatal("the review leaked to a different TV edition")
		}
	}
	var found struct{ Items []store.Anime }
	get("/anime?genre=Thriller&style=Mystery-driven+story", "", 200, &found)
	if len(found.Items) != 1 || found.Items[0].ID != monster {
		t.Fatal("the public genre/style contrast should show only Monster")
	}
	get("/anime?genre=Sci-Fi&style=Hidden+identity", "", 200, &found)
	if len(found.Items) != 1 || found.Items[0].ID != geass {
		t.Fatal("the public genre/style contrast should show only the original Code Geass")
	}
	editionContrast := func(style, wanted, other string) {
		t.Helper()
		var result struct{ Items []store.Anime }
		get("/anime?style="+style+"&limit=100", "", 200, &result)
		has := func(id string) bool {
			return slices.ContainsFunc(result.Items, func(a store.Anime) bool { return a.ID == id })
		}
		if !has(wanted) || has(other) {
			t.Fatalf("public %s filter did not distinguish the original editions", style)
		}
	}
	editionContrast("Dark+fantasy", overlordOriginalID, eminence)
	editionContrast("Hidden+identity", eminence, overlordOriginalID)
	const discovery = "/recommendations/discovery?limit=50&featureKey=protagonist.hidden_identity"
	get(discovery, "", 401, nil)
	var recommendations postgres.DiscoveryPage
	get(discovery, login.Token, 200, &recommendations)
	var ids []string
	for _, row := range recommendations.Items {
		ids = append(ids, row.AnimeID)
		if row.MatchedFeature == nil || row.MatchedFeature.Key != "protagonist.hidden_identity" {
			t.Fatal("Discovery omitted the requested exact match reason")
		}
	}
	slices.Sort(ids)
	expected := []string{death, geass, eminence}
	slices.Sort(expected)
	if !slices.Equal(ids, expected) {
		t.Fatal("authenticated Discovery did not use the exact hidden-identity observations")
	}
	t.Log("fresh public details and style filters distinguish exact Overlord and Eminence Season 1; authenticated Discovery explains the hidden-identity match")
}
