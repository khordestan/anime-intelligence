package catalog

import (
	"slices"
	"testing"
)

func TestReviewedProgressionQuestionSelection(t *testing.T) {
	for _, tc := range []struct {
		question string
		features []string
		topics   []string
		matched  bool
	}{
		{"Does this have an in-game progression system?", []string{"power.leveling_in_game"}, []string{"curatedFeatures"}, true},
		{"Does leveling happen outside the game or inside the game?", []string{"power.leveling_outside_game", "power.leveling_in_game"}, []string{"curatedFeatures"}, true},
		{"Which genres and does it use a leveling system?", []string{"power.leveling_system"}, []string{"genres", "curatedFeatures"}, true},
		{"ژانرش چیه و پيشرفتش تویِ بازیه؟", []string{"power.leveling_in_game"}, []string{"genres", "curatedFeatures"}, true},
		{"آيا لول‌آپش خارج از بازيه یا داخل بازی؟", []string{"power.leveling_outside_game", "power.leveling_in_game"}, []string{"curatedFeatures"}, true},
		{"سیستم لول‌آپ داره؟", []string{"power.leveling_system"}, []string{"curatedFeatures"}, true},
		{"Is this inside the game?", nil, nil, false},
		{"Does this have a game-like world?", nil, nil, false},
		{"Where can I watch this in-game progression anime?", nil, nil, false},
		{"Which game is its in-game progression modeled on?", nil, nil, false},
		{"انیمهٔ پیشرفت داخل بازی رو از کجا ببینم؟", nil, nil, false},
		{"Which traits are reviewed?", nil, []string{"curatedFeatures"}, true},
	} {
		t.Run(tc.question, func(t *testing.T) {
			var scope analysisReleaseScope
			fields, matched, features := resolveAnalysisQuestion(tc.question, scope, allowedAnalysisFields(scope))
			var keys []string
			for _, feature := range features {
				keys = append(keys, feature.Key)
			}
			if !slices.Equal(keys, tc.features) || matched != tc.matched || matched && !slices.Equal(fields, tc.topics) {
				t.Fatalf("got fields %v matched %v keys %v", fields, matched, keys)
			}
		})
	}
	scope := analysisReleaseScope{Track: "DUB"}
	allowed := allowedAnalysisFields(scope)
	fields, matched, features := resolveAnalysisQuestion("Does this feature in-game progression?", scope, allowed)
	if matched || len(features) != 0 || !slices.Equal(fields, allowed) {
		t.Fatalf("release scope must not return style evidence: %v %v %v", fields, matched, features)
	}
}
