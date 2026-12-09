package main

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/khordestan/anime-intelligence/internal/modules/intelligence"
)

func TestSyntheticEvaluationExample(t *testing.T) {
	fixture, err := os.ReadFile("testdata/synthetic.json")
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := run(bytes.NewReader(fixture), &output, 1); err != nil {
		t.Fatal(err)
	}
	var report intelligence.EvaluationReport
	if err := json.Unmarshal(output.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Cases) != 1 || report.PersonalMatch.Recall != 1 || report.TitleBaseline.Recall != 0 ||
		report.Cases[0].JudgmentCoverage.TitleBaselineUnjudged != 0 {
		t.Fatalf("unexpected synthetic evaluation: %s", output.String())
	}
}

func TestPublisherSettingsEvaluation(t *testing.T) {
	fixture, err := os.ReadFile("testdata/publisher-settings.json")
	if err != nil {
		t.Fatal(err)
	}
	evaluate := func(payload []byte, k int) intelligence.EvaluationReport {
		t.Helper()
		var output bytes.Buffer
		if err := run(bytes.NewReader(payload), &output, k); err != nil {
			t.Fatal(err)
		}
		var report intelligence.EvaluationReport
		if err := json.Unmarshal(output.Bytes(), &report); err != nil {
			t.Fatal(err)
		}
		return report
	}

	report := evaluate(fixture, 3)
	if len(report.Cases) != 2 || report.CandidateLimit != 3 || report.MeanRetrievalRecall == nil ||
		*report.MeanRetrievalRecall != 1 || report.PersonalMatch.Recall != 1 ||
		report.TitleBaseline.Recall != 0.5 {
		t.Fatalf("unexpected settings evaluation: %+v", report)
	}
	for i, wantBaseline := range []float64{1.0 / 3, 2.0 / 3} {
		c := report.Cases[i]
		if c.PersonalMatch.NDCG != 1 || c.PersonalMatch.FillRate != 1 ||
			c.TitleBaseline.Recall != wantBaseline || c.Retrieval == nil || c.Retrieval.CandidateCount != 3 {
			t.Errorf("%s: wrong separation of settings: %+v", c.ID, c)
		}
	}

	const unjudged = "30000000-0000-4000-8000-000000000681" // Overlord.
	for _, c := range evaluate(fixture, 5).Cases {
		coverage := c.JudgmentCoverage
		if coverage.PersonalMatchUnjudged != 0 || coverage.TitleBaselineUnjudged != 1 ||
			!slices.Equal(coverage.ReviewCandidateIDs, []string{unjudged}) {
			t.Errorf("%s: expected one outstanding judgment, not a negative: %+v", c.ID, coverage)
		}
	}

	// Remove only one available claim; editorial relevance does not change.
	// This separates a coverage failure from unrelated school-ranking quality.
	var withoutDungeonClaim intelligence.EvaluationSuite
	if err := json.Unmarshal(fixture, &withoutDungeonClaim); err != nil {
		t.Fatal(err)
	}
	const dualSetting = "33100000-0000-4000-8000-000000000001" // Wistoria.
	for _, c := range withoutDungeonClaim.Cases {
		for i, candidate := range c.Candidates {
			if candidate.AnimeID == dualSetting {
				c.Candidates[i].Features = slices.DeleteFunc(candidate.Features, func(feature intelligence.FeatureValue) bool {
					return feature.Key == "world.dungeon_exploration"
				})
			}
		}
	}
	missing, err := json.Marshal(withoutDungeonClaim)
	if err != nil {
		t.Fatal(err)
	}
	got := evaluate(missing, 3)
	if len(got.Cases) != 2 || got.Cases[0].PersonalMatch.Recall != 1 ||
		got.Cases[1].PersonalMatch.Recall != 2.0/3 || got.Cases[1].Retrieval == nil ||
		got.Cases[1].Retrieval.Recall != 2.0/3 || got.Cases[1].TitleBaseline != report.Cases[1].TitleBaseline {
		t.Fatalf("coverage probe did not isolate the lost dungeon claim: %+v", got)
	}
}
