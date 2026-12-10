package catalog

import (
	"regexp"
	"strconv"
	"unicode"
	"unicode/utf8"

	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

const englishSeasonOrdinals = `first|second|third|fourth|fifth|sixth|seventh|eighth|ninth|tenth`
const englishSeasonCardinals = `one|two|three|four|five|six|seven|eight|nine|ten`
const persianSeasonOrdinals = `اول|یکم|دوم|سوم|چهارم|پنجم|ششم|هفتم|هشتم|نهم|دهم`
const seasonScopeSeparator = `[-‐‑–—−/,.،٬٫&+]|(?:and|or|to|through|و|یا|تا)\s+`
const seasonNumeral = `[-+−]?[0-9]+`

var (
	seasonNumberPatterns = editionNumberPatterns(`seasons?`, "فصل")
	partNumberPatterns   = editionNumberPatterns(`parts?`, "بخش|پارت")
	courNumberPatterns   = editionNumberPatterns(`cours?`, "کور")
	collectiveCours      = regexp.MustCompile(`(?:^|[^\pL\pN])(?:(?:both|each|all)\s+cours|(?:همه|هر)\s+کور)(?:$|[^\pL\pN])`)
	editionScopeListTail = regexp.MustCompile(
		`^\s*(?:` + seasonScopeSeparator + `)\s*#?\s*(?:[0-9]|(?:` +
			englishSeasonOrdinals + `|` + persianSeasonOrdinals + `|` + englishSeasonCardinals + `)(?:$|[^\pL\pN]))`)
	negatedEditionPrefix = regexp.MustCompile(`(?:^|[^\pL\pN])(?:not|except|excluding|without|نه|بجز|به جز)\s*(?:the\s*)?$`)
)

type editionNumberRegex struct {
	explicit, ordinalList *regexp.Regexp
}

func editionNumberPatterns(english, persian string) editionNumberRegex {
	unit := english + "|" + persian
	wordsAfter := persianSeasonOrdinals + `|` + englishSeasonCardinals
	return editionNumberRegex{
		explicit: regexp.MustCompile(`(?:^|[^\pL\pN])(?:(?:` + unit + `)\s*#?\s*(` + seasonNumeral +
			`)|(?:` + unit + `)\s+(` + wordsAfter + `)|(` + englishSeasonOrdinals + `)\s+(?:` + english + `)\b)`),
		ordinalList: regexp.MustCompile(`(?:^|[^\pL\pN])(?:` + englishSeasonOrdinals + `)\s*(?:` +
			seasonScopeSeparator + `)\s*(?:` + englishSeasonOrdinals + `)\s+(?:` + english + `)\b`),
	}
}

// A recognized edition number can only veto evidence for the selected title.
// Zero means no recognized number; -1 means ambiguous or invalid wording.
// Never use the result as a search query or an edition mapping.
func (patterns editionNumberRegex) number(text string) int32 {
	if patterns.ordinalList.MatchString(text) {
		return -1
	}
	matches := patterns.explicit.FindAllStringSubmatchIndex(text, 2)
	if len(matches) == 0 {
		return 0
	}
	if len(matches) != 1 {
		return -1
	}
	m := matches[0]
	if negatedEditionPrefix.MatchString(text[:m[0]]) {
		return -1
	}
	if tail := text[m[1]:]; tail != "" {
		next, _ := utf8.DecodeRuneInString(tail)
		if unicode.IsLetter(next) || unicode.IsNumber(next) || editionScopeListTail.MatchString(tail) {
			return -1
		}
	}
	if m[2] >= 0 {
		number, err := strconv.ParseInt(text[m[2]:m[3]], 10, 32)
		if err != nil || number <= 0 {
			return -1
		}
		return int32(number)
	}
	for i, word := range []string{"اول", "دوم", "سوم", "چهارم", "پنجم", "ششم", "هفتم", "هشتم", "نهم", "دهم"} {
		if m[4] >= 0 && (text[m[4]:m[5]] == word || text[m[4]:m[5]] == "یکم" && i == 0) {
			return int32(i + 1)
		}
	}
	for i, word := range []string{"one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten"} {
		if m[4] >= 0 && text[m[4]:m[5]] == word {
			return int32(i + 1)
		}
	}
	for i, word := range []string{"first", "second", "third", "fourth", "fifth", "sixth", "seventh", "eighth", "ninth", "tenth"} {
		if m[6] >= 0 && text[m[6]:m[7]] == word {
			return int32(i + 1)
		}
	}
	return -1
}

type analysisEditionScope struct {
	season, part int32
	cour         bool
}

func analysisQuestionEdition(question string) analysisEditionScope {
	text := normalizeNumberedAnalysisQuestion(question)
	return analysisEditionScope{
		season: seasonNumberPatterns.number(text),
		part:   partNumberPatterns.number(text),
		cour:   courNumberPatterns.number(text) != 0 || collectiveCours.MatchString(text),
	}
}

func (scope analysisEditionScope) conflicts(details store.CatalogDetails) bool {
	// A broadcast cour is not a recorded catalog part.
	if scope.cour || scope.season < 0 || scope.part < 0 {
		return true
	}
	if scope.season != 0 && details.SeasonNumber != scope.season ||
		scope.part != 0 && details.PartNumber != scope.part {
		return true
	}
	// A season number on one split part or a special does not prove a
	// whole-season count, year or broadcast sequence.
	return scope.season > 0 && scope.part == 0 &&
		(details.PartNumber > 0 || details.Anime.MediaType == "SPECIAL")
}
