package main

import (
	"bytes"
	"encoding/json"
	"fmt"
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
	if err := run(bytes.NewReader(fixture), &output, 1, false); err != nil {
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

func TestUnjudgedFestivalCohort(t *testing.T) {
	fixture, err := os.ReadFile("testdata/jmaf-25-tv.json")
	if err != nil {
		t.Fatal(err)
	}
	var pool intelligence.EssentialsEvaluation
	if err := json.Unmarshal(fixture, &pool); err != nil {
		t.Fatal(err)
	}
	controls := map[string]string{"32800000-0000-4000-8000-000000000004": "Extra Olympia Kyklos", "32800000-0000-4000-8000-000000000005": "Demon Slayer: Kimetsu no Yaiba the Movie – Mugen Train"}
	for _, candidate := range pool.Candidates {
		if title, ok := controls[candidate.AnimeID]; ok {
			if title != candidate.Title || len(candidate.Evidence) != 0 {
				t.Fatal(candidate)
			}
			delete(controls, candidate.AnimeID)
		}
	}
	if len(controls) != 0 {
		t.Fatalf("missing controls: %v", controls)
	}
	for _, k := range []int{1, 5} {
		var output bytes.Buffer
		if err := run(bytes.NewReader(fixture), &output, k, true); err != nil {
			t.Fatal(err)
		}
		var report struct {
			Candidates, EligibleCandidates, UnjudgedCandidates int
			Ranking                                            []intelligence.EssentialsMatch
			GlobalEssentials                                   json.RawMessage
		}
		if err := json.Unmarshal(output.Bytes(), &report); err != nil {
			t.Fatal(err)
		}
		if report.Candidates != 5 || report.EligibleCandidates != 3 || report.UnjudgedCandidates != 5 || len(report.Ranking) != min(k, 3) || report.GlobalEssentials != nil {
			t.Fatal(output.String())
		}
		titles := []string{"Sonny Boy", "Odd Taxi (TV series)", "Pui Pui Molcar (original TV series)"}
		slugs := []string{"sonny-boy", "oddtaxi", "pui-pui-molcar"}
		for i, row := range report.Ranking {
			if row.Title != titles[i] || row.AnimeID != fmt.Sprintf("32800000-0000-4000-8000-%012d", i+1) || row.PublisherCount != 1 || row.EvidenceKinds != 1 || len(row.Evidence) != 1 || row.Evidence[0] != (intelligence.EssentialsEvidence{Kind: intelligence.JuriedAwardWin, PublisherID: "japan-media-arts-festival", SourceURL: "https://www.bunka.go.jp/j-mediaarts-festival/award/single/" + slugs[i] + "/index.html"}) {
				t.Fatal(row)
			}
		}
	}
}
