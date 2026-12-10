package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"testing"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/platform/postgres"
)

// Match explanation is separate from the four ranked featured labels.
// Run the entry point with a restricted runtime and two synthetic owners.
func TestFreshPreviewDiscoveryExplainsFilteredMatch(t *testing.T) {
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
	if err := createSyntheticAccount(ctx, db, previewEmail, state.keys.First); err != nil {
		t.Fatal(err)
	}
	if err := createSyntheticAccount(ctx, db, secondEmail, state.keys.Second); err != nil {
		t.Fatal(err)
	}
	first, err := db.Login(ctx, previewEmail, state.keys.First)
	if err != nil {
		t.Fatal("could not authenticate the first synthetic owner")
	}
	second, err := db.Login(ctx, secondEmail, state.keys.Second)
	if err != nil {
		t.Fatal("could not authenticate the second synthetic owner")
	}
	const (
		dense  = "f0100000-0000-4000-8000-000000000001"
		sparse = "f0100000-0000-4000-8000-000000000002"
		anchor = "f0100000-0000-4000-8000-000000000003"
		key    = "synthetic.filtered_match"
	)
	if _, err := admin.Exec(ctx, `INSERT INTO anime(id,canonical_title)
		VALUES($1,'Synthetic dense match'),($2,'Synthetic second match'),($3,'Synthetic library anchor')`, dense, sparse, anchor); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, `INSERT INTO anime_features(feature_key,display_name,category)
		VALUES('synthetic.featured_a','First featured','SYNTHETIC'),
		      ('synthetic.featured_b','Second featured','SYNTHETIC'),
		      ('synthetic.featured_c','Third featured','SYNTHETIC'),
		      ('synthetic.featured_d','Fourth featured','SYNTHETIC'),
		      ('synthetic.filtered_match','Separate filtered match','SYNTHETIC')`); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, `INSERT INTO anime_feature_observations
		(anime_id,feature_id,value,confidence,source_kind,evidence,scope,spoiler_level)
		SELECT $1::uuid,id,1,1,'CURATED','{"reference":"https://example.test/featured"}','SERIES','NONE'
		FROM anime_features WHERE feature_key LIKE 'synthetic.featured_%'`, dense); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, `INSERT INTO anime_feature_observations
		(anime_id,feature_id,value,confidence,source_kind,evidence,scope,spoiler_level)
		SELECT v.anime_id,f.id,0.5,0.9,'CURATED','{"reference":"https://example.test/filter"}','SERIES','NONE'
		FROM (VALUES($1::uuid),($2::uuid),($3::uuid)) v(anime_id)
		CROSS JOIN anime_features f WHERE f.feature_key=$4`, dense, sparse, anchor, key); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Repository(first.Token).Add(ctx, anchor, "PLANNING", 0); err != nil {
		t.Fatal(err)
	}

	router := httpapi.NewLocalPreviewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db, 3000)
	type item struct {
		postgres.DiscoveryTitle
		Matched *postgres.DiscoveryFeature `json:"matchedFeature"`
	}
	type page struct {
		Items      []item
		NextCursor *postgres.DiscoveryCursor
	}
	get := func(token, query string, status int) page {
		t.Helper()
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/recommendations/discovery?"+query, nil)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		router.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("unexpected Discovery status for %s: %d", query, w.Code)
		}
		var page page
		if status == http.StatusOK && json.Unmarshal(w.Body.Bytes(), &page) != nil {
			t.Fatal("unexpected Discovery response")
		}
		return page
	}
	feature := postgres.DiscoveryFeature{Key: key, Name: "Separate filtered match"}
	assertMatch := func(v item) {
		t.Helper()
		if v.Matched == nil || *v.Matched != feature {
			t.Error("selected positive evidence lost its exact key/name")
		}
	}
	get("", "featureKey="+key, http.StatusUnauthorized)
	firstPage := get(first.Token, "limit=1&featureKey="+key, http.StatusOK)
	if len(firstPage.Items) != 1 || firstPage.Items[0].AnimeID != dense || firstPage.Items[0].EvidenceCount != 5 ||
		len(firstPage.Items[0].FeaturedEvidence) != 4 ||
		slices.Contains(firstPage.Items[0].FeaturedEvidence, feature) || firstPage.NextCursor == nil ||
		firstPage.NextCursor.FeatureKey != key || firstPage.NextCursor.EvidenceCount != 5 {
		t.Fatal("filter changed coverage, ranking, or featured labels")
	}
	assertMatch(firstPage.Items[0])
	query := "limit=1&featureKey=" + key + "&after=" + dense + "&afterCount=5&afterFeature=" + key
	next := get(first.Token, query, http.StatusOK)
	if len(next.Items) != 1 || next.Items[0].AnimeID != sparse || next.NextCursor != nil {
		t.Fatal("filter cursor did not preserve the exact next edition")
	}
	assertMatch(next.Items[0])
	normal := get(first.Token, "limit=1", http.StatusOK)
	if len(normal.Items) != 1 || normal.Items[0].AnimeID != dense || normal.Items[0].Matched != nil {
		t.Fatal("unfiltered titles contain a manufactured match")
	}
	if unknown := get(first.Token, "featureKey=synthetic.unknown", http.StatusOK); len(unknown.Items) != 0 {
		t.Fatal("an unsupported feature returned a title")
	}
	for i, tkn := range []string{first.Token, second.Token} {
		got := get(tkn, "limit=1&unfamiliar=true&featureKey="+key, http.StatusOK)
		if len(got.Items) != 1 || got.Items[0].AnimeID != dense || got.Items[0].UnfamiliarCount != 4+i ||
			slices.Contains(got.Items[0].FeaturedEvidence, feature) || got.Items[0].FeaturedEvidence[0].Key != "synthetic.featured_a" {
			t.Fatal("matched explanation changed unfamiliar ranking or crossed owners")
		}
		assertMatch(got.Items[0])
	}
	if _, err := admin.Exec(ctx, `INSERT INTO anime_feature_observations
		(anime_id,feature_id,value,confidence,source_kind,evidence,scope,spoiler_level)
		SELECT $1::uuid,id,0,1,'CURATED','{"reference":"https://example.test/withdrawn"}','SERIES','NONE'
		FROM anime_features WHERE feature_key=$2`, dense, key); err != nil {
		t.Fatal(err)
	}
	withdrawn := get(first.Token, "featureKey="+key, http.StatusOK)
	if len(withdrawn.Items) != 1 || withdrawn.Items[0].AnimeID != sparse {
		t.Fatal("withdrawn feature served a stale title or match reason")
	}
	assertMatch(withdrawn.Items[0])
}
