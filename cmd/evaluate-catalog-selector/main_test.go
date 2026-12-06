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
	if report.Deterministic.Exact != 5 || report.Deterministic.CorrectAbstentions != 1 ||
		report.PairedOutcomes == nil || report.PairedOutcomes.BothExact != 3 {
		t.Fatalf("unexpected synthetic evaluation: %s", output.String())
	}
	wantCoverage := catalog.SelectorEvaluationCoverage{
		Unscoped:     catalog.SelectorScopeCoverage{Supported: 1, Unsupported: 1, PairedSupported: 1, PairedUnsupported: 1},
		Episode:      catalog.SelectorScopeCoverage{Supported: 1},
		Track:        catalog.SelectorScopeCoverage{Supported: 1, PairedSupported: 1, InvalidModel: 1},
		EpisodeTrack: catalog.SelectorScopeCoverage{Supported: 1, PairedSupported: 1},
	}
	if report.Coverage != wantCoverage {
		t.Fatalf("coverage: got %+v, want %+v", report.Coverage, wantCoverage)
	}
}
