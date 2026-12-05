package intelligence

import (
	"reflect"
	"slices"
	"testing"
)

func TestGlobalEssentialsEvaluation(t *testing.T) {
	award := EssentialsEvidence{Kind: JuriedAwardWin, PublisherID: "award", SourceURL: "https://award.example/results"}
	selection := EssentialsEvidence{Kind: InstitutionalSelection, PublisherID: "archive", SourceURL: "https://archive.example/registry"}
	secondAward := EssentialsEvidence{Kind: JuriedAwardWin, PublisherID: "other-award", SourceURL: "https://other-award.example/results"}
	fixture := EssentialsEvaluation{
		Version: 1,
		Candidates: []EssentialsCandidate{
			{AnimeID: "watch", Title: "A Title"},
			{AnimeID: "single", Title: "B Title", Evidence: []EssentialsEvidence{award, award}},
			{AnimeID: "parallel", Title: "C Title", Evidence: []EssentialsEvidence{secondAward, award}},
			{AnimeID: "broad", Title: "Z Title", Evidence: []EssentialsEvidence{award, selection}},
		},
		Relevant: []string{"broad", "watch"},
	}
	report, err := EvaluateGlobalEssentials(fixture, 3)
	if err != nil {
		t.Fatal(err)
	}
	if got := report.Ranking; len(got) != 3 || got[0].AnimeID != "broad" ||
		got[1].AnimeID != "parallel" || got[2].AnimeID != "single" ||
		got[2].PublisherCount != 1 || len(got[2].Evidence) != 1 {
		t.Fatalf("unexpected ranking: %+v", got)
	}
	if report.GlobalEssentials.Recall != 0.5 || report.GlobalEssentials.ReciprocalRank != 1 ||
		report.TitleBaseline.Recall != 0.5 || report.GlobalEssentials.FillRate != 1 {
		t.Fatalf("unexpected metrics: %+v", report)
	}
	wantCoverage := EssentialsCoverage{
		Candidates: 4, EligibleCandidates: 3, Relevant: 2, EligibleRelevant: 1, RecallCeilingAtK: 0.5,
	}
	if report.Coverage != wantCoverage {
		t.Fatalf("coverage = %+v, want %+v", report.Coverage, wantCoverage)
	}
	slices.Reverse(fixture.Candidates)
	for _, candidate := range fixture.Candidates {
		slices.Reverse(candidate.Evidence)
	}
	reversed, err := EvaluateGlobalEssentials(fixture, 3)
	if err != nil || !reflect.DeepEqual(report, reversed) {
		t.Fatalf("input order changed results: %+v, %v", reversed, err)
	}
}

func TestGlobalEssentialsReportsUnjudgedRanksAcrossBaselines(t *testing.T) {
	award := EssentialsEvidence{Kind: JuriedAwardWin, PublisherID: "award", SourceURL: "https://award.example/results"}
	fixture := EssentialsEvaluation{
		Version: 1,
		Candidates: []EssentialsCandidate{
			{AnimeID: "title-only", Title: "A Title"},
			{AnimeID: "known", Title: "B Title", Evidence: []EssentialsEvidence{award}},
			{AnimeID: "ranker-only", Title: "Z Title", Evidence: []EssentialsEvidence{award}},
			{AnimeID: "negative", Title: "C Title"},
		},
		Relevant: []string{"known"}, Irrelevant: []string{"negative"},
	}
	report, err := EvaluateGlobalEssentials(fixture, 2)
	want := EssentialsJudgmentCoverage{
		JudgedCandidates: 2, UnjudgedCandidates: 2, GlobalEssentialsUnjudged: 1, TitleBaselineUnjudged: 1,
		ReviewCandidateIDs: []string{"ranker-only", "title-only"},
	}
	if err != nil || !reflect.DeepEqual(report.JudgmentCoverage, want) {
		t.Fatalf("coverage: %+v, want %+v (%v)", report.JudgmentCoverage, want, err)
	}

	fixture.Irrelevant = []string{"negative", "ranker-only", "title-only"}
	reviewed, err := EvaluateGlobalEssentials(fixture, 2)
	if err != nil || reviewed.JudgmentCoverage.JudgedCandidates != 4 ||
		reviewed.JudgmentCoverage.GlobalEssentialsUnjudged != 0 || reviewed.JudgmentCoverage.TitleBaselineUnjudged != 0 ||
		len(reviewed.JudgmentCoverage.ReviewCandidateIDs) != 0 ||
		reviewed.GlobalEssentials != report.GlobalEssentials || reviewed.TitleBaseline != report.TitleBaseline {
		t.Fatalf("reviewed result: %+v (%v)", reviewed, err)
	}

	for _, invalid := range [][]string{{"known"}, {"unavailable"}, {"negative", "negative"}} {
		fixture.Irrelevant = invalid
		if _, err := EvaluateGlobalEssentials(fixture, 2); err == nil {
			t.Errorf("accepted invalid judgments: %v", invalid)
		}
	}
}

