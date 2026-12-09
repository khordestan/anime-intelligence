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
	"strconv"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/modules/intelligence"
	"github.com/khordestan/anime-intelligence/internal/platform/postgres"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

// Score the frozen public-editorial judgments against today's preview
// evidence and cross-check the actual verified-owner Discovery path. No labels are
// imported into the catalog or supplied to ranking.
func TestFreshPreviewDiscoveryPublishedEvidenceGaps(t *testing.T) {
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

	type edition struct{ id, provider, key string }
	exact := map[string]edition{
		"one-punch-man-s1":  {"10000000-0000-4000-8000-000000000006", progressionProvider, "one-punch-man-s1"},
		"one-punch-man-s2":  {previewTitleID(progressionContinuationsProvider, "one-punch-man-s2").String(), progressionContinuationsProvider, "one-punch-man-s2"},
		"mashle-s1":         {"33100000-0000-4000-8000-000000000002", "editorial-setting-s1", "mashle-s1"},
		"mob-psycho-100-s1": {previewTitleID(reviewedTVProvider, "C15838").String(), reviewedTVProvider, "C15838"},
		"little-witch-tv":   {"33100000-0000-4000-8000-000000000003", "editorial-setting-s1", "little-witch-tv"},
		"wistoria-s1":       {"33100000-0000-4000-8000-000000000001", "editorial-setting-s1", "wistoria-s1"},
		"danmachi-s1":       {"33100000-0000-4000-8000-000000000004", "editorial-setting-s1", "danmachi-s1"},
		"delicious-s1":      {"33100000-0000-4000-8000-000000000005", "editorial-setting-s1", "delicious-s1"},
		"frieren-s1":        {previewTitleID(frierenPreviewProvider, "frieren-s1").String(), frierenPreviewProvider, "frieren-s1"},
	}
	data, err := os.ReadFile("cmd/evaluate-discovery/testdata/publisher-catalog-gaps.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture intelligence.DiscoveryEvaluationSuite
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	h := httpapi.NewLocalPreviewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db, 3000)
	get := func(path, token string, status int, out any) {
		t.Helper()
		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/v1"+path, nil)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		h.ServeHTTP(w, req)
		if w.Code != status || out != nil && json.Unmarshal(w.Body.Bytes(), out) != nil {
			t.Fatalf("GET %s: unexpected response status or shape %d", path, w.Code)
		}
	}
	features := make(map[string][]string, len(exact))
	for key, e := range exact {
		var d store.CatalogDetails
		get("/anime/"+e.id+"/details", "", 200, &d)
		if d.Anime.ID != e.id || d.CuratedFeaturesTruncated || !slices.ContainsFunc(d.ExternalIDs, func(id store.CatalogExternalID) bool {
			return id.Provider == e.provider && id.ExternalID == e.key
		}) {
			t.Fatalf("the judged work %s does not identify the expected exact preview edition", key)
		}
		for _, f := range d.CuratedFeatures {
			features[key] = append(features[key], f.Key)
		}
		slices.Sort(features[key])
	}

	for i := range fixture.Cases {
		c := &fixture.Cases[i]
		query := url.Values{"limit": {"50"}, "featureKey": {c.Feature}}
		const discovery = "/recommendations/discovery?"
		get(discovery+query.Encode(), "", 401, nil)
		seen := map[string]bool{}
		for pageNo := 0; ; pageNo++ {
			if pageNo == 10 {
				t.Fatal("too many pages in the bounded preview catalog")
			}
			var page postgres.DiscoveryPage
			get(discovery+query.Encode(), login.Token, 200, &page)
			for _, item := range page.Items {
				if seen[item.AnimeID] {
					t.Fatal("filtered Discovery repeated an identity across pages")
				}
				seen[item.AnimeID] = true
			}
			if page.NextCursor == nil {
				break
			}
			query.Set("after", page.NextCursor.AnimeID)
			query.Set("afterCount", strconv.Itoa(page.NextCursor.EvidenceCount))
			query.Set("afterFeature", c.Feature)
		}
		for j := range c.Candidates {
			candidate := &c.Candidates[j]
			e, ok := exact[candidate.ID]
			if !ok {
				t.Fatalf("the judged work %s has no exact preview mapping", candidate.ID)
			}
			// Keep the published baseline immutable; score fresh evidence
			// separately against the same independently frozen judgments.
			candidate.Features = features[candidate.ID]
			if seen[e.id] != slices.Contains(candidate.Features, c.Feature) {
				t.Fatalf("real Discovery disagrees with the projected evidence gate for %s/%s", c.ID, candidate.ID)
			}
		}
	}
	report, err := intelligence.EvaluateDiscovery(fixture, 5)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range report.Cases {
		t.Logf("%s: catalog recall %.2f; %d/%d relevant eligible", c.ID, c.Coverage.Recall,
			c.CatalogCoverage.RelevantCoverageEligible, c.CatalogCoverage.Relevant)
	}
}
