package catalog

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

type filmTestCatalog struct{ store.Repository }

func (filmTestCatalog) CatalogDetails(_ context.Context, id string) (store.CatalogDetails, bool, error) {
	a := store.Anime{ID: id, Title: "Synthetic installment", MediaType: "MOVIE"}
	switch id[len(id)-1] {
	case '2':
		a.MediaType, a.EpisodeCountKnown, a.EpisodeCount = "TV", true, 12
	case '3':
		a.EpisodeCountKnown = true // An explicitly recorded zero is not missing.
	case '4':
		a.MediaType = "TV"
	case '5':
		a.MediaType = "UNKNOWN"
	}
	return store.CatalogDetails{Anime: a, Provider: "synthetic-source"}, true, nil
}

func TestAnalyzeEpisodeTotalSeparatesFilmsAndMissingValues(t *testing.T) {
	const prefix = "10000000-0000-4000-8000-00000000000"
	for _, tc := range []struct {
		name, query, ids string
		wantContext      []string
		wantValues       [][]string
	}{
		{"english film", `"question":"How many episodes does it have?"`, `"` + prefix + `1"`, []string{"film"}, nil},
		{"persian film and TV", `"question":"این انیمه چند قسمت داره؟"`, `"` + prefix + `1","` + prefix + `2"`, []string{"film", ""}, [][]string{nil, {"12"}}},
		{"explicit zero versus unknown TV", `"topics":["episodeCount"]`, `"` + prefix + `3","` + prefix + `4"`, []string{"", ""}, [][]string{{"0"}, nil}},
		{"unknown format", `"topics":["episodeCount"]`, `"` + prefix + `5"`, []string{""}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := NewHandler(filmTestCatalog{})
			body := `{` + tc.query + `,"animeIds":[` + tc.ids + `]}`
			w := httptest.NewRecorder()
			h.Analyze(w, httptest.NewRequest(http.MethodPost, "/api/v1/analysis/catalog", strings.NewReader(body)))
			var reply struct {
				TopicMatched bool
				Comparisons  []catalogComparison
				Items        []struct {
					Evidence []struct {
						Field               string
						Values              []string
						EpisodeCountContext string
						Provider            string
					}
				}
			}
			if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &reply) != nil || !reply.TopicMatched ||
				len(reply.Items) != len(tc.wantContext) || len(reply.Comparisons) != 0 {
				t.Fatalf("unexpected question or numeric comparison: %d %s", w.Code, w.Body)
			}
			for i, item := range reply.Items {
				if len(item.Evidence) != 1 {
					t.Fatalf("expected only an episode count fact: %s", w.Body)
				}
				f := item.Evidence[0]
				var values []string
				if tc.wantValues != nil {
					values = tc.wantValues[i]
				}
				wantProvider := ""
				if len(values) > 0 {
					wantProvider = "synthetic-source"
				}
				if f.Field != "episodeCount" || f.EpisodeCountContext != tc.wantContext[i] ||
					!slices.Equal(f.Values, values) || f.Provider != wantProvider {
					t.Fatalf("unexpected evidence for title %d: %+v", i, f)
				}
			}
		})
	}
}
