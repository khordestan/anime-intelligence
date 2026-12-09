package postgres_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"net/url"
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
	const bofuri = "66ac28af-3b0c-46c6-8193-cd21a24bcbd5"
	const shield = "7a99a543-b460-4fd0-abb6-763df31e76a9"
	const onePunch = "8baa0c8b-03b3-4f96-82d4-c08ed0259845"
	const leveling = "power.leveling_system"
	const outside = "power.leveling_outside_game"
	const inGame = "power.leveling_in_game"
	const overpowered = "protagonist.overpowered"
	type editorialTitle struct {
		id, external, name, premise string
		features                    []string
	}
	titles := []editorialTitle{
		{solo, "solo-leveling-s1", "Solo Leveling", "during dungeon hunts", []string{leveling, outside}},
		{frontier, "shangri-la-frontier-s1", "Shangri-La Frontier", "within that game", []string{inGame, leveling}},
		{bofuri, "bofuri-s1", "BOFURI: I Don't Want to Get Hurt, so I'll Max Out My Defense.", "stat points into defense", []string{inGame, leveling}},
		{shield, "shield-hero-s1", "The Rising of the Shield Hero", "gain levels and qualify for class upgrades", []string{outside, leveling}},
		{onePunch, "one-punch-man-s1", "One-Punch Man", "ahead of his opponents", []string{overpowered}},
	}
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
	// Only the disposable catalog uses these local season-one mappings.
	queueExec(t, owner, `INSERT INTO data_sources(provider_key,display_name,enabled,policy_url) VALUES($1,'Offline editorial sample',true,'https://example.test/local-sample')`, catalog.Provider)
	for _, title := range titles {
		queueExec(t, owner, `INSERT INTO anime(id,canonical_title) VALUES($1,$2) ON CONFLICT(id) DO NOTHING`, title.id, title.name)
		queueExec(t, owner, `INSERT INTO anime_external_ids(anime_id,provider,external_id) VALUES($1,$2,$3)`, title.id, catalog.Provider, title.external)
	}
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
	if result, err := curation.Apply(ctx, owner, features, now); err != nil || result.Inserted != 9 {
		t.Fatalf("feature import: %+v %v", result, err)
	}

	h := httpapi.NewPostgresRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db)
	for _, title := range titles {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/anime/"+title.id+"/details", nil))
		var detail store.CatalogDetails
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &detail) != nil || detail.Anime.ID != title.id || detail.Anime.Title != title.name || detail.SeasonNumber != 1 || !strings.Contains(detail.Anime.Synopsis, title.premise) {
			t.Fatalf("season details: %d %s", w.Code, w.Body)
		}
	}
	// Public browsing composes an actual reviewed style with other catalog filters.
	publicSearch := func(query string, want ...string) {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/anime?"+query, nil))
		var page struct{ Items []store.Anime }
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &page) != nil {
			t.Fatalf("public style search: %d %s", w.Code, w.Body)
		}
		var ids []string
		for _, anime := range page.Items {
			ids = append(ids, anime.ID)
		}
		slices.Sort(ids)
		if !slices.Equal(ids, want) {
			t.Fatalf("public style search %s: got %v, want %v", query, ids, want)
		}
	}
	publicSearch("style=leveling+outside+a+game", solo, shield)
	publicSearch("style=In-game+progression", frontier, bofuri)
	publicSearch("style=Leveling+system", solo, frontier, bofuri, shield)
	publicSearch("style=Overpowered+protagonist", onePunch)
	publicSearch("style=Leveling+system&q=solo&mediaType=TV", solo)
	publicSearch("style=Leveling+system&mediaType=MOVIE")
	publicSearch("style=Leveling+system&q=one-punch")
	facets := httptest.NewRecorder()
	h.ServeHTTP(facets, httptest.NewRequest("GET", "/api/v1/anime/facets?field=styles&prefix=Leveling", nil))
	var labelsPage store.CatalogFacetPage
	if facets.Code != 200 || json.Unmarshal(facets.Body.Bytes(), &labelsPage) != nil ||
		!slices.Equal(labelsPage.Items, []string{"Leveling outside a game", "Leveling system"}) {
		t.Fatalf("public style labels: %d %s", facets.Code, facets.Body)
	}
	firstPage := httptest.NewRecorder()
	h.ServeHTTP(firstPage, httptest.NewRequest("GET", "/api/v1/anime?style=Leveling+system&cursor=start&limit=1", nil))
	var first struct {
		Items      []store.Anime
		NextCursor string
	}
	if firstPage.Code != 200 || json.Unmarshal(firstPage.Body.Bytes(), &first) != nil ||
		len(first.Items) != 1 || first.Items[0].ID != bofuri || first.NextCursor == "" {
		t.Fatalf("public style cursor: %d %s", firstPage.Code, firstPage.Body)
	}
	publicSearch("style=Leveling+system&limit=1&cursor="+url.QueryEscape(first.NextCursor), frontier)
	for _, query := range []string{
		"style=Overpowered+protagonist&limit=1&cursor=" + url.QueryEscape(first.NextCursor),
		"style=Leveling+system&style=In-game+progression",
		"style=%00", "style=+" + strings.Repeat("x", 257),
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/anime?"+query, nil))
		if w.Code != 400 {
			t.Fatalf("invalid or mismatched style query: %d %s", w.Code, w.Body)
		}
	}
	// Probe the original pair and the contrast cases in comparison mode.
	for _, pair := range [][2]editorialTitle{{titles[0], titles[1]}, {titles[2], titles[3]}, {titles[4], titles[3]}} {
		w := httptest.NewRecorder()
		payload, err := json.Marshal(map[string][]string{"animeIds": {pair[0].id, pair[1].id}, "topics": {"curatedFeatures"}})
		if err != nil {
			t.Fatal(err)
		}
		h.ServeHTTP(w, httptest.NewRequest("POST", "/api/v1/analysis/catalog", bytes.NewReader(payload)))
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
		expected := map[string][]string{pair[0].id: pair[0].features, pair[1].id: pair[1].features}
		for _, item := range response.Items {
			want, ok := expected[item.AnimeID]
			if !ok || len(item.Evidence) != 1 || item.Evidence[0].Field != "curatedFeatures" {
				t.Fatalf("unexpected evidence: %+v", item)
			}
			var keys []string
			for _, f := range item.Evidence[0].CuratedFeatures {
				keys = append(keys, f.Key)
			}
			slices.Sort(keys)
			want = slices.Clone(want)
			slices.Sort(want)
			if !slices.Equal(keys, want) {
				t.Fatalf("unexpected features for %s: got %v want %v", item.AnimeID, keys, want)
			}
			delete(expected, item.AnimeID)
		}
	}
	// Exact questions use the same reviewed evidence, not merely a generic
	// leveling trait. A sibling has no reviewed style of its own.
	const sibling = "d1d2b823-a588-4b54-a907-47af09713442"
	queueExec(t, owner, `INSERT INTO anime(id,canonical_title) VALUES($1,'Solo Leveling: synthetic sibling')`, sibling)
	queueExec(t, owner, `INSERT INTO anime_relations(source_anime_id,target_anime_id,relation_type) VALUES($1,$2,'SEQUEL')`, solo, sibling)
	askStyle := func(question string, ids, requested []string, want map[string][]string) {
		t.Helper()
		w := httptest.NewRecorder()
		body, err := json.Marshal(map[string]any{"animeIds": ids, "question": question})
		if err != nil {
			t.Fatal(err)
		}
		h.ServeHTTP(w, httptest.NewRequest("POST", "/api/v1/analysis/catalog", bytes.NewReader(body)))
		var response struct {
			TopicMatched bool
			Items        []struct {
				AnimeID  string
				Evidence []struct {
					Field                    string
					Truncated                bool
					RequestedCuratedFeatures []struct{ Key, Name string }
					CuratedFeatures          []store.CuratedCatalogFeature
				}
			}
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &response) != nil || !response.TopicMatched || len(response.Items) != len(ids) {
			t.Fatalf("exact style question %q: %d %s", question, w.Code, w.Body)
		}
		for i, item := range response.Items {
			if item.AnimeID != ids[i] || len(item.Evidence) != 1 || item.Evidence[0].Field != "curatedFeatures" || item.Evidence[0].Truncated {
				t.Fatalf("exact title and topic for %q: %+v", question, item)
			}
			fact := item.Evidence[0]
			var got, requestedKeys []string
			for _, feature := range fact.CuratedFeatures {
				got = append(got, feature.Key)
			}
			for _, feature := range fact.RequestedCuratedFeatures {
				if feature.Name == "" {
					t.Fatalf("missing label: %+v", feature)
				}
				requestedKeys = append(requestedKeys, feature.Key)
			}
			slices.Sort(got)
			if !slices.Equal(got, want[item.AnimeID]) || !slices.Equal(requestedKeys, requested) {
				t.Fatalf("%q %s: reviewed %v requested %v", question, item.AnimeID, got, requestedKeys)
			}
		}
	}
	askStyle("Does this have in-game progression?", []string{solo, frontier}, []string{inGame}, map[string][]string{frontier: {inGame}})
	askStyle("لول‌آپش خارج از بازیه یا داخل بازی؟", []string{solo, frontier}, []string{outside, inGame}, map[string][]string{solo: {outside}, frontier: {inGame}})
	askStyle("سیستم لول‌آپ داره؟", []string{solo, onePunch}, []string{leveling}, map[string][]string{solo: {leveling}})
	askStyle("Does this have leveling outside a game?", []string{solo, sibling}, []string{outside}, map[string][]string{solo: {outside}})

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
		{outside, []string{solo, shield}},
		{inGame, []string{frontier, bofuri}},
		{leveling, []string{solo, frontier, bofuri, shield}},
		{overpowered, []string{onePunch}},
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
	// A real positive review below the generic twenty-feature display cap
	// still answers the exact question. A later withdrawal remains unknown.
	// Use PostgreSQL's clock for the new observations: a fast runner must
	// not accidentally test the deliberately excluded future evidence.
	queueExec(t, owner, `INSERT INTO anime_features(feature_key,display_name,category)
		SELECT 'a_synthetic.strong.'||n,'Synthetic strong '||n,'synthetic' FROM generate_series(1,21) n`)
	queueExec(t, owner, `INSERT INTO anime_feature_observations(anime_id,feature_id,value,confidence,source_kind,evidence,observed_at)
		SELECT $1,id,1,1,'CURATED','{"reference":"https://example.test/strong"}',now()
		FROM anime_features WHERE feature_key LIKE 'a_synthetic.strong.%'`, solo)
	unscoped, found, err := db.Repository("").CatalogDetails(ctx, solo)
	if err != nil || !found || !unscoped.CuratedFeaturesTruncated || slices.ContainsFunc(unscoped.CuratedFeatures, func(item store.CuratedCatalogFeature) bool { return item.Key == outside }) {
		t.Fatalf("the generic twenty-feature list must not include the exact style: %v %v", unscoped.CuratedFeatures, err)
	}
	askStyle("Does this have leveling outside a game?", []string{solo, sibling}, []string{outside}, map[string][]string{solo: {outside}})
	queueExec(t, owner, `INSERT INTO anime_feature_observations(anime_id,feature_id,value,confidence,source_kind,evidence,observed_at)
		SELECT $1,id,0,1,'CURATED','{"reference":"https://example.test/withdrawn"}',now()
		FROM anime_features WHERE feature_key=$2`, solo, outside)
	askStyle("Does this have leveling outside a game?", []string{solo}, []string{outside}, nil)
}
