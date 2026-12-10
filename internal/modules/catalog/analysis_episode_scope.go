package catalog

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	explicitEpisodeNumber = regexp.MustCompile(`(?:^|[^\pL\pN])(?:episodes?|قسمت|اپیزود)\s*#?\s*([-+−]?[0-9]+)`)
	episodeNumberListTail = regexp.MustCompile(`^\s*(?:[-‐‑–—−/,.،٬٫&+]|(?:and|or|to|through|و|یا|تا)\s*)\s*#?\s*[0-9]`)
)

// A numbered question still uses the typed scope. Refuse ambiguous list,
// range and fractional references rather than answering for only one number.
func releaseQuestionNeedsEpisodeSelection(question string, selected *int) bool {
	text := normalizeNumberedAnalysisQuestion(question)
	matches := explicitEpisodeNumber.FindAllStringSubmatchIndex(text, 2)
	if len(matches) == 0 {
		return false
	}
	if len(matches) != 1 || selected == nil {
		return true
	}
	numberStart, numberEnd := matches[0][2], matches[0][3]
	tail := text[numberEnd:]
	next, _ := utf8.DecodeRuneInString(tail)
	if unicode.IsLetter(next) || unicode.IsNumber(next) || episodeNumberListTail.MatchString(tail) {
		return true
	}
	number, err := strconv.Atoi(text[numberStart:numberEnd])
	return err != nil || number < 1 || number > 100000 || number != *selected
}

func normalizeNumberedAnalysisQuestion(question string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= '۰' && r <= '۹':
			return '0' + r - '۰'
		case r >= '٠' && r <= '٩':
			return '0' + r - '٠'
		case unicode.IsMark(r):
			return -1
		case unicode.IsSpace(r) || r == '\u200c' || r == '\u200d':
			return ' '
		case r == 'ي' || r == 'ى':
			return 'ی'
		}
		return unicode.ToLower(r)
	}, question)
}
