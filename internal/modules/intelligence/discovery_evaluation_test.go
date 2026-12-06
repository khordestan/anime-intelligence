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
	if report.Cases[0].CoverageUnjudged != 1 || report.Cases[0].UnfamiliarUnjudged != 0 ||
		len(report.Cases[0].ReviewCandidateIDs) != 1 || report.Cases[0].ReviewCandidateIDs[0] != "a" {
		t.Fatalf("unjudged ranked titles: %+v", report.Cases[0])
	}
	if want := (DiscoveryJudgmentCoverage{Eligible: 2, Relevant: 1, CoverageReturned: 1,
		CoverageUnjudged: 1, UnfamiliarReturned: 1}); report.JudgmentCoverage != want || report.Cases[0].JudgmentCoverage != want {
		t.Fatalf("judgment coverage: got %+v, want %+v", report.JudgmentCoverage, want)
	}

	suite.Cases[0].Irrelevant = []string{"a"}
	reviewed, err := EvaluateDiscovery(suite, 1)
	if err != nil || reviewed.Cases[0].CoverageUnjudged != 0 || len(reviewed.Cases[0].ReviewCandidateIDs) != 0 || reviewed.Coverage != report.Coverage || reviewed.JudgmentCoverage.Irrelevant != 1 {
		t.Fatalf("explicit negative changed ranking metrics or was not counted: %+v %v", reviewed, err)
	}
	suite.Cases[0].Irrelevant = []string{"b"}
	if _, err := EvaluateDiscovery(suite, 1); err == nil {
		t.Fatal("accepted contradictory judgments")
	}
	suite.Cases[0].Irrelevant = nil
	withoutKnown := suite.Cases[0]
	withoutKnown.ID = "synthetic-no-known"
	withoutKnown.KnownFeatures = nil
	suite.Cases = append(suite.Cases, withoutKnown)
	report, err = EvaluateDiscovery(suite, 1)
	known, without := report.ByLibraryEvidence["withKnownFeatures"], report.ByLibraryEvidence["withoutKnownFeatures"]
	if err != nil || len(report.ByLibraryEvidence) != 2 || known.CaseCount != 1 || without.CaseCount != 1 ||
		known.Unfamiliar.Recall != 1 || without.Unfamiliar.Recall != 0 || report.Unfamiliar.Recall != 0.5 ||
		len(report.Cases[1].ReviewCandidateIDs) != 1 || report.Cases[1].ReviewCandidateIDs[0] != "a" {
		t.Fatalf("library evidence summary: %+v %v", report, err)
	}
	if want := (DiscoveryJudgmentCoverage{Eligible: 4, Relevant: 2, CoverageReturned: 2,
		CoverageUnjudged: 2, UnfamiliarReturned: 2, UnfamiliarUnjudged: 1}); report.JudgmentCoverage != want {
		t.Fatalf("aggregate judgment coverage: got %+v, want %+v", report.JudgmentCoverage, want)
	}
	if known.JudgmentCoverage != report.Cases[0].JudgmentCoverage ||
		without.JudgmentCoverage != report.Cases[1].JudgmentCoverage {
		t.Fatalf("cohort judgment coverage: known=%+v without=%+v", known, without)
	}

	suite.Cases[0].Relevant = []string{"hidden"}
	if _, err := EvaluateDiscovery(suite, 1); err == nil {
		t.Fatal("accepted judgment for an excluded title")
	}
}
