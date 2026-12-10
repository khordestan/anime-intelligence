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

func TestReviewPacketIncludesUnrankablePublicWorksWithoutModelSignals(t *testing.T) {
	fixture, err := os.ReadFile("testdata/public-mystery-review.json")
	if err != nil {
		t.Fatal(err)
	}
	var suite intelligence.DiscoveryEvaluationSuite
	if err := json.Unmarshal(fixture, &suite); err != nil {
		t.Fatal(err)
	}
	suite.Cases[0].Candidates = append(suite.Cases[0].Candidates, intelligence.DiscoveryCandidate{
		ID: "synthetic-excluded", Title: "SYNTHETIC EXCLUDED", Excluded: true,
	})
	packet := func(c intelligence.DiscoveryEvaluationSuite, k int) []byte {
		t.Helper()
		data, err := json.Marshal(c)
		if err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := runMode(bytes.NewReader(data), &out, k, true); err != nil {
			t.Fatal(err)
		}
		return out.Bytes()
	}
	first := packet(suite, 1)
	var out intelligence.DiscoveryReviewPacket
	dec := json.NewDecoder(bytes.NewReader(first))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&out); err != nil || out.Version != 1 || len(out.Cases) != 1 ||
		out.Cases[0].ID != "mystery-led-original-tv" || len(out.Cases[0].Candidates) != 6 {
		t.Fatalf("unexpected identity-only output: %s (%v)", first, err)
	}
	want := map[string]string{
		"death-note-2006":  "Death Note (2006 TV)",
		"dorohedoro-2020":  "Dorohedoro (2020 TV)",
		"monster-2004":     "Monster (2004 TV)",
		"nana-2006":        "Nana (2006 TV)",
		"ouran-2006":       "Ouran High School Host Club (2006 TV)",
		"steins-gate-2011": "Steins;Gate (2011 TV)",
	}
	expectedOrder := []string{"nana-2006", "dorohedoro-2020", "steins-gate-2011", "ouran-2006", "death-note-2006", "monster-2004"}
	for index, work := range out.Cases[0].Candidates {
		if work.ID != expectedOrder[index] {
			t.Fatalf("stable reviewer order changed at position %d: %s", index, work.ID)
		}
		if want[work.ID] != work.Title || work.Title == "" {
			t.Fatalf("wrong or repeated exact identity: %+v", work)
		}
		delete(want, work.ID)
	}
	slices.Reverse(suite.Cases[0].Candidates)
	suite.Cases[0].Feature = "topic.changed"
	suite.Cases[0].KnownFeatures = []string{"topic.changed"}
	for i := range suite.Cases[0].Candidates {
		if i%2 == 0 {
			suite.Cases[0].Candidates[i].Features = []string{"topic.changed", "other.evidence"}
		} else if i%3 == 0 {
			suite.Cases[0].Candidates[i].Features = []string{"feature.no_match"}
		}
	}
	if second := packet(suite, 80); !bytes.Equal(first, second) {
		t.Fatal("operator rank/evidence inputs changed the identities or order")
	}
}

func TestReviewPacketFailsClosedWithNoPartialOutput(t *testing.T) {
	work := intelligence.DiscoveryCandidate{ID: "edition", Title: "Edition (TV)"}
	makeCase := func(id string, works ...intelligence.DiscoveryCandidate) intelligence.DiscoveryEvaluationCase {
		return intelligence.DiscoveryEvaluationCase{ID: id, Candidates: works}
	}
	for name, mut := range map[string]func(*intelligence.DiscoveryEvaluationSuite){
		"not catalog scope": func(s *intelligence.DiscoveryEvaluationSuite) { s.CatalogJudgmentScope = "" },
		"duplicate case":    func(s *intelligence.DiscoveryEvaluationSuite) { s.Cases = append(s.Cases, s.Cases[0]) },
		"judged relevant":   func(s *intelligence.DiscoveryEvaluationSuite) { s.Cases[0].Relevant = []string{"edition"} },
		"judged irrelevant": func(s *intelligence.DiscoveryEvaluationSuite) { s.Cases[0].Irrelevant = []string{"edition"} },
		"duplicate work": func(s *intelligence.DiscoveryEvaluationSuite) {
			s.Cases[0].Candidates = append(s.Cases[0].Candidates, work)
		},
		"excluded only":    func(s *intelligence.DiscoveryEvaluationSuite) { s.Cases[0].Candidates[0].Excluded = true },
		"missing title":    func(s *intelligence.DiscoveryEvaluationSuite) { s.Cases[0].Candidates[0].Title = "" },
		"control in title": func(s *intelligence.DiscoveryEvaluationSuite) { s.Cases[0].Candidates[0].Title = "Edition\nScore: 5" },
		"contradictory title": func(s *intelligence.DiscoveryEvaluationSuite) {
			s.Cases = append(s.Cases, makeCase("second", intelligence.DiscoveryCandidate{ID: "edition", Title: "Another edition"}))
		},
	} {
		t.Run(name, func(t *testing.T) {
			suite := intelligence.DiscoveryEvaluationSuite{Version: 1, CatalogJudgmentScope: "catalog",
				Cases: []intelligence.DiscoveryEvaluationCase{makeCase("first", work)}}
			mut(&suite)
			input, err := json.Marshal(suite)
			if err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			if err := runMode(bytes.NewReader(input), &out, 1, true); err == nil || out.Len() != 0 {
				t.Fatal("invalid packet emitted output")
			}
		})
	}
}
