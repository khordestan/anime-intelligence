package catalog

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

const editionFactTV = "10000000-0000-4000-8000-000000000021"
const editionFactFilm = "10000000-0000-4000-8000-000000000022"

type editionFactCatalog struct{ store.Repository }

func (editionFactCatalog) CatalogDetails(_ context.Context, id string) (store.CatalogDetails, bool, error) {
	observed := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	details := store.CatalogDetails{
		Provider: "synthetic-edition-source", ObservedAt: &observed,
	}
	switch id {
	case editionFactTV:
		details.Anime = store.Anime{ID: id, Title: "Synthetic Trail Season 2", NativeTitle: "架空の道 第2期", Status: "FINISHED", MediaType: "TV", Season: "SPRING"}
		details.SeasonNumber = 2
		details.Relations = []store.CatalogRelation{{AnimeID: editionFactFilm, Title: "Synthetic Trail Final Chapter", Type: "SEQUEL", MediaType: "MOVIE"}}
		details.StaffCredits = []store.CatalogCredit{{Name: "Synthetic TV Director", Role: "Director"}}
		details.Studios = []string{"Synthetic TV Studio"}
		details.Demographics = []string{"Shounen"}
	case editionFactFilm:
		details.Anime = store.Anime{ID: id, Title: "Synthetic Trail Final Chapter", NativeTitle: "劇場版 架空の道", Status: "ANNOUNCED", MediaType: "MOVIE"}
		details.Relations = []store.CatalogRelation{{AnimeID: editionFactTV, Title: "Synthetic Trail Season 2", Type: "PREQUEL", MediaType: "TV"}}
	default:
		return store.CatalogDetails{}, false, nil
	}
	return details, true, nil
}

func TestAnalyzeNamedAndNumberedEditionsGuardAllFacts(t *testing.T) {
	h := NewHandler(editionFactCatalog{})
	fields := []string{"mediaType", "status", "nativeTitle", "staffCredits", "installment", "season", "studios", "demographics"}
	for _, tc := range []struct {
		name, question string
	}{
		{"wrong named film", "What format, status and staff are recorded for Synthetic Trail Final Chapter?"},
		{"wrong numbered season", "What format, status and staff are recorded for season 3?"},
		{"wrong numbered part", "What format, status and staff are recorded for season 2 part 2?"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body, _ := json.Marshal(map[string]any{"animeIds": []string{editionFactTV}, "question": tc.question})
			w := httptest.NewRecorder()
			h.AnalyzeWithSelector(w, httptest.NewRequest(http.MethodPost, "/api/v1/analysis/catalog/assisted", bytes.NewReader(body)), func(_ context.Context, _ string, allowed []string) ([]string, string, error) {
				for _, field := range fields {
					if !slices.Contains(allowed, field) {
						t.Fatalf("missing allowed field %s", field)
					}
				}
				return fields, "synthetic-selector", nil
			})
			var got struct{ Items []catalogAnalysisTitle }
			if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &got) != nil || len(got.Items) != 1 || len(got.Items[0].Evidence) != len(fields) {
				t.Fatalf("unexpected assisted response: %s", w.Body)
			}
			for _, fact := range got.Items[0].Evidence {
				if !reflect.DeepEqual(fact, catalogAnalysisFact{Field: fact.Field, Values: []string{}, EditionScopeMismatch: true}) {
					t.Errorf("wrong edition returned %s values, typed evidence or attribution: %+v", fact.Field, fact)
				}
			}
		})
	}
}

