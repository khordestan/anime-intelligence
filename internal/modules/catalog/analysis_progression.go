package catalog

import (
	"slices"
	"strings"
	"unicode"

	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

// Requested labels describe a question, not a catalog assertion. Only the
// title's own positive reviewed observations may establish a match.
type requestedCuratedFeature struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

func requestedProgression(question string) []requestedCuratedFeature {
	english := " " + strings.Join(strings.FieldsFunc(strings.ToLower(question), func(r rune) bool {
		return !unicode.IsLetter(r)
	}), " ") + " "
	persian := normalizePersianAnalysisQuestion(question)
	en := func(phrases ...string) bool { return hasPersianPhrase(english, phrases...) }
	fa := func(phrases ...string) bool { return hasPersianPhrase(persian, phrases...) }
	// These are requests for providers, games or plot events, not whether a
	// broad style has been positively reviewed for the selected installment.
	if en("where can i watch", "where to watch", "can i stream", "on netflix", "which game", "what game",
		"which episode", "what episode", "when does the protagonist", "at the end") ||
		fa("کجا ببینم", "از کجا ببینم", "کجا پخش میشه", "کدوم بازی", "چه بازی", "کدوم قسمت", "چه قسمتی", "آخر داستان") {
		return nil
	}
	outside := en("leveling outside a game", "leveling outside the game", "outside game progression",
		"outside a game", "outside the game", "out of game progression", "outside a video game") ||
		fa("خارج از بازی", "خارج از بازیه", "بیرون از بازی", "بیرون از بازیه")
	inside := en("in game progression", "in game leveling", "leveling inside a game", "leveling inside the game",
		"inside a game", "inside the game", "inside a video game", "within the game", "within a game") ||
		fa("داخل بازی", "داخل بازیه", "درون بازی", "درون بازیه", "توی بازی", "توی بازیه")
	leveling := en("leveling system", "levelling system", "level up system") ||
		fa("سیستم لول اپ", "سیستم لول آپ", "سیستم لول بندی", "سیستم سطح بندی", "سیستم ارتقای سطح")
	// A bare location ("inside the game?") is ambiguous. A second location
	// is allowed in a contrast once the progression wording sets the subject.
	progress := en("leveling", "levelling", "progression", "level up", "levels up") ||
		fa("لول اپ", "لول اپش", "لول آپ", "لول آپش", "لول می گیره", "لول میگیره", "ارتقای سطح", "پیشرفت", "پیشرفتش", "لول بندی", "سطح بندی")
	if !progress {
		return nil
	}
	var features []requestedCuratedFeature
	if outside {
		features = append(features, requestedCuratedFeature{"power.leveling_outside_game", "Leveling outside a game"})
	}
	if inside {
		features = append(features, requestedCuratedFeature{"power.leveling_in_game", "In-game progression"})
	}
	if leveling {
		features = append(features, requestedCuratedFeature{"power.leveling_system", "Leveling system"})
	}
	return features
}

func scopeCuratedFact(fact *catalogAnalysisFact, requested []requestedCuratedFeature) {
	fact.RequestedCuratedFeatures = requested
	fact.CuratedFeatures = slices.DeleteFunc(slices.Clone(fact.CuratedFeatures), func(feature store.CuratedCatalogFeature) bool {
		return !slices.ContainsFunc(requested, func(candidate requestedCuratedFeature) bool { return candidate.Key == feature.Key })
	})
}
