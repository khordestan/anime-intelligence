package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/khordestan/anime-intelligence/internal/modules/intelligence"
)

const unjudgedReviewFixture = `{
  "version": 1,
  "judgmentScope": "catalog",
  "cases": [
    {
      "id": "mystery-led-tv",
      "feature": "narrative.mystery",
      "knownFeatures": [],
      "candidates": [
        {"id":"original", "title":"Synthetic Work (original TV)", "features":["narrative.mystery"]},
        {"id":"remake", "title":"Synthetic Work (TV remake)", "features":[]},
        {"id":"unresolved", "title":"Synthetic Unresolved TV", "features":["narrative.mystery"]},
        {"id":"sequel", "title":"Synthetic Sequel", "features":["narrative.mystery"], "excluded":true}
      ],
      "relevant": []
    },
    {
      "id": "school-tv",
      "feature": "setting.school",
      "knownFeatures": [],
      "candidates": [
        {"id":"remake", "title":"Synthetic Work (TV remake)", "features":["setting.school"]}
      ],
      "relevant": []
    }
  ]
}`

func reviewPacketFromCLI(t *testing.T, suite string) intelligence.DiscoveryReviewPacket {
	t.Helper()
	var raw bytes.Buffer
	if err := runMode(strings.NewReader(suite), &raw, 1, true); err != nil {
		t.Fatal(err)
	}
	var packet intelligence.DiscoveryReviewPacket
	if err := json.Unmarshal(raw.Bytes(), &packet); err != nil || len(packet.PacketSHA256) != 64 {
		t.Fatalf("missing valid-looking cohort receipt: %+v %v", packet, err)
	}
	return packet
}

func reviewLabels(packet intelligence.DiscoveryReviewPacket) intelligence.DiscoveryReviewJudgments {
	return intelligence.DiscoveryReviewJudgments{
		Version: 1, PacketSHA256: packet.PacketSHA256,
		Cases: []intelligence.DiscoveryReviewCaseJudgment{
			// Different input order proves judgments are joined by case ID.
			{ID: "school-tv", Relevant: []string{"remake"}},
			{ID: "mystery-led-tv", Relevant: []string{"remake"}, Irrelevant: []string{"original"}},
		},
	}
}