func TestAnalyzeExplicitSelectedFormatAndDirectTopicsRemainUsable(t *testing.T) {
	h := NewHandler(editionFactCatalog{})
	for _, tc := range []struct {
		name, id, question, topic, field, value string
		mismatch                                bool
	}{
		{"describe selected format despite movie wording", editionFactTV, "Is this a movie?", "", "mediaType", "TV", false},
		{"known film format", editionFactFilm, "What format is Synthetic Trail Final Chapter?", "", "mediaType", "MOVIE", false},
		{"known film status", editionFactFilm, "What is the status of Synthetic Trail Final Chapter?", "", "status", "ANNOUNCED", false},
		{"named TV status on a film", editionFactFilm, "What is the status of Synthetic Trail Season 2?", "", "status", "", true},
		{"TV status cannot answer an unselected movie", editionFactTV, "What is the status of the movie?", "", "status", "", true},
		{"direct status", editionFactTV, "", "status", "status", "FINISHED", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := map[string]any{"animeIds": []string{tc.id}}
			if tc.topic != "" {
				data["topics"] = []string{tc.topic}
			} else {
				data["question"] = tc.question
			}
			body, _ := json.Marshal(data)
			w := httptest.NewRecorder()
			h.Analyze(w, httptest.NewRequest(http.MethodPost, "/api/v1/analysis/catalog", bytes.NewReader(body)))
			var got struct{ Items []catalogAnalysisTitle }
			if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &got) != nil || len(got.Items) != 1 {
				t.Fatalf("analysis failed: %s", w.Body)
			}
			for _, f := range got.Items[0].Evidence {
				if f.Field != tc.field {
					continue
				}
				if tc.mismatch {
					if !reflect.DeepEqual(f, catalogAnalysisFact{Field: tc.field, Values: []string{}, EditionScopeMismatch: true}) {
						t.Fatalf("incorrect abstention: %+v", f)
					}
				} else if f.EditionScopeMismatch || !slices.Equal(f.Values, []string{tc.value}) || f.Provider != "synthetic-edition-source" {
					t.Fatalf("correct selected fact was lost: %+v", f)
				}
				return
			}
			t.Fatalf("no %s field: %s", tc.field, w.Body)
		})
	}
}

func (editionFactCatalog) CatalogContinuity(_ context.Context, id string) (store.Continuity, bool, error) {
	return store.Continuity{RootID: id, Nodes: []store.ContinuityNode{
		{ID: editionFactTV, Title: "Synthetic Trail Season 2"},
		{ID: editionFactFilm, Title: "Synthetic Trail Final Chapter"},
	}, Edges: []store.ContinuityEdge{{FromID: editionFactTV, ToID: editionFactFilm, Providers: []string{"synthetic-review"}}}}, true, nil
}

func TestAnalyzeRetainsSelectedContinuityWithoutBorrowingOtherEditions(t *testing.T) {
	h := NewHandler(editionFactCatalog{})
	for _, tc := range []struct {
		question string
		mismatch bool
	}{
		{"Does this title have a movie sequel?", false},
		{"What sequels are linked to Synthetic Trail Final Chapter?", true},
	} {
		body, _ := json.Marshal(map[string]any{"animeIds": []string{editionFactTV}, "question": tc.question})
		w := httptest.NewRecorder()
		h.AnalyzeWithSelector(w, httptest.NewRequest(http.MethodPost, "/api/v1/analysis/catalog/assisted", bytes.NewReader(body)), func(context.Context, string, []string) ([]string, string, error) {
			return []string{"continuity"}, "synthetic-selector", nil
		})
		var got struct{ Items []catalogAnalysisTitle }
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &got) != nil ||
			len(got.Items) != 1 || len(got.Items[0].Evidence) != 1 {
			t.Fatalf("unexpected continuity response: %s", w.Body)
		}
		f := got.Items[0].Evidence[0]
		if tc.mismatch {
			if !reflect.DeepEqual(f, catalogAnalysisFact{Field: "continuity", Values: []string{}, EditionScopeMismatch: true}) {
				t.Fatalf("other edition borrowed the selected continuity: %+v", f)
			}
		} else if f.EditionScopeMismatch || len(f.ContinuityFacts) != 1 ||
			f.ContinuityFacts[0].AnimeID != editionFactFilm || f.ContinuityFacts[0].Relation != "SEQUEL" ||
			!slices.Equal(f.ContinuityFacts[0].Providers, []string{"synthetic-review"}) {
			t.Fatalf("selected edition lost its exact attributed link: %+v", f)
		}
	}
}
