package main

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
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

func TestEvaluationReportsOnlyRecognizedTopicDifferences(t *testing.T) {
	fixture := `{"version":1,"cases":[
		{"id":"different","question":"What year and format?","expectedFields":["mediaType","episodeCount"],"modelFields":["mediaType","genres"]},
		{"id":"invalid","question":"What year?","expectedFields":["releaseYear"],"modelFields":["private invalid text"]}
	]}`
	var output bytes.Buffer
	if err := run(bytes.NewBufferString(fixture), &output); err != nil {
		t.Fatal(err)
	}
	var report catalog.SelectorEvaluationReport
	if err := json.Unmarshal(output.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	got := report.Cases[0]
	if got.DeterministicDifference == nil || got.ModelDifference == nil ||
		!slices.Equal(got.DeterministicDifference.Missing, []string{"episodeCount"}) ||
		!slices.Equal(got.DeterministicDifference.Unexpected, []string{"releaseYear"}) ||
		!slices.Equal(got.ModelDifference.Missing, []string{"episodeCount"}) ||
		!slices.Equal(got.ModelDifference.Unexpected, []string{"genres"}) {
		t.Fatalf("unexpected topic differences: %s", output.String())
	}
	if invalid := report.Cases[1]; !invalid.InvalidModel || invalid.ModelDifference != nil ||
		invalid.DeterministicDifference != nil || bytes.Contains(output.Bytes(), []byte("private invalid text")) {
		t.Fatalf("unexpected invalid case projection: %s", output.String())
	}
}

func TestPersianEpisodeIntentsSyntheticExample(t *testing.T) {
	fixture, err := os.ReadFile("testdata/persian-episode-intents-synthetic.json")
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
	if report.Deterministic.Cases != 14 || report.Deterministic.Exact != 14 ||
		report.Deterministic.CorrectAbstentions != 5 || report.Model != nil {
		t.Fatalf("unexpected synthetic Persian case results: %s", output.String())
	}
}

func TestPublisherReleaseIntentEvaluation(t *testing.T) {
	fixture, err := os.ReadFile("testdata/publisher-release-intents.json")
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
	if report.Deterministic.Cases != 13 || report.Deterministic.Exact != 13 ||
		report.Deterministic.CorrectAbstentions != 3 || report.Model != nil {
		t.Fatalf("unexpected named-title release intent results: %s", output.String())
	}
}

func TestDeterministicFinaleQualityReplay(t *testing.T) {
	fixture := `{"version":1,"cases":[
		{"id":"finale-fa","question":"قسمت آخر کی پخش شد؟","expectedFields":["finalEpisodeDate"]},
		{"id":"finale-en","question":"When did the finale air?","expectedFields":["finalEpisodeDate"]},
		{"id":"upcoming-not-finale","question":"When will the final episode air?","expectedFields":["upcomingSchedule"]},
		{"id":"scoped-dub","question":"When did the final episode air?","releaseScope":{"track":"DUB"},"expectedFields":["confirmedReleases"]}
	]}`
	var output bytes.Buffer
	if err := run(bytes.NewBufferString(fixture), &output); err != nil {
		t.Fatal(err)
	}
	var report catalog.SelectorEvaluationReport
	if err := json.Unmarshal(output.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.Deterministic.Exact != 4 || report.Model != nil {
		t.Fatalf("unexpected finale evaluation: %s", output.String())
	}
}

func TestDeterministicTrackTotalQualityReplay(t *testing.T) {
	fixture, err := os.ReadFile("testdata/track-episode-totals.json")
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
	if report.Deterministic.Cases != 12 || report.Deterministic.Exact != 12 ||
		report.Deterministic.CorrectAbstentions != 7 || report.Model != nil {
		t.Fatalf("unexpected track-qualified count evaluation: %s", output.String())
	}
}
