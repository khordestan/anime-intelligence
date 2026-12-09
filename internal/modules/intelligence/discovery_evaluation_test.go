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

func TestDiscoveryCatalogJudgmentsIncludeTitlesThatCannotBeRetrieved(t *testing.T) {
	suite := DiscoveryEvaluationSuite{Version: 1, CatalogJudgmentScope: "catalog", Cases: []DiscoveryEvaluationCase{{
		ID: "evidence-gates", Feature: "action", KnownFeatures: []string{"action"},
		Candidates: []DiscoveryCandidate{
			{ID: "available", Features: []string{"action", "novelty"}},
			{ID: "familiar", Features: []string{"action"}},
			{ID: "missing-filter", Features: []string{"magic"}},
			{ID: "unreviewed"},
			{ID: "negative-unreviewed"},
			{ID: "saved", Features: []string{"action"}, Excluded: true},
		},
		Relevant:   []string{"available", "familiar", "missing-filter", "unreviewed"},
		Irrelevant: []string{"negative-unreviewed"},
	}}}
	report, err := EvaluateDiscovery(suite, 5)
	if err != nil {
		t.Fatal(err)
	}
	got := report.Cases[0]
	if got.Coverage.Recall != 0.5 || got.Unfamiliar.Recall != 0.25 || got.JudgmentCoverage.Eligible != 2 ||
		got.JudgmentCoverage.Relevant != 2 || got.JudgmentCoverage.Irrelevant != 0 {
		t.Fatalf("catalog judgment denominator did not preserve the evidence gates: %+v", got)
	}
	want := DiscoveryCatalogCoverage{
		Candidates: 5, WithoutEvidence: 2, Relevant: 4, Irrelevant: 1,
		RelevantWithoutEvidence: 1, RelevantWithoutFilterEvidence: 1,
		RelevantCoverageEligible: 2, RelevantUnfamiliarEligible: 1,
	}
	if got.CatalogCoverage == nil || *got.CatalogCoverage != want || report.CatalogCoverage == nil || *report.CatalogCoverage != want {
		t.Fatalf("catalog counts do not identify where evidence was lost: %+v", got.CatalogCoverage)
	}

	withoutKnown := suite.Cases[0]
	withoutKnown.ID = "empty-library"
	withoutKnown.KnownFeatures = nil
	suite.Cases = append(suite.Cases, withoutKnown)
	report, err = EvaluateDiscovery(suite, 5)
	if err != nil || report.CatalogCoverage == nil {
		t.Fatalf("catalog cohorts failed: %v", err)
	}
	with, without := report.ByLibraryEvidence["withKnownFeatures"], report.ByLibraryEvidence["withoutKnownFeatures"]
	if with.CatalogCoverage == nil || without.CatalogCoverage == nil ||
		with.CatalogCoverage.RelevantUnfamiliarEligible != 1 || without.CatalogCoverage.RelevantUnfamiliarEligible != 2 ||
		report.CatalogCoverage.Candidates != 10 || report.CatalogCoverage.Relevant != 8 {
		t.Fatal("catalog coverage did not aggregate independent library-evidence cohorts")
	}
	suite.Cases = suite.Cases[:1]

	suite.Cases[0].Relevant = []string{"unreviewed", "missing-filter"}
	report, err = EvaluateDiscovery(suite, 5)
	if err != nil || report.Coverage.Recall != 0 || report.Unfamiliar.Recall != 0 || report.Coverage.NDCG != 0 {
		t.Fatalf("all-missing positive labels should produce zero recall, not an error: %+v; %v", report, err)
	}

	suite.Cases[0].Relevant = []string{"saved"}
	if _, err := EvaluateDiscovery(suite, 5); err == nil {
		t.Fatal("an excluded title entered the catalog judgment scope")
	}
	suite.Cases[0].Relevant = []string{"outside-catalog"}
	if _, err := EvaluateDiscovery(suite, 5); err == nil {
		t.Fatal("an unknown title entered the catalog judgment scope")
	}
	suite.Cases[0].Relevant = []string{"missing-filter"}
	suite.CatalogJudgmentScope = ""
	if _, err := EvaluateDiscovery(suite, 5); err == nil {
		t.Fatal("catalog labels were accepted without explicitly opting in")
	}
	suite.Cases[0].Relevant = []string{"available"}
	suite.CatalogJudgmentScope = "unknown"
	if _, err := EvaluateDiscovery(suite, 5); err == nil {
		t.Fatal("an invalid scope was accepted")
	}
}
