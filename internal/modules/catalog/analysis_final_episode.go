package catalog

import (
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

const finalEpisodeDateField = "finalEpisodeDate"

// These complete, unqualified questions are about the already selected
// installment. "Last episode" alone is ambiguous: it may be the latest episode,
// a spoiler request, or an upcoming finale. We do not infer any of those.
func asksRecordedFinalEpisodeDate(question string) bool {
	if strings.ContainsFunc(question, unicode.IsNumber) {
		return false
	}
	switch normalizePersianAnalysisQuestion(question) {
	case " قسمت آخر کی پخش شد ",
		" قسمت پایانی چه روزی پخش شد ", " قسمت آخر کی منتشر شد ":
		return true
	}
	words := strings.FieldsFunc(strings.ToLower(question), func(r rune) bool { return !unicode.IsLetter(r) })
	switch strings.Join(words, " ") {
	case "when did the final episode air", "what day did the final episode air",
		"when was the final episode released", "when did the finale air":
		return true
	}
	return false
}

func allowedDeterministicAnalysisFields(scope analysisReleaseScope) []string {
	fields := allowedAnalysisFields(scope)
	if !scope.active() {
		return append(fields, finalEpisodeDateField)
	}
	return fields
}

// Take the exact last installment-local number, never the latest dated row.
// A historical calendar day is not evidence about an audio track, release time,
// regional availability, future schedule, or the end of the whole franchise.
func recordedFinalEpisodeDate(details store.CatalogDetails, asOf time.Time) []store.CatalogConfirmedEpisodeDate {
	a := details.Anime
	if a.Status != "FINISHED" || !a.EpisodeCountKnown || a.EpisodeCount <= 0 ||
		!slices.Contains([]string{"TV", "ONA", "OVA"}, a.MediaType) {
		return nil
	}
	dates, _ := analysisEpisodeDates(details.ConfirmedEpisodeDates, asOf, &a.EpisodeCount)
	// Source arbitration normally provides one date per episode. If several
	// contenders reach this boundary, treat the finding as ambiguous.
	if len(dates) != 1 || dates[0].Reference == "" {
		return nil
	}
	return dates
}
