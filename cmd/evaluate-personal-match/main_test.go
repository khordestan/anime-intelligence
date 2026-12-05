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
	var report intelligence.EvaluationReport
	if err := json.Unmarshal(output.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Cases) != 1 || report.PersonalMatch.Recall != 1 || report.TitleBaseline.Recall != 0 ||
		report.Cases[0].JudgmentCoverage.TitleBaselineUnjudged != 0 {
		t.Fatalf("unexpected synthetic evaluation: %s", output.String())
	}
}
