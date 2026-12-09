package main

import (
	"bytes"
	"encoding/json"
	"fmt"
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
	if err := run(bytes.NewReader(fixture), &output, 1, evaluate); err != nil {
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
		if err := run(bytes.NewReader(fixture), &output, k, coverageOnly); err != nil {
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

func TestFestivalReviewPacketDoesNotRevealEvidenceOrRank(t *testing.T) {
	fixture, err := os.ReadFile("testdata/jmaf-25-tv.json")
	if err != nil {
		t.Fatal(err)
	}
	var packet bytes.Buffer
	if err := run(bytes.NewReader(fixture), &packet, 1, reviewPacket); err != nil {
		t.Fatal(err)
	}
	decoder := json.NewDecoder(bytes.NewReader(packet.Bytes()))
	decoder.DisallowUnknownFields()
	var out struct {
		Version    int
		Candidates []reviewCandidate
	}
	if err := decoder.Decode(&out); err != nil || out.Version != 1 || len(out.Candidates) != 5 {
		t.Fatalf("unexpected five-work identity-only review packet: %s (%v)", packet.String(), err)
	}

	var suite intelligence.EssentialsEvaluation
	if err := json.Unmarshal(fixture, &suite); err != nil {
		t.Fatal(err)
	}
	candidates := make(map[string]string, len(suite.Candidates))
	for _, candidate := range suite.Candidates {
		candidates[candidate.AnimeID] = candidate.Title
	}
	for _, row := range out.Candidates {
		if candidates[row.AnimeID] != row.Title || row.Title == "" {
			t.Fatalf("wrong or repeated exact work: %+v", row)
		}
		delete(candidates, row.AnimeID)
	}

	// Reverse the input, change the eligibility of every work, and change k.
	// None of those operator choices may change what the reviewer sees.
	slices.Reverse(suite.Candidates)
	for i, candidate := range suite.Candidates {
		if len(candidate.Evidence) == 0 {
			suite.Candidates[i].Evidence = []intelligence.EssentialsEvidence{{Kind: intelligence.JuriedAwardWin, PublisherID: "different", SourceURL: "https://example.test/award"}}
		} else {
			suite.Candidates[i].Evidence = nil
		}
	}
	var changed bytes.Buffer
	reordered, err := json.Marshal(suite)
	if err != nil {
		t.Fatal(err)
	}
	if err := run(bytes.NewReader(reordered), &changed, 5, reviewPacket); err != nil || !bytes.Equal(packet.Bytes(), changed.Bytes()) {
		t.Fatalf("review packet depended on evidence, input order or k: %v", err)
	}

	suite.Relevant = []string{out.Candidates[0].AnimeID}
	judged, err := json.Marshal(suite)
	if err != nil {
		t.Fatal(err)
	}
	changed.Reset()
	if err := run(bytes.NewReader(judged), &changed, 5, reviewPacket); err == nil || changed.Len() != 0 {
		t.Fatal("review export of an already judged fixture did not fail closed")
	}

	suite.Relevant = nil
	suite.Candidates[1].AnimeID = suite.Candidates[0].AnimeID
	duplicate, err := json.Marshal(suite)
	if err != nil {
		t.Fatal(err)
	}
	if err := run(bytes.NewReader(duplicate), &changed, 5, reviewPacket); err == nil || changed.Len() != 0 {
		t.Fatal("review export accepted duplicate exact work IDs")
	}
}
