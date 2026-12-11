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
	collectiveSeasons    = collectiveEditionPattern("seasons", "فصل")
	collectiveParts      = collectiveEditionPattern("parts", "بخش|پارت")
	collectiveCours      = regexp.MustCompile(`(?:^|[^\pL\pN])(?:(?:both|each|all)\s+cours|(?:همه|هر)\s+کور)(?:$|[^\pL\pN])`)
	editionScopeListTail = regexp.MustCompile(
		`^\s*(?:` + seasonScopeSeparator + `)\s*#?\s*(?:[0-9]|(?:` +
			englishSeasonOrdinals + `|` + persianSeasonOrdinals + `|` + englishSeasonCardinals + `)(?:$|[^\pL\pN]))`)
	negatedEditionPrefix = regexp.MustCompile(`(?:^|[^\pL\pN])(?:not|except|excluding|without|نه|بجز|به جز)\s*(?:the\s*)?$`)
	filmEditionPhrase    = regexp.MustCompile(` (?:movies?|films?|فیلم(?: سینمایی)?|نسخه سینمایی) `)
	specialEditionPhrase = regexp.MustCompile(` (?:(?:tv|television) specials?|special episodes?|(?:قسمت|اپیزود) ویژه) `)
	negatedMediaPrefix   = regexp.MustCompile(` (?:not|except|excluding|without|نه|بجز|به جز)(?: the| a| an)?$`)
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

// Explicit aggregates do not identify a single numbered edition. Keep these
// phrases bounded so e.g. "both partners" and "part two" remain unambiguous.
func collectiveEditionPattern(englishPlural, persian string) *regexp.Regexp {
	multiple := `(?:[2-9]|[1-9][0-9]+|two|three|four|five|six|seven|eight|nine|ten)`
	english := `(?:both|all|each|(?:(?:the|all)\s+)?` + multiple + `)\s+` + englishPlural
	farsi := `(?:(?:هر\s+دو|(?:هر|همه|تمام)\s+(?:دو|سه|چهار|پنج|[2-9]|[1-9][0-9]+))\s*|(?:همه|تمام)\s+)(?:` + persian + `)(?:ها(?:ی)?)?`
	return regexp.MustCompile(`(?:^|[^\pL\pN])(?:` + english + `|` + farsi + `)(?:$|[^\pL\pN])`)
}

func editionQuestionNumber(text string, number editionNumberRegex, collective *regexp.Regexp) int32 {
	if collective.MatchString(text) {
		return -1
	}
	return number.number(text)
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
	season, part  int32
	cour          bool
	mediaType     string
	mediaConflict bool
}

func analysisQuestionEdition(question string) analysisEditionScope {
	text := normalizeNumberedAnalysisQuestion(question)
	mediaType, mediaConflict := analysisQuestionEditionMedia(question)
	return analysisEditionScope{
		season:    editionQuestionNumber(text, seasonNumberPatterns, collectiveSeasons),
		part:      editionQuestionNumber(text, partNumberPatterns, collectiveParts),
		cour:      courNumberPatterns.number(text) != 0 || collectiveCours.MatchString(text),
		mediaType: mediaType, mediaConflict: mediaConflict,
	}
}

// Only clear film and special phrases constrain the question. This is a
// veto, not title identification or resolution of media comparisons.
func analysisQuestionEditionMedia(question string) (mediaType string, ambiguous bool) {
	text := normalizeAnalysisQuestion(question, true)
	film := filmEditionPhrase.FindStringIndex(text)
	special := specialEditionPhrase.FindStringIndex(text)
	switch {
	case film != nil && special != nil:
		return "", true
	case film != nil:
		return "MOVIE", negatedMediaPrefix.MatchString(text[:film[0]])
	case special != nil:
		return "SPECIAL", negatedMediaPrefix.MatchString(text[:special[0]])
	default:
		return "", false
	}
}

func (scope analysisEditionScope) conflictsMedia(details store.CatalogDetails) bool {
	return scope.mediaConflict || scope.mediaType != "" && details.Anime.MediaType != scope.mediaType
}

func (scope analysisEditionScope) conflictsNumberedEdition(details store.CatalogDetails) bool {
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
