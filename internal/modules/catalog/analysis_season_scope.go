package catalog

import (
	"regexp"
	"strconv"
	"unicode"
	"unicode/utf8"
)

const englishSeasonOrdinals = `first|second|third|fourth|fifth|sixth|seventh|eighth|ninth|tenth`
const persianSeasonOrdinals = `اول|یکم|دوم|سوم|چهارم|پنجم|ششم|هفتم|هشتم|نهم|دهم`
const seasonScopeSeparator = `[-‐‑–—−/,.،٬٫&+]|(?:and|or|to|through|و|یا|تا)\s+`
const seasonNumeral = `[-+−]?[0-9]+`

var explicitSeasonNumber = regexp.MustCompile(
	`(?:^|[^\pL\pN])(?:(?:seasons?|فصل)\s*#?\s*(` + seasonNumeral + `)|فصل\s+(` + persianSeasonOrdinals + `)|(` + englishSeasonOrdinals + `)\s+seasons?)`)
var seasonScopeListTail = regexp.MustCompile(
	`^\s*(?:` + seasonScopeSeparator + `)\s*#?\s*(?:[0-9]|(?:` + englishSeasonOrdinals + `|` + persianSeasonOrdinals + `)(?:$|[^\pL\pN]))`)
var ordinalSeasonList = regexp.MustCompile(
	`(?:^|[^\pL\pN])(?:` + englishSeasonOrdinals + `)\s*(?:` + seasonScopeSeparator + `)\s*(?:` + englishSeasonOrdinals + `)\s+seasons?(?:$|[^\pL\pN])`)

var negatedSeasonPrefix = regexp.MustCompile(
	`(?:^|[^\pL\pN])(?:not|except|excluding|without|نه|بجز|به جز)\s*(?:the\s*)?$`)

// A recognized season can only veto release evidence for the selected title.
// Zero means no recognized season; -1 means ambiguous or invalid wording.
// Never use this as a search query, edition mapping, or part/cour number.
func releaseQuestionSeason(question string) int32 {
	text := normalizeNumberedAnalysisQuestion(question)
	if ordinalSeasonList.MatchString(text) {
		return -1
	}
	matches := explicitSeasonNumber.FindAllStringSubmatchIndex(text, 2)
	if len(matches) == 0 {
		return 0
	}
	if len(matches) != 1 {
		return -1
	}
	m := matches[0]
	if negatedSeasonPrefix.MatchString(text[:m[0]]) {
		return -1
	}
	end := m[1]
	if tail := text[end:]; tail != "" {
		next, _ := utf8.DecodeRuneInString(tail)
		if unicode.IsLetter(next) || unicode.IsNumber(next) || seasonScopeListTail.MatchString(tail) {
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
	for i, word := range []string{"first", "second", "third", "fourth", "fifth", "sixth", "seventh", "eighth", "ninth", "tenth"} {
		if m[6] >= 0 && text[m[6]:m[7]] == word {
			return int32(i + 1)
		}
	}
	return -1
}
