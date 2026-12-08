package postgres_test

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
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
	"github.com/khordestan/anime-intelligence/internal/platform/catalogsync"
	"github.com/khordestan/anime-intelligence/internal/platform/curation"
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
	if result, err := curation.Apply(ctx, owner, features, now); err != nil || result.Inserted != 2 {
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
	want := map[string]bool{solo: true, frontier: true}
	for _, item := range response.Items {
		if !want[item.AnimeID] || len(item.Evidence) != 1 || item.Evidence[0].Field != "curatedFeatures" || len(item.Evidence[0].CuratedFeatures) != 1 || item.Evidence[0].CuratedFeatures[0].Key != "power.leveling_system" {
			t.Fatalf("unexpected evidence: %+v", item)
		}
		delete(want, item.AnimeID)
	}
}
