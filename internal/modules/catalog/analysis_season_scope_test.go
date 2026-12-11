package catalog

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

func TestReleaseQuestionSeason(t *testing.T) {
	for _, tc := range []struct {
		question string
		want     int32
	}{
		{"When did episode 11 air?", 0},
		{"When did Kaiju No. 8 air?", 0},
		{"When does the next season premiere?", 0},
		{"When did episode 6 of season 2 air?", 2},
		{"When did episode 6 of season #2 air?", 2},
		{"When did the second season premiere?", 2},
		{"قسمت ۶ فصل دوم کی پخش شد؟", 2},
		{"قسمت ۶ فصل ۲ کی پخش شد؟", 2},
		{"قسمت ٦ فصل ٢ كي پخش شد؟", 2},
		{"فصل یکم کی پخش شد؟", 1},
		{"فصل اول و دوم کی پخش شدند؟", -1},
		{"When did the first and second seasons air?", -1},
		{"When did seasons 1–2 air?", -1},
		{"When did seasons 1 or 2 air?", -1},
		{"When did season 2.5 premiere?", -1},
		{"When did season 1 and season 2 air?", -1},
		{"When did season -1 air?", -1},
		{"When did season 0 air?", -1},
		{"When did season 2147483648 air?", -1},
		{"When did season 2x premiere?", -1},
		{"When did episode 1 air, not season 2?", -1},
		{"قسمت ۱ کی پخش شد، نه فصل دوم؟", -1},
		{"When did episode 1 air in the second season?", 2},
	} {
		if got := analysisQuestionEdition(tc.question).season; got != tc.want {
			t.Errorf("%q: got %d, want %d", tc.question, got, tc.want)
		}
	}
}

func TestAnalysisQuestionEditionPartsAndCours(t *testing.T) {
	for _, tc := range []struct {
		question string
		want     analysisEditionScope
	}{
		{"How many episodes in season four, part two?", analysisEditionScope{season: 4, part: 2}},
		{"فصل ۴ بخش ۲ چند قسمته؟", analysisEditionScope{season: 4, part: 2}},
		{"فصل ٤ پارت ٢ چند قسمته؟", analysisEditionScope{season: 4, part: 2}},
		{"What aired in the first and second parts?", analysisEditionScope{part: -1}},
		{"What aired in parts 1–2?", analysisEditionScope{part: -1}},
		{"How many episodes in part 1 or 2?", analysisEditionScope{part: -1}},
		{"What aired in part 2.5?", analysisEditionScope{part: -1}},
		{"How many episodes, not part 2?", analysisEditionScope{part: -1}},
		{"How many episodes in the second cour?", analysisEditionScope{cour: true}},
		{"How many episodes in season 4 cour 3?", analysisEditionScope{season: 4, cour: true}},
		{"کور دوم چند قسمته؟", analysisEditionScope{cour: true}},
		{"How many episodes in both cours?", analysisEditionScope{cour: true}},
		{"How many episodes across both parts?", analysisEditionScope{part: -1}},
		{"How many episodes across the two parts?", analysisEditionScope{part: -1}},
		{"How many episodes are in all three parts?", analysisEditionScope{part: -1}},
		{"هر دو پارت چند قسمته؟", analysisEditionScope{part: -1}},
		{"مجموع قسمت‌های هر دو بخش چقدره؟", analysisEditionScope{part: -1}},
		{"هر دوبخش چند قسمته؟", analysisEditionScope{part: -1}},
		{"هر دو فصل چند قسمته؟", analysisEditionScope{season: -1}},
		{"How many episodes in both seasons?", analysisEditionScope{season: -1}},
		{"How many episodes are in part two?", analysisEditionScope{part: 2}},
		{"How many episodes about both partners?", analysisEditionScope{}},

		{"How many episodes about the second course?", analysisEditionScope{}},
		{"How many episodes about the first partnership?", analysisEditionScope{}},
		{"What is the release year of the Mugen Train MOVIE?", analysisEditionScope{mediaType: "MOVIE"}},
		{"سال انتشار فيلم چیه؟", analysisEditionScope{mediaType: "MOVIE"}},
		{"قسمت‌ویژه کی پخش شد؟", analysisEditionScope{mediaType: "SPECIAL"}},
		{"When did the television special air?", analysisEditionScope{mediaType: "SPECIAL"}},
		{"What is the release year of the film or special episode?", analysisEditionScope{mediaConflict: true}},
		{"What is the release year, not the film?", analysisEditionScope{mediaType: "MOVIE", mediaConflict: true}},
		{"What year did the filmmaker debut?", analysisEditionScope{}},
		{"What year did the special edition of this DVD come out?", analysisEditionScope{}},
	} {
		if got := analysisQuestionEdition(tc.question); got != tc.want {
			t.Errorf("%q: got %+v, want %+v", tc.question, got, tc.want)
		}
	}
}

