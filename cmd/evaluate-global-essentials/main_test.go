package main

import (
	"bytes"
	"encoding/json"
	"os"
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
	var report intelligence.EssentialsReport
	if err := json.Unmarshal(output.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.GlobalEssentials.Recall != 1 || report.TitleBaseline.Recall != 0 ||
		report.CohortCoverage["Film"].EssentialsRelevantAtK != 1 || report.JudgmentCoverage.UnjudgedCandidates != 0 {
		t.Fatalf("unexpected synthetic evaluation: %s", output.String())
	}
}
