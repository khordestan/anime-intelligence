package intelligence

import "testing"

func TestEvaluateDiscoveryComparesKnownCoverageWithUnfamiliarEvidence(t *testing.T) {
	suite := DiscoveryEvaluationSuite{Version: 1, Cases: []DiscoveryEvaluationCase{{
		ID: "synthetic", Feature: "action", KnownFeatures: []string{"action", "adventure"},
		Candidates: []DiscoveryCandidate{
			{ID: "a", Features: []string{"action", "adventure"}},
			{ID: "b", Features: []string{"action", "mystery"}},
			{ID: "hidden", Features: []string{"action", "adventure", "mystery"}, Excluded: true},
			{ID: "outside-filter", Features: []string{"mystery", "short"}},
		},
		Relevant: []string{"b"},
	}}}
	report, err := EvaluateDiscovery(suite, 1)
	if err != nil || len(report.Cases) != 1 ||
		report.Coverage != (RankingMetrics{FillRate: 1}) ||
		report.Unfamiliar != (RankingMetrics{FillRate: 1, Recall: 1, ReciprocalRank: 1, NDCG: 1}) {
		t.Fatalf("ranking comparison: %+v %v", report, err)
	}
	withoutKnown := suite.Cases[0]
	withoutKnown.ID = "synthetic-no-known"
	withoutKnown.KnownFeatures = nil
	suite.Cases = append(suite.Cases, withoutKnown)
	report, err = EvaluateDiscovery(suite, 1)
	known, without := report.ByLibraryEvidence["withKnownFeatures"], report.ByLibraryEvidence["withoutKnownFeatures"]
	if err != nil || len(report.ByLibraryEvidence) != 2 || known.CaseCount != 1 || without.CaseCount != 1 ||
		known.Unfamiliar.Recall != 1 || without.Unfamiliar.Recall != 0 || report.Unfamiliar.Recall != 0.5 {
		t.Fatalf("library evidence summary: %+v %v", report, err)
	}
	suite.Cases[0].Relevant = []string{"hidden"}
	if _, err := EvaluateDiscovery(suite, 1); err == nil {
		t.Fatal("accepted judgment for an excluded title")
	}
}
