package catalog

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

type labelEditionCatalog struct{ store.Repository }

func (labelEditionCatalog) CatalogDetails(_ context.Context, id string) (store.CatalogDetails, bool, error) {
	observed := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	return store.CatalogDetails{
		Anime: store.Anime{ID: id, Title: "Synthetic Tales", MediaType: "TV"},
		Relations: []store.CatalogRelation{{AnimeID: "10000000-0000-4000-8000-000000000022",
			Title: "Synthetic Tales Sequel", Type: "SEQUEL"}},
		Provider: "offline-source", ObservedAt: &observed, Genres: []string{"Adventure"},
		CuratedFeatures: []store.CuratedCatalogFeature{{Key: "power.leveling_in_game",
			Name: "In-game progression", PublicReference: "https://example.org/review"}},
	}, true, nil
}

func TestAnalyzeEditionScopedLabelsAlsoConstrainAssistedSelector(t *testing.T) {
	h := NewHandler(labelEditionCatalog{})
	selector := func(_ context.Context, _ string, allowed []string) ([]string, string, error) {
		for _, field := range []string{"genres", "curatedFeatures"} {
			if !slices.Contains(allowed, field) {
				t.Fatalf("the supported field %q unexpectedly left the selector", field)
			}
		}
		return []string{"genres", "curatedFeatures"}, "simulated-selector", nil
	}
	for _, tc := range []struct {
		question string
		mismatch bool
	}{
		{"What genres and reviewed features does Synthetic Tales Sequel have?", true},
		{"What genres and reviewed features does Synthetic Tales have?", false},
	} {
		w := httptest.NewRecorder()
		body, _ := json.Marshal(map[string]any{"animeIds": []string{"10000000-0000-4000-8000-000000000021"}, "question": tc.question})
		h.AnalyzeWithSelector(w, httptest.NewRequest(http.MethodPost, "/api/v1/analysis/catalog/assisted", strings.NewReader(string(body))), selector)
		var out struct {
			Engine string
			Items  []catalogAnalysisTitle
		}
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &out) != nil ||
			out.Engine != "model-selected-catalog-facts-v1" || len(out.Items) != 1 || len(out.Items[0].Evidence) != 2 {
			t.Fatalf("unexpected assisted evidence response: %s", w.Body)
		}
		for _, f := range out.Items[0].Evidence {
			if f.EditionScopeMismatch != tc.mismatch {
				t.Fatal("assisted field selection ignored the edition guard")
			}
			if tc.mismatch {
				if f.Values == nil || len(f.Values) != 0 || f.Provider != "" || f.ObservedAt != nil ||
					len(f.CuratedFeatures) != 0 || len(f.RequestedCuratedFeatures) != 0 {
					t.Fatal("the unsupported selection received another edition's values or attribution")
				}
			} else if f.Field == "genres" && !slices.Equal(f.Values, []string{"Adventure"}) ||
				f.Field == "curatedFeatures" && (len(f.CuratedFeatures) != 1 || f.CuratedFeatures[0].PublicReference == "") {
				t.Fatal("evidence was withheld for the actual edition")
			}
		}
	}
}
