package main

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/khordestan/anime-intelligence/internal/modules/intelligence"
)

func blindFixture(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/review-unjudged.json")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func reviewPacket(t *testing.T, data []byte) intelligence.DiscoveryReviewPacket {
	t.Helper()
	var output bytes.Buffer
	if err := runReview(bytes.NewReader(data), nil, &output, 1, true); err != nil {
		t.Fatal(err)
	}
	for _, withheld := range []string{"private-fixture", "fictional.action", "Rated synthetic work", "Hidden synthetic work", "candidateLimit", "features", "feedback", "rank", "preferences"} {
		if strings.Contains(output.String(), withheld) {
			t.Fatalf("packet disclosed %q: %s", withheld, output.String())
		}
	}
	var packet intelligence.DiscoveryReviewPacket
	if err := json.Unmarshal(output.Bytes(), &packet); err != nil {
		t.Fatal(err)
	}
	return packet
}

func TestBlindPersonalMatchScoringIncludesUnretrievedWorks(t *testing.T) {
	payload := blindFixture(t)
	packet := reviewPacket(t, payload)
	if packet.Version != 1 || len(packet.PacketSHA256) != 64 || len(packet.Cases) != 1 {
		t.Fatalf("bad review receipt: %+v", packet)
	}
	works := packet.Cases[0].Candidates
	var ids []string
	for _, work := range works {
		ids = append(ids, work.ID)
	}
	slices.Sort(ids)
	if !slices.Equal(ids, []string{"label-a", "label-b", "label-c", "label-d"}) {
		t.Fatalf("packet omitted or added a work: %+v", works)
	}
	var suite intelligence.EvaluationSuite
	if err := json.Unmarshal(payload, &suite); err != nil {
		t.Fatal(err)
	}
	c := &suite.Cases[0]
	slices.Reverse(c.Candidates)
	for i := range c.Candidates {
		c.Candidates[i].Features = nil
	}
	c.Rated[0].Score = 1
	c.Preferences = nil
	c.Feedback = nil
	suite.CandidateLimit = 2
	changed, err := json.Marshal(suite)
	if err != nil {
		t.Fatal(err)
	}
	again := reviewPacket(t, changed)
	if packet.PacketSHA256 != again.PacketSHA256 || !slices.Equal(works, again.Cases[0].Candidates) {
		t.Fatalf("the receipt depended on ranking inputs: %+v vs %+v", packet, again)
	}

	labelJSON, err := os.ReadFile("testdata/review-labels.json")
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := runReview(bytes.NewReader(payload), bytes.NewReader(labelJSON), &output, 1, false); err != nil {
		t.Fatal(err)
	}
	var report intelligence.EvaluationReport
	if err := json.Unmarshal(output.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	got := report.Cases[0]
	if report.ReviewPacketSHA256 != packet.PacketSHA256 || got.Retrieval == nil || got.Retrieval.Recall != 0.5 ||
		got.PersonalMatch.Recall != 0.5 || got.WithFeedback == nil || got.WithFeedback.Retrieval.Recall != 0.5 {
		t.Fatalf("unretrieved relevant work vanished from the denominator: %+v", report)
	}
	if coverage := got.JudgmentCoverage.ReviewCohort; coverage == nil || *coverage != (intelligence.ReviewCohortCoverage{
		Eligible: 4, Relevant: 2, Irrelevant: 1, Unjudged: 1,
	}) {
		t.Fatalf("incomplete judgment coverage: %+v", coverage)
	}
}

func TestBlindPersonalMatchRejectsWrongCohortAndExcludedJudgments(t *testing.T) {
	payload := blindFixture(t)
	packet := reviewPacket(t, payload)
	for _, tc := range []struct {
		name      string
		digest    string
		candidate string
		want      string
	}{
		{"wrong receipt", strings.Repeat("0", 64), "label-a", "digest"},
		{"rated", packet.PacketSHA256, "rated-private-fixture", "eligible candidates"},
		{"hidden", packet.PacketSHA256, "hidden-private-fixture", "eligible candidates"},
		{"unseen", packet.PacketSHA256, "label-unknown", "eligible candidates"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, err := json.Marshal(intelligence.DiscoveryReviewJudgments{
				Version: 1, PacketSHA256: tc.digest,
				Cases: []intelligence.DiscoveryReviewCaseJudgment{{ID: packet.Cases[0].ID, Relevant: []string{tc.candidate}}},
			})
			if err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer
			err = runReview(bytes.NewReader(payload), bytes.NewReader(data), &output, 1, false)
			if err == nil || !strings.Contains(err.Error(), tc.want) || output.Len() != 0 {
				t.Fatalf("expected rejection without a report, got %v and %s", err, output.Bytes())
			}
		})
	}
}

func TestBlindPersonalMatchReceiptChangesWithIdentityNotRankingMode(t *testing.T) {
	payload := blindFixture(t)
	packet := reviewPacket(t, payload)
	var suite intelligence.EvaluationSuite
	if err := json.Unmarshal(payload, &suite); err != nil {
		t.Fatal(err)
	}
	dc := intelligence.DiscoveryEvaluationCase{ID: packet.Cases[0].ID}
	for _, work := range packet.Cases[0].Candidates {
		dc.Candidates = append(dc.Candidates, intelligence.DiscoveryCandidate{ID: work.ID, Title: work.Title})
	}
	discovery, err := intelligence.PrepareDiscoveryReview(intelligence.DiscoveryEvaluationSuite{
		Version: 1, CatalogJudgmentScope: "catalog", Cases: []intelligence.DiscoveryEvaluationCase{dc},
	})
	if err != nil || discovery.PacketSHA256 == packet.PacketSHA256 {
		t.Fatalf("ranking modes must not share receipts: %+v, %v", discovery, err)
	}
	for i := range suite.Cases[0].Candidates {
		if suite.Cases[0].Candidates[i].AnimeID == "label-b" {
			suite.Cases[0].Candidates[i].Title = "Fictional Saga: A Different Edition"
		}
	}
	updated, err := json.Marshal(suite)
	if err != nil {
		t.Fatal(err)
	}
	if reviewPacket(t, updated).PacketSHA256 == packet.PacketSHA256 {
		t.Fatal("title identity change reused the old receipt")
	}
}
