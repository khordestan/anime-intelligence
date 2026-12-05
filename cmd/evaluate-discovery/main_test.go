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
	var report intelligence.DiscoveryEvaluationReport
	if err := json.Unmarshal(output.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Cases) != 1 || report.Coverage.Recall != 0 || report.Unfamiliar.Recall != 1 ||
		len(report.Cases[0].ReviewCandidateIDs) != 1 || report.Cases[0].ReviewCandidateIDs[0] != "a" {
		t.Fatalf("unexpected synthetic evaluation: %s", output.String())
	}
}
