package intelligence

import (
	"slices"
	"testing"
)

func TestBudgetedRetrievalPrioritizesPreferredOverAvoidedEvidence(t *testing.T) {
	f := func(key string) FeatureValue { return FeatureValue{Key: key, Value: 1, Confidence: 1} }
	preferred, avoidedA, avoidedB := f("preferred"), f("avoid-a"), f("avoid-b")
	candidates := []Candidate{
		{AnimeID: "01", Title: "A. two avoided traits", Features: []FeatureValue{avoidedA, avoidedB}},
		{AnimeID: "02", Title: "B. one preferred and two avoided", Features: []FeatureValue{preferred, avoidedA, avoidedB}},
		{AnimeID: "03", Title: "C. one avoided trait", Features: []FeatureValue{avoidedA}},
		{AnimeID: "04", Title: "D. preferred only", Features: []FeatureValue{preferred}},
	}
	prefs := map[string]Preference{
		"preferred": {Weight: 1, Confidence: 1},
		"avoid-a":   {Weight: -1, Confidence: 1},
		"avoid-b":   {Weight: -1, Confidence: 1},
	}
	suite := EvaluationSuite{Version: 1, CandidateLimit: 1, Cases: []EvaluationCase{{
		ID: "preferred-vs-avoided", Preferences: prefs, Candidates: candidates, Relevant: []string{"04"},
		Irrelevant: []string{"01", "02", "03"},
	}}}
	report, err := EvaluatePersonalMatch(suite, 1)
	if err != nil || len(report.Cases) != 1 || report.Cases[0].Retrieval == nil ||
		report.Cases[0].Retrieval.Recall != 1 || report.PersonalMatch.Recall != 1 {
		t.Fatalf("avoided evidence crowded out the relevant title: %+v %v", report, err)
	}
	for _, tc := range []struct {
		name        string
		preferences map[string]Preference
		want        []string
	}{
		{"prefer then fewer mismatches", prefs, []string{"04", "02", "01", "03"}},
		{"avoid-only fallback keeps prior order", map[string]Preference{"avoid-a": prefs["avoid-a"], "avoid-b": prefs["avoid-b"]}, []string{"01", "02", "03"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got []string
			for _, c := range retrieveEvaluationCandidates(BuildTasteProfile(nil, tc.preferences), candidates, 4) {
				got = append(got, c.AnimeID)
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("retrieval order %v != %v", got, tc.want)
			}
		})
	}
}

func TestRetrievalPreferencesUseEffectiveBlendAndFeedbackFallback(t *testing.T) {
	profile := TasteProfile{
		Explicit: map[string]Preference{
			"blend-positive": {Weight: .8, Confidence: 1},
			"blend-negative": {Weight: -.8, Confidence: 1},
			"neutral":        {Weight: 0, Confidence: 1},
		},
		Inferred: map[string]Preference{
			"blend-positive": {Weight: -1, Confidence: 1},
			"blend-negative": {Weight: 1, Confidence: 1},
		},
		Feedback: map[string]Preference{
			"neutral":       {Weight: 1, Confidence: 1},
			"feedback-only": {Weight: 1, Confidence: 1},
		},
	}
	all, preferred := PersonalMatchRetrievalKeys(profile)
	if !slices.Equal(all, []string{"blend-negative", "blend-positive", "feedback-only"}) ||
		!slices.Equal(preferred, []string{"blend-positive", "feedback-only"}) {
		t.Fatalf("effective retrieval directions: all=%v preferred=%v", all, preferred)
	}
}
