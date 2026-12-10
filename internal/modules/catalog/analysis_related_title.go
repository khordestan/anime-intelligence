package catalog

import (
	"slices"
	"strings"

	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

type analysisTitleRange struct{ start, end int }

func (span analysisTitleRange) inside(other analysisTitleRange) bool {
	return span.start >= other.start && span.end <= other.end
}

// Use exact public canonical titles from already loaded direct relations.
// A title mention can veto an answer, not resolve an ID or move the request
// to a different edition. In a shared title prefix, a longer known complete
// name takes precedence over a mention wholly inside that name.
func analysisNamedRelatedEditionMismatch(question string, details store.CatalogDetails) bool {
	if question == "" {
		return false
	}
	selected := normalizedAnalysisEditionTitle(details.Anime.Title)
	if selected == "" {
		return false
	}
	selection := analysisEditionTitleRanges(question, selected)
	var conflicts []analysisTitleRange
	for _, r := range details.Relations {
		switch r.Type {
		case "PREQUEL", "SEQUEL", "ALTERNATIVE":
		default:
			continue
		}
		if r.AnimeID == "" || r.AnimeID == details.Anime.ID {
			continue
		}
		name := normalizedAnalysisEditionTitle(r.Title)
		// Avoid guessing from a one-word relative label or a normalized tie.
		if name == selected || !strings.Contains(name, " ") {
			continue
		}
		for _, match := range analysisEditionTitleRanges(question, name) {
			if !slices.ContainsFunc(selection, match.inside) {
				conflicts = append(conflicts, match)
			}
		}
	}
	if len(conflicts) == 0 {
		return false
	}
	for _, match := range selection {
		if !slices.ContainsFunc(conflicts, match.inside) {
			return false
		}
	}
	return true
}

func normalizedAnalysisEditionTitle(title string) string {
	return strings.TrimSpace(normalizeAnalysisQuestion(normalizeNumberedAnalysisQuestion(title), true))
}

// Text is punctuation-separated, lowercased and trimmed. Bound matches to
// entire normalized tokens, so e.g. a known sequel "Work 2" is not "Work 20".
func analysisEditionTitleRanges(text, name string) []analysisTitleRange {
	var out []analysisTitleRange
	for offset := 0; offset < len(text); {
		index := strings.Index(text[offset:], name)
		if index < 0 {
			break
		}
		start := offset + index
		end := start + len(name)
		if (start == 0 || text[start-1] == ' ') && (end == len(text) || text[end] == ' ') {
			out = append(out, analysisTitleRange{start, end})
		}
		offset = start + 1
	}
	return out
}