func TestGlobalEssentialsReportsCohortsAtGlobalCutoff(t *testing.T) {
	award := EssentialsEvidence{Kind: JuriedAwardWin, PublisherID: "award", SourceURL: "https://award.example/results"}
	fixture := EssentialsEvaluation{
		Version: 1,
		Candidates: []EssentialsCandidate{
			{AnimeID: "series", Title: "A Series"},
			{AnimeID: "film", Title: "B Film", Evidence: []EssentialsEvidence{award}},
			{AnimeID: "short", Title: "Z Short", Evidence: []EssentialsEvidence{award}},
		},
		Relevant: []string{"series", "film"},
		Cohorts: map[string][]string{
			"TV": {"series"}, "Film": {"film", "short"}, "Recent": {"series", "short"},
		},
	}
	report, err := EvaluateGlobalEssentials(fixture, 1)
	want := map[string]EssentialsCohortCoverage{
		"TV": {Candidates: 1, JudgedCandidates: 1, Relevant: 1, TitleRelevantAtK: 1},
		"Film": {Candidates: 2, EligibleCandidates: 2, JudgedCandidates: 1, Relevant: 1,
			EligibleRelevant: 1, EssentialsRelevantAtK: 1},
		"Recent": {Candidates: 2, EligibleCandidates: 1, JudgedCandidates: 1, Relevant: 1, TitleRelevantAtK: 1},
	}
	if err != nil || !reflect.DeepEqual(report.CohortCoverage, want) ||
		report.GlobalEssentials.Recall != 0.5 || report.TitleBaseline.Recall != 0.5 {
		t.Fatalf("cohort coverage: %+v, want %+v (%v)", report, want, err)
	}

	for _, invalid := range []map[string][]string{{" TV": {"series"}}, {"TV": {}}, {"TV": {"unknown"}}, {"TV": {"series", "series"}}} {
		fixture.Cohorts = invalid
		if _, err := EvaluateGlobalEssentials(fixture, 1); err == nil {
			t.Errorf("accepted invalid cohort: %v", invalid)
		}
	}
}

func TestGlobalEssentialsRejectsInvalidEvidence(t *testing.T) {
	for _, evidence := range []EssentialsEvidence{
		{Kind: JuriedAwardWin, PublisherID: "org", SourceURL: "http://award.example/results"},
		{Kind: InstitutionalSelection, PublisherID: "org", SourceURL: "https://user@archive.example/selection"},
		{Kind: "AUDIENCE_VOTE", PublisherID: "org", SourceURL: "https://award.example/results"},
	} {
		candidates := []EssentialsCandidate{{AnimeID: "test", Title: "Test", Evidence: []EssentialsEvidence{evidence}}}
		if _, err := RankGlobalEssentials(candidates, 1); err == nil {
			t.Fatalf("accepted invalid evidence: %+v", evidence)
		}
	}
}
