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
	var report intelligence.DiscoveryEvaluationReport
	if err := json.Unmarshal(output.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Cases) != 1 || report.Coverage.Recall != 0 || report.Unfamiliar.Recall != 1 ||
		len(report.Cases[0].ReviewCandidateIDs) != 1 || report.Cases[0].ReviewCandidateIDs[0] != "a" {
		t.Fatalf("unexpected synthetic evaluation: %s", output.String())
	}
}

func TestPublisherCatalogGapsExposeMissingRelevantEvidence(t *testing.T) {
	fixture, err := os.ReadFile("testdata/publisher-catalog-gaps.json")
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := run(bytes.NewReader(fixture), &out, 5); err != nil {
		t.Fatal(err)
	}
	var report intelligence.DiscoveryEvaluationReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Cases) != 2 || report.CatalogCoverage == nil {
		t.Fatal("missing cohort results or catalog coverage")
	}
	first, second := report.Cases[0], report.Cases[1]
	if first.Coverage.Recall != 0.25 || second.Coverage.Recall != 0.75 || report.Coverage.Recall != 0.5 {
		t.Fatalf("relevant titles still disappeared from the denominator: %+v", report.Coverage)
	}
	if !slices.Equal(first.RelevantWithoutEvidenceIDs, []string{"mob-psycho-100-s1", "one-punch-man-s2"}) ||
		!slices.Equal(first.RelevantWithoutFilterEvidenceIDs, []string{"mashle-s1"}) ||
		!slices.Equal(second.RelevantWithoutEvidenceIDs, []string{"frieren-s1"}) ||
		len(second.RelevantWithoutFilterEvidenceIDs) != 0 {
		t.Fatalf("incorrect missing-evidence classification: %+v", report.Cases)
	}
	if report.CatalogCoverage.Relevant != 8 || report.CatalogCoverage.RelevantCoverageEligible != 4 ||
		report.CatalogCoverage.RelevantWithoutEvidence != 3 || report.CatalogCoverage.RelevantWithoutFilterEvidence != 1 {
		t.Fatalf("incorrect catalog coverage totals: %+v", report.CatalogCoverage)
	}
}
