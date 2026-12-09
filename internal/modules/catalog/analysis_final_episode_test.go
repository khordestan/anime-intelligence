package catalog

import (
	"slices"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

func TestDeterministicFinalEpisodeQuestionStaysUnqualified(t *testing.T) {
	for _, question := range []string{
		"When did the final episode air?", "What day did the final episode air?",
		"قسمت آخر کی پخش شد؟", "قسمت پايانی چه روزی پخش شد؟",
	} {
		got, matched, _ := resolveAnalysisQuestion(question, analysisReleaseScope{}, allowedAnalysisFields(analysisReleaseScope{}))
		if !matched || !slices.Equal(got, []string{finalEpisodeDateField}) {
			t.Errorf("%s: selected %v, matched=%t", question, got, matched)
		}
	}
	for _, question := range []string{
		"When will the final episode air?", "When did the final episode air in Japan?",
		"Where can I stream the final episode?", "What happened in the final episode?",
		"When did the final episode air dubbed?", "آخرین قسمت کی پخش شد؟",
		"قسمت آخر دوبله کی پخش شد؟", "قسمت آخر ۲ کی پخش شد؟",
	} {
		if asksRecordedFinalEpisodeDate(question) {
			t.Errorf("selected final episode date for qualified or ambiguous question %q", question)
		}
	}
	scope := analysisReleaseScope{Track: "DUB"}
	got, _, _ := resolveAnalysisQuestion("When did the final episode air?", scope, allowedAnalysisFields(scope))
	if slices.Contains(got, finalEpisodeDateField) || slices.Contains(allowedDeterministicAnalysisFields(scope), finalEpisodeDateField) ||
		slices.Contains(allowedAnalysisFields(analysisReleaseScope{}), finalEpisodeDateField) {
		t.Fatal("enabled final episode date in scoped or assisted analysis")
	}
}

func TestRecordedFinalEpisodeDateRequiresExactHistoricalEpisode(t *testing.T) {
	asOf := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	last := store.CatalogConfirmedEpisodeDate{Number: 12, Date: "2026-12-08", Reference: "https://example.test/last"}
	earlier := store.CatalogConfirmedEpisodeDate{Number: 11, Date: "2026-12-07", Reference: "https://example.test/earlier"}
	for _, tc := range []struct {
		name, media, status string
		known               bool
		total               int
		observed            []store.CatalogConfirmedEpisodeDate
		want                []store.CatalogConfirmedEpisodeDate
	}{
		{"last", "TV", "FINISHED", true, 12, []store.CatalogConfirmedEpisodeDate{last, earlier}, []store.CatalogConfirmedEpisodeDate{last}},
		{"no exact date", "TV", "FINISHED", true, 12, []store.CatalogConfirmedEpisodeDate{earlier}, nil},
		{"unknown total", "TV", "FINISHED", false, 12, []store.CatalogConfirmedEpisodeDate{last}, nil},
		{"zero total", "ONA", "FINISHED", true, 0, []store.CatalogConfirmedEpisodeDate{last}, nil},
		{"still releasing", "TV", "RELEASING", true, 12, []store.CatalogConfirmedEpisodeDate{last}, nil},
		{"film", "MOVIE", "FINISHED", true, 12, []store.CatalogConfirmedEpisodeDate{last}, nil},
		{"future date", "TV", "FINISHED", true, 12, []store.CatalogConfirmedEpisodeDate{{Number: 12, Date: "2026-12-10", Reference: last.Reference}, earlier}, nil},
		{"ambiguous date", "TV", "FINISHED", true, 12, []store.CatalogConfirmedEpisodeDate{last, {Number: 12, Date: "2026-12-07", Reference: earlier.Reference}}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			details := store.CatalogDetails{Anime: store.Anime{Status: tc.status, MediaType: tc.media, EpisodeCountKnown: tc.known, EpisodeCount: tc.total}, ConfirmedEpisodeDates: tc.observed}
			fact := projectAnalysisFact(details, finalEpisodeDateField, asOf, analysisReleaseScope{})
			if !slices.Equal(fact.ConfirmedEpisodeDates, tc.want) || len(fact.Values)+len(fact.EpisodeFacts) != 0 {
				t.Fatalf("got %+v", fact)
			}
			if scoped := projectAnalysisFact(details, finalEpisodeDateField, asOf, analysisReleaseScope{Track: "DUB"}); len(scoped.ConfirmedEpisodeDates) != 0 {
				t.Fatalf("track-scoped output claimed a day: %+v", scoped)
			}
		})
	}
}