type seasonAnalysisCatalog struct{ trackAnalysisCatalog }

func (c seasonAnalysisCatalog) CatalogDetails(ctx context.Context, id string) (store.CatalogDetails, bool, error) {
	out, found, err := c.trackAnalysisCatalog.CatalogDetails(ctx, id)
	out.Anime.EpisodeCountKnown = true
	switch id {
	case "10000000-0000-4000-8000-000000000001":
		out.Anime.EpisodeCount = 24
		out.SeasonNumber = 1
	case "10000000-0000-4000-8000-000000000002":
		out.Anime.EpisodeCount = 13
		out.SeasonNumber = 2
	}
	return out, found, err
}

func TestAnalyzeSeasonGuardPerEdition(t *testing.T) {
	handler := NewHandler(seasonAnalysisCatalog{})
	for _, tc := range []struct {
		name, question string
		assisted       bool
		want           []int
	}{
		{"unqualified", "When did episode 1 air?", false, []int{1, 1, 1}},
		{"matching edition only", "When did episode 1 of the second season air?", false, []int{0, 1, 0}},
		{"assisted projection", "When did episode 1 of season 2 air?", true, []int{0, 1, 0}},
		{"negated", "When did episode 1 air, not season 2?", false, []int{0, 0, 0}},
		{"direct evidence", "", false, []int{1, 1, 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for i, first := range []string{"10000000-0000-4000-8000-000000000001", "10000000-0000-4000-8000-000000000003"} {
				// Requests accept at most two editions; exercise both a known
				// mismatch and unknown season alongside the known match.
				body := map[string]any{
					"animeIds":     []string{first, "10000000-0000-4000-8000-000000000002"},
					"releaseScope": map[string]int{"episodeNumber": 1},
				}
				if tc.question != "" {
					body["question"] = tc.question
				} else {
					body["topics"] = []string{"confirmedReleases"}
				}
				raw, _ := json.Marshal(body)
				w := httptest.NewRecorder()
				req := httptest.NewRequest(http.MethodPost, "/api/v1/analysis/catalog", bytes.NewReader(raw))
				if tc.assisted {
					handler.AnalyzeWithSelector(w, req, func(context.Context, string, []string) ([]string, string, error) {
						return []string{"confirmedReleases"}, "synthetic-selector", nil
					})
				} else {
					handler.Analyze(w, req)
				}
				var got struct{ Items []catalogAnalysisTitle }
				if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &got) != nil || len(got.Items) != 2 {
					t.Fatalf("unexpected analysis response: %s", w.Body)
				}
				for j, item := range got.Items {
					want := tc.want[1]
					if j == 0 {
						want = tc.want[i*2]
					}
					if len(item.Evidence) != 1 || item.Evidence[0].Field != "confirmedReleases" ||
						len(item.Evidence[0].ConfirmedEpisodeDates) != want || (len(item.Evidence[0].EpisodeFacts) > 0) != (want > 0) {
						t.Fatalf("edition %s has incorrect release scope: %+v", item.AnimeID, item.Evidence)
					}
				}
			}
		})
	}
}

func TestAssistedSelectionDoesNotCombineEditionCounts(t *testing.T) {
	for _, tc := range []struct {
		question   string
		wantSecond []string
	}{
		{"How many episodes are in season 2?", []string{"13"}},
		{"How many episodes are in both seasons?", nil},
	} {
		t.Run(tc.question, func(t *testing.T) {
			checkAssistedEditionCounts(t, tc.question, tc.wantSecond)
		})
	}
}

func checkAssistedEditionCounts(t *testing.T, question string, wantSecond []string) {
	t.Helper()
	handler := NewHandler(seasonAnalysisCatalog{})
	raw, err := json.Marshal(map[string]any{
		"question": question,
		"animeIds": []string{"10000000-0000-4000-8000-000000000001", "10000000-0000-4000-8000-000000000002"},
	})
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/analysis/catalog/assisted", bytes.NewReader(raw))
	handler.AnalyzeWithSelector(w, req, func(context.Context, string, []string) ([]string, string, error) {
		return []string{"episodeCount"}, "synthetic-selector", nil
	})
	var got struct {
		Items       []catalogAnalysisTitle
		Comparisons []catalogComparison
	}
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &got) != nil ||
		len(got.Items) != 2 || len(got.Items[0].Evidence) != 1 || len(got.Items[1].Evidence) != 1 {
		t.Fatalf("unexpected assisted response: %s", w.Body)
	}
	first, second := got.Items[0].Evidence[0], got.Items[1].Evidence[0]
	if !first.EditionScopeMismatch || len(first.Values) != 0 || second.EditionScopeMismatch != (wantSecond == nil) ||
		!slices.Equal(second.Values, wantSecond) || len(got.Comparisons) != 0 {
		t.Fatalf("another edition's count affected the result: %s", w.Body)
	}
}
