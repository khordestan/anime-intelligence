package catalog

import (
	"math"
	"testing"
)

func TestEvaluateTopicSelectorAbstentionAndRejectedModelOutput(t *testing.T) {
	valid := []string{"genres", "episodeCount"}
	invalid := []string{"synopsis"}
	abstain := []string{}
	suite := SelectorEvaluationSuite{Version: 1, Cases: []SelectorJudgment{
		{ID: "supported", Question: "What genres and how many episodes?", ExpectedFields: []string{"episodeCount", "genres"}, ModelFields: &valid},
		{ID: "unsupported", Question: "What did the ending mean?", ExpectedFields: []string{}, ModelFields: &abstain},
		{ID: "rejected", Question: "What is the demographic?", ExpectedFields: []string{"demographics"}, ModelFields: &invalid},
		{ID: "deterministic", Question: "Which studio?", ExpectedFields: []string{"studios", "genres"}},
	}}
	result, err := EvaluateTopicSelector(suite)
	if err != nil || result.Deterministic.Exact != 3 || result.Deterministic.Abstained != 1 ||
		result.Deterministic.MeanPrecision != 1 || math.Abs(result.Deterministic.MeanRecall-0.875) > 1e-9 {
		t.Fatalf("deterministic evaluation: %+v, %v", result, err)
	}
	if result.Model == nil || result.Model.Cases != 3 || result.Model.Exact != 2 ||
		result.Model.UnsupportedCases != 1 || result.Model.CorrectAbstentions != 1 || result.Model.Invalid != 1 || result.Model.Abstained != 1 || !result.Cases[2].InvalidModel || result.Cases[3].Model != nil {
		t.Fatalf("replay evaluation: %+v", result)
	}
	if result.PairedDeterministic == nil || result.PairedDeterministic.Cases != 3 || result.PairedDeterministic.Exact != 3 {
		t.Fatalf("paired baseline: %+v", result.PairedDeterministic)
	}
	if result.PairedOutcomes == nil || *result.PairedOutcomes != (SelectorPairedOutcomes{BothExact: 2, DeterministicOnly: 1}) {
		t.Fatalf("paired outcomes: %+v", result.PairedOutcomes)
	}
	full := []string{"studios", "genres"}
	suite.Cases[3].ModelFields = &full
	suite.Cases = append(suite.Cases, SelectorJudgment{
		ID: "both-miss", Question: "Which studio?", ExpectedFields: []string{"genres"}, ModelFields: &abstain,
	})
	result, err = EvaluateTopicSelector(suite)
	if err != nil || result.PairedOutcomes == nil ||
		*result.PairedOutcomes != (SelectorPairedOutcomes{BothExact: 2, DeterministicOnly: 1, ModelOnly: 1, NeitherExact: 1}) {
		t.Fatalf("paired outcomes: %+v %v", result.PairedOutcomes, err)
	}
}

func TestEvaluateTopicSelectorUsesReleaseScope(t *testing.T) {
	model := []string{"genres"}
	suite := SelectorEvaluationSuite{Version: 1, Cases: []SelectorJudgment{{
		ID: "scoped", Question: "Which genres?", ReleaseScope: &analysisReleaseScope{Track: "DUB"},
		ExpectedFields: []string{"confirmedReleases", "upcomingSchedule"}, ModelFields: &model,
	}}}
	result, err := EvaluateTopicSelector(suite)
	if err != nil || result.Deterministic.Exact != 1 || result.Model == nil || result.Model.Invalid != 1 {
		t.Fatalf("scoped evaluation: %+v, %v", result, err)
	}
	suite.Cases[0].Question = "What is the upcoming schedule?"
	suite.Cases[0].ExpectedFields = []string{"upcomingSchedule"}
	model = []string{"upcomingSchedule"}
	result, err = EvaluateTopicSelector(suite)
	if err != nil || result.Deterministic.Exact != 1 || result.Model == nil || result.Model.Exact != 1 {
		t.Fatalf("narrow release question: %+v, %v", result, err)
	}
	suite.Cases[0].ExpectedFields = []string{"genres"}
	if _, err := EvaluateTopicSelector(suite); err == nil {
		t.Fatal("accepted out-of-scope expected evidence")
	}
	suite.Cases[0].ReleaseScope.Track = "INVALID"
	if _, err := EvaluateTopicSelector(suite); err == nil {
		t.Fatal("accepted invalid release scope")
	}
}

func TestSelectorDistinguishesTitleYearsFromEpisodeConfirmations(t *testing.T) {
	episode := 2
	suite := SelectorEvaluationSuite{Version: 1, Cases: []SelectorJudgment{
		{ID: "film-year", Question: "When was the title released?", ExpectedFields: []string{"releaseYear"}},
		{ID: "film-year-format", Question: "What format is this and what year was it released?", ExpectedFields: []string{"mediaType", "releaseYear"}},
		{ID: "explicit-confirmation", Question: "When was the confirmed release?", ExpectedFields: []string{"releaseYear", "confirmedReleases"}},
		{ID: "scoped-confirmation", Question: "When was it released?", ReleaseScope: &analysisReleaseScope{EpisodeNumber: &episode},
			ExpectedFields: []string{"confirmedReleases"}},
	}}
	report, err := EvaluateTopicSelector(suite)
	if err != nil || report.Deterministic.Exact != len(suite.Cases) {
		t.Fatalf("release topic selection: %+v, %v", report, err)
	}
}