func encodeReviewLabels(t *testing.T, labels intelligence.DiscoveryReviewJudgments) string {
	t.Helper()
	raw, err := json.Marshal(labels)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestSeparateReviewJudgmentsKeepNotYetRankableTitlesInDenominator(t *testing.T) {
	packet := reviewPacketFromCLI(t, unjudgedReviewFixture)
	labels := encodeReviewLabels(t, reviewLabels(packet))
	score := func(suite string) intelligence.DiscoveryEvaluationReport {
		t.Helper()
		var raw bytes.Buffer
		if err := runWithJudgments(strings.NewReader(suite), strings.NewReader(labels), &raw, 2, false); err != nil {
			t.Fatal(err)
		}
		var report intelligence.DiscoveryEvaluationReport
		if err := json.Unmarshal(raw.Bytes(), &report); err != nil || report.ReviewPacketSHA256 != packet.PacketSHA256 || len(report.Cases) != 2 {
			t.Fatalf("wrong receipt or case results: %+v %v", report, err)
		}
		return report
	}
	before := score(unjudgedReviewFixture)
	mystery := before.Cases[0]
	if mystery.ID != "mystery-led-tv" || mystery.Coverage.Recall != 0 ||
		mystery.CatalogCoverage.Candidates != 3 || mystery.CatalogCoverage.Relevant != 1 ||
		len(mystery.RelevantWithoutEvidenceIDs) != 1 || mystery.RelevantWithoutEvidenceIDs[0] != "remake" ||
		mystery.CoverageUnjudged != 1 || before.Cases[1].Coverage.Recall != 1 {
		t.Fatalf("incorrect case pairing or lost unjudged/missing title: %+v", before.Cases)
	}
	// The receipt binds public identities, not the ranking input. Reuse
	// exactly the same judgments to measure a later evidence improvement.
	updated := strings.Replace(unjudgedReviewFixture, `"features":[]`, `"features":["narrative.mystery"]`, 1)
	if changed := reviewPacketFromCLI(t, updated); changed.PacketSHA256 != packet.PacketSHA256 {
		t.Fatal("changing ranking evidence changed the blind identity packet")
	}
	after := score(updated)
	if after.Cases[0].Coverage.Recall != 1 || len(after.Cases[0].RelevantWithoutEvidenceIDs) != 0 ||
		after.Cases[0].CoverageUnjudged != 0 || after.Cases[1].Coverage.Recall != 1 {
		t.Fatalf("the same review should measure the independent evidence change: %+v", after.Cases)
	}
}

func TestSeparateReviewJudgmentsRejectDriftAndInvalidLabelsBeforeOutput(t *testing.T) {
	packet := reviewPacketFromCLI(t, unjudgedReviewFixture)
	for name, do := range map[string]func(*intelligence.DiscoveryReviewJudgments, *string){
		"wrong digest":   func(j *intelligence.DiscoveryReviewJudgments, _ *string) { j.PacketSHA256 = strings.Repeat("a", 64) },
		"wrong version":  func(j *intelligence.DiscoveryReviewJudgments, _ *string) { j.Version = 2 },
		"missing case":   func(j *intelligence.DiscoveryReviewJudgments, _ *string) { j.Cases = j.Cases[:1] },
		"duplicate case": func(j *intelligence.DiscoveryReviewJudgments, _ *string) { j.Cases[1].ID = j.Cases[0].ID },
		"unknown case":   func(j *intelligence.DiscoveryReviewJudgments, _ *string) { j.Cases[1].ID = "another-intent" },
		"excluded work":  func(j *intelligence.DiscoveryReviewJudgments, _ *string) { j.Cases[1].Relevant = []string{"sequel"} },
		"other case ID":  func(j *intelligence.DiscoveryReviewJudgments, _ *string) { j.Cases[0].Relevant = []string{"original"} },
		"duplicate work": func(j *intelligence.DiscoveryReviewJudgments, _ *string) {
			j.Cases[1].Relevant = []string{"remake", "remake"}
		},
		"mixed labels": func(j *intelligence.DiscoveryReviewJudgments, _ *string) { j.Cases[1].Irrelevant = []string{"remake"} },
		"missing positive": func(j *intelligence.DiscoveryReviewJudgments, _ *string) {
			j.Cases[1].Relevant = nil
		},
		"renamed edition": func(_ *intelligence.DiscoveryReviewJudgments, s *string) {
			*s = strings.ReplaceAll(*s, "TV remake", "theatrical remake")
		},
		"added review work": func(_ *intelligence.DiscoveryReviewJudgments, s *string) {
			*s = strings.Replace(*s, `, "excluded":true`, "", 1)
		},
		"hidden review work": func(_ *intelligence.DiscoveryReviewJudgments, s *string) {
			*s = strings.Replace(*s, `"id":"unresolved",`, `"id":"unresolved", "excluded":true,`, 1)
		},
		"renamed intent": func(_ *intelligence.DiscoveryReviewJudgments, s *string) {
			*s = strings.Replace(*s, "school-tv", "school-fantasy-tv", 1)
		},
		"inline labels": func(_ *intelligence.DiscoveryReviewJudgments, s *string) {
			*s = strings.Replace(*s, `"relevant": []`, `"relevant": ["original"]`, 1)
		},
	} {
		t.Run(name, func(t *testing.T) {
			labels := reviewLabels(packet)
			fixture := unjudgedReviewFixture
			do(&labels, &fixture)
			var raw bytes.Buffer
			err := runWithJudgments(strings.NewReader(fixture), strings.NewReader(encodeReviewLabels(t, labels)), &raw, 2, false)
			if err == nil || raw.Len() != 0 {
				t.Fatalf("invalid review produced partial output: %v %s", err, raw.String())
			}
		})
	}
	encoded := encodeReviewLabels(t, reviewLabels(packet))
	for name, test := range map[string]struct {
		judgments  string
		reviewMode bool
	}{
		"trailing JSON":      {encoded + "{}", false},
		"unknown field":      {strings.Replace(encoded, `"version":1`, `"version":1,"rank":2`, 1), false},
		"mutually exclusive": {encoded, true},
	} {
		t.Run(name, func(t *testing.T) {
			var raw bytes.Buffer
			if err := runWithJudgments(strings.NewReader(unjudgedReviewFixture), strings.NewReader(test.judgments), &raw, 2, test.reviewMode); err == nil || raw.Len() != 0 {
				t.Fatalf("invalid command emitted output: %v %s", err, raw.String())
			}
		})
	}
}
