package postgres_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
	"github.com/khordestan/anime-intelligence/internal/platform/catalogsync"
	"github.com/khordestan/anime-intelligence/internal/platform/curation"
	"github.com/khordestan/anime-intelligence/internal/platform/postgres"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

func TestReviewedSeasonOneProgression(t *testing.T) {
	db, owner, _, _ := testDB(t)
	ctx := context.Background()
	const dir = "../../../docs/evidence/progression/"
	const solo = "10000000-0000-4000-8000-000000000001"
	const frontier = "47a42743-31f7-461d-bcc5-9b0af6cc8d56"
	now := time.Now().UTC()
	catalogFile, err := os.Open(dir + "catalog.json")
	if err != nil {
		t.Fatal(err)
	}
	defer catalogFile.Close()
	catalog, err := feed.Decode(catalogFile, now)
	if err != nil {
		t.Fatal(err)
	}
	// Only the disposable catalog uses this local source and second title ID.
	queueExec(t, owner, `INSERT INTO data_sources(provider_key,display_name,enabled,policy_url) VALUES($1,'Offline editorial sample',true,'https://example.test/local-sample')`, catalog.Provider)
	queueExec(t, owner, `INSERT INTO anime(id,canonical_title) VALUES($1,'Shangri-La Frontier')`, frontier)
	queueExec(t, owner, `INSERT INTO anime_external_ids(anime_id,provider,external_id) VALUES($1,$3,'solo-leveling-s1'),($2,$3,'shangri-la-frontier-s1')`, solo, frontier, catalog.Provider)
	if _, err := catalogsync.Import(ctx, owner, catalog, now); err != nil {
		t.Fatal(err)
	}
	featureFile, err := os.Open(dir + "features.json")
	if err != nil {
		t.Fatal(err)
	}
	defer featureFile.Close()
	features, err := curation.Decode(featureFile, now)
	if err != nil {
		t.Fatal(err)
	}
	if result, err := curation.Apply(ctx, owner, features, now); err != nil || result.Inserted != 4 {
		t.Fatalf("feature import: %+v %v", result, err)
	}

	h := httpapi.NewPostgresRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db)
	for _, title := range []struct{ id, name, context string }{{solo, "Solo Leveling", "during dungeon hunts"}, {frontier, "Shangri-La Frontier", "within that game"}} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/anime/"+title.id+"/details", nil))
		var detail store.CatalogDetails
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &detail) != nil || detail.Anime.ID != title.id || detail.Anime.Title != title.name || detail.SeasonNumber != 1 || !strings.Contains(detail.Anime.Synopsis, title.context) {
			t.Fatalf("season details: %d %s", w.Code, w.Body)
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/api/v1/analysis/catalog", strings.NewReader(`{"animeIds":["`+solo+`","`+frontier+`"],"topics":["curatedFeatures"]}`)))
	var response struct {
		Items []struct {
			AnimeID  string
			Evidence []struct {
				Field           string
				CuratedFeatures []store.CuratedCatalogFeature
			}
		}
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &response) != nil || len(response.Items) != 2 {
		t.Fatalf("comparison: %d %s", w.Code, w.Body)
	}
	contextKey := map[string]string{solo: "power.leveling_outside_game", frontier: "power.leveling_in_game"}
	for _, item := range response.Items {
		key, ok := contextKey[item.AnimeID]
		if !ok || len(item.Evidence) != 1 || item.Evidence[0].Field != "curatedFeatures" {
			t.Fatalf("unexpected evidence: %+v", item)
		}
		var keys []string
		for _, f := range item.Evidence[0].CuratedFeatures {
			keys = append(keys, f.Key)
		}
		if len(keys) != 2 || !slices.Contains(keys, "power.leveling_system") || !slices.Contains(keys, key) {
			t.Fatalf("unexpected features: %v", keys)
		}
		delete(contextKey, item.AnimeID)
	}
	session, err := db.Register(ctx, "progression-filter@example.test", "synthetic-progression-password")
	if err != nil {
		t.Fatal(err)
	}
	verifyAccount(t, db, session.Token)
	// Discovery populates its filter dropdown from the verified owner's preferences endpoint.
	req := httptest.NewRequest("GET", "/api/v1/preferences", nil)
	req.Header.Set("Authorization", "Bearer "+session.Token)
	options := httptest.NewRecorder()
	h.ServeHTTP(options, req)
	var preferences struct{ Items []postgres.FeaturePreference }
	if options.Code != 200 || json.Unmarshal(options.Body.Bytes(), &preferences) != nil {
		t.Fatalf("filter options: %d %s", options.Code, options.Body)
	}
	labels := map[string]string{}
	for _, p := range preferences.Items {
		labels[p.Key] = p.Name
	}
	if labels["power.leveling_outside_game"] != "Leveling outside a game" || labels["power.leveling_in_game"] != "In-game progression" || labels["power.leveling_system"] != "Leveling system" {
		t.Fatalf("missing progression filter options: %v", labels)
	}
	for _, filter := range []struct {
		key string
		ids []string
	}{
		{"power.leveling_outside_game", []string{solo}},
		{"power.leveling_in_game", []string{frontier}},
		{"power.leveling_system", []string{solo, frontier}},
	} {
		req := httptest.NewRequest("GET", "/api/v1/recommendations/discovery?featureKey="+filter.key, nil)
		req.Header.Set("Authorization", "Bearer "+session.Token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		var page postgres.DiscoveryPage
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &page) != nil || page.NextCursor != nil {
			t.Fatalf("discovery %s: %d %s", filter.key, w.Code, w.Body)
		}
		var ids []string
		for _, item := range page.Items {
			ids = append(ids, item.AnimeID)
		}
		slices.Sort(ids)
		if !slices.Equal(ids, filter.ids) {
			t.Fatalf("discovery %s: got %v, want %v", filter.key, ids, filter.ids)
		}
	}
}
