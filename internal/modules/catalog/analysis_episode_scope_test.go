package catalog

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAnalyzeDoesNotUseAnotherEpisodeForNumberedQuestion(t *testing.T) {
	handler := NewHandler(trackAnalysisCatalog{seasonNumber: 2})
	for _, tc := range []struct {
		name, question, field       string
		number                      int
		episodeRows, historicalRows int
		assisted                    bool
	}{
		{name: "unselected numbered episode", question: "When did episode #1 air?", field: "confirmedReleases"},
		{name: "wrong selected episode", question: "When did episode 9 air?", number: 1, field: "confirmedReleases"},
		{name: "Persian digits match", question: "قسمت ۱ کی پخش شد؟", number: 1, field: "confirmedReleases", episodeRows: 2, historicalRows: 1},
		{name: "Arabic digits and diacritics match", question: "قِسمت ١ کی منتشر شد؟", number: 1, field: "confirmedReleases", episodeRows: 2, historicalRows: 1},
		{name: "explicit range", question: "When did episodes 1–2 air?", number: 1, field: "confirmedReleases"},
		{name: "explicit list", question: "When did episodes 1 and 2 air?", number: 1, field: "confirmedReleases"},
		{name: "Persian list", question: "قسمت ۱ و ۲ کی پخش شد؟", number: 1, field: "confirmedReleases"},
		{name: "distinct mentions", question: "When did episode 1 and episode 9 air?", number: 1, field: "confirmedReleases"},
		{name: "fractional special", question: "When did episode 1.5 air?", number: 1, field: "confirmedReleases"},
		{name: "oversize number", question: "When did episode 999999999999999999999 air?", number: 1, field: "confirmedReleases"},
		{name: "season number is not another episode", question: "When did episode 1 of season 2 air?", number: 1, field: "confirmedReleases", episodeRows: 2, historicalRows: 1},
		{name: "scoped schedule match", question: "When will episode 2 air?", number: 2, field: "upcomingSchedule", episodeRows: 2},
		{name: "scoped schedule mismatch", question: "When will episode 3 air?", number: 2, field: "upcomingSchedule"},
		{name: "model-selected topic still checks episode", question: "When did episode 9 air?", number: 1, field: "confirmedReleases", assisted: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := map[string]any{"question": tc.question, "animeIds": []string{"10000000-0000-4000-8000-000000000001"}}
			if tc.number != 0 {
				body["releaseScope"] = map[string]int{"episodeNumber": tc.number}
			}
			raw, _ := json.Marshal(body)
			w := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodPost, "/api/v1/analysis/catalog", strings.NewReader(string(raw)))
			if tc.assisted {
				handler.AnalyzeWithSelector(w, r, func(context.Context, string, []string) ([]string, string, error) {
					return []string{tc.field}, "offline-test-model", nil
				})
			} else {
				handler.Analyze(w, r)
			}
			var got struct{ Items []catalogAnalysisTitle }
			if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &got) != nil || len(got.Items) != 1 {
				t.Fatalf("unexpected analysis response: %s", w.Body)
			}
			for _, f := range got.Items[0].Evidence {
				if f.Field != tc.field {
					continue
				}
				if len(f.EpisodeFacts) != tc.episodeRows || len(f.ConfirmedEpisodeDates) != tc.historicalRows || f.PremierePlan != nil {
					t.Errorf("unexpected %s: %+v", tc.field, f)
				}
				return
			}
			t.Fatalf("missing evidence topic: %+v", got.Items)
		})
	}
}
