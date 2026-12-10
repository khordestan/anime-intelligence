package catalog

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/modules/catalog/premiere"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

type trackAnalysisCatalog struct {
	store.Repository
	seasonNumber int32
}

func (c trackAnalysisCatalog) CatalogDetails(_ context.Context, id string) (store.CatalogDetails, bool, error) {
	past, future := time.Now().Add(-time.Hour), time.Now().Add(time.Hour)
	return store.CatalogDetails{
		Anime:                 store.Anime{ID: id, Title: "Synthetic installment", Status: "ANNOUNCED", ReleaseYear: 2090},
		Genres:                []string{"Adventure"},
		SeasonNumber:          c.seasonNumber,
		ConfirmedEpisodeDates: []store.CatalogConfirmedEpisodeDate{{Number: 1, Date: "2020-01-01", Reference: "https://example.test/airing"}},
		Episodes: []store.CatalogEpisode{
			{Number: 1, Track: "SUB", ReleasedAt: &past, Provider: "sub-release"},
			{Number: 1, Track: "DUB", ReleasedAt: &past, Provider: "dub-release"},
			{Number: 2, Track: "UNKNOWN", ScheduledAt: &future, Provider: "untracked-schedule"},
			{Number: 2, Track: "DUB", ScheduledAt: &future, Provider: "dub-schedule"},
		},
		PremierePlan: &premiere.Plan{Period: "2090-01", Reference: "https://example.org/plan"},
	}, true, nil
}

func TestAnalyzeTrackQuestionDoesNotSubstituteOtherReleaseEvidence(t *testing.T) {
	handler := NewHandler(trackAnalysisCatalog{})
	const release, schedule = "confirmedReleases", "upcomingSchedule"
	for _, tc := range []struct {
		name, question, track, field, providers string
		days                                    int
		plan, genre, assisted                   bool
	}{
		{name: "English missing track", question: "When did the dub for episode 1 come out?", field: release},
		{name: "Persian missing track", question: "قسمت ۱ دوبله کی منتشر شد؟", field: release},
		{name: "Persian normalized subtitle", question: "قسمت ۱ با زير‌نويس کی پخش شد؟", track: "DUB", field: release},
		{name: "English matching track", question: "When did the dubbed episode air?", track: "DUB", field: release, providers: "dub-release"},
		{name: "No in a numbered title is not negation", question: "When did Kaiju No. 8 dub for episode 1 come out?", track: "DUB", field: release, providers: "dub-release"},
		{name: "English no subtitles", question: "When did episode 1 with no subtitles air?", track: "SUB", field: release},
		{name: "English conflicting track", question: "When did the dubbed episode air?", track: "SUB", field: release},
		{name: "mixed tracks", question: "When did the sub and dub for episode 1 air?", track: "DUB", field: release},
		{name: "negated track", question: "When did episode 1 air without subtitles?", track: "SUB", field: release},
		{name: "unrelated genre remains", question: "When did the dub for episode 1 come out and what is its genre?", field: release, genre: true},
		{name: "untracked dates remain", question: "When did the episode air?", field: release, days: 1, providers: "dub-release,sub-release"},
		{name: "direct topic remains", field: release, days: 1, providers: "dub-release,sub-release"},
		{name: "future qualified", question: "When will the dubbed episode air?", field: schedule},
		{name: "future unqualified", question: "When will the episode air?", field: schedule, plan: true, providers: "dub-schedule,untracked-schedule"},
		{name: "future confirmed scope", question: "When will the dubbed episode air?", track: "DUB", field: schedule, providers: "dub-schedule"},
		{name: "assisted applies same restriction", question: "When did the dub for episode 1 come out?", field: release, assisted: true},
		{name: "assisted typed scope works", question: "When did the dub for episode 1 come out?", track: "DUB", field: release, assisted: true, providers: "dub-release"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := map[string]any{"animeIds": []string{"10000000-0000-4000-8000-000000000001"}}
			if tc.question == "" {
				body["topics"] = []string{tc.field}
			} else {
				body["question"] = tc.question
			}
			if tc.track != "" {
				body["releaseScope"] = map[string]any{"track": tc.track, "episodeNumber": 1}
				if tc.field == schedule {
					body["releaseScope"] = map[string]any{"track": tc.track, "episodeNumber": 2}
				}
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
			var fact *catalogAnalysisFact
			var hasGenre bool
			for i, f := range got.Items[0].Evidence {
				if f.Field == tc.field {
					fact = &got.Items[0].Evidence[i]
				}
				if f.Field == "genres" && len(f.Values) == 1 && f.Values[0] == "Adventure" {
					hasGenre = true
				}
			}
			if fact == nil || hasGenre != tc.genre {
				t.Fatalf("release or genre evidence unexpected: %+v", got.Items)
			}
			var providers []string
			for _, ep := range fact.EpisodeFacts {
				providers = append(providers, ep.Provider)
			}
			if len(fact.ConfirmedEpisodeDates) != tc.days || (fact.PremierePlan != nil) != tc.plan || strings.Join(providers, ",") != tc.providers {
				t.Errorf("unexpected release evidence: %+v; wanted dates=%d plan=%v providers=%q", fact, tc.days, tc.plan, tc.providers)
			}
		})
	}
}
