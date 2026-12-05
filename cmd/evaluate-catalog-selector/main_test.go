package main

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"

	"github.com/khordestan/anime-intelligence/internal/modules/catalog"
)

func TestSyntheticEvaluationExample(t *testing.T) {
	fixture, err := os.ReadFile("testdata/synthetic.json")
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := run(bytes.NewReader(fixture), &output); err != nil {
		t.Fatal(err)
	}
	var report catalog.SelectorEvaluationReport
	if err := json.Unmarshal(output.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.Deterministic.Exact != 2 || report.Deterministic.CorrectAbstentions != 1 ||
		report.PairedOutcomes == nil || report.PairedOutcomes.BothExact != 2 {
		t.Fatalf("unexpected synthetic evaluation: %s", output.String())
	}
}
