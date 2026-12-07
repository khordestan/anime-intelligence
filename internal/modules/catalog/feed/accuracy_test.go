package feed

import (
	"slices"
	"testing"
	"time"
)

func TestReviewedFieldAccuracySeparatesMissingFromConflictingFields(t *testing.T) {
	now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	zero := 0
	reference := Snapshot{Version: 1, Provider: "synthetic", ObservedAt: now, Titles: []Title{
		{ExternalID: "one", Title: "Synthetic anime", MediaType: "TV", Status: "ANNOUNCED", ReleaseYear: 2026,
			EpisodeCount: &zero, Genres: []string{"Drama", "Mystery"}},
		{ExternalID: "two", Title: "Synthetic unmatched anime", MediaType: "TV", Status: "UNKNOWN", EpisodeCount: &zero},
	}}
	candidate := Snapshot{Version: 1, Provider: "synthetic", ObservedAt: now.Add(-time.Hour), Titles: []Title{
		{ExternalID: "one", Title: "Synthetic anime", MediaType: "TV", Status: "UNKNOWN", ReleaseYear: 2024,
			EpisodeCount: &zero, Genres: []string{" mystery", "drama"}},
		{ExternalID: "elsewhere", Title: "Synthetic unmatched anime", MediaType: "TV", Status: "UNKNOWN"},
	}}
	report, err := CompareReviewedFields(candidate, reference, now)
	if err != nil || report.ReviewedTitles != 2 || report.MatchedTitles != 1 {
		t.Fatalf("report: %+v %v", report, err)
	}
	want := map[string]JudgedField{
		"title": {Correct: 1, Missing: 1}, "mediaType": {Correct: 1, Missing: 1},
		"status": {Missing: 1}, "releaseYear": {Mismatch: 1},
		"episodeCount": {Correct: 1, Missing: 1}, "genres": {Correct: 1},
	}
	for key, expected := range want {
		if got := report.Fields[key]; got != expected {
			t.Errorf("%s: got %+v, want %+v", key, got, expected)
		}
	}
	if _, found := report.Fields["nativeTitle"]; found {
		t.Error("unknown reference field contributed a judgment")
	}
	reference.Provider = "other-provider"
	if _, err := CompareReviewedFields(candidate, reference, now); err == nil {
		t.Error("accepted incompatible provider identities")
	}
}

func TestReviewedConfirmedEpisodeDateQuality(t *testing.T) {
	now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	const source = "https://example.test/record#reference"
	reference := Snapshot{Version: 1, Provider: "synthetic", ObservedAt: now, Titles: []Title{
		{ExternalID: "one", Title: "Synthetic title", MediaType: "TV", Status: "FINISHED",
			ConfirmedEpisodeDates: []ConfirmedEpisodeDate{
				{Number: 1, Date: "2026-11-20", Reference: source},
				{Number: 2, Date: "2026-11-21", Reference: source},
				{Number: 3, Date: "2026-11-22", Reference: source},
			}},
		{ExternalID: "missing", Title: "Synthetic missing title", MediaType: "TV", Status: "FINISHED",
			ConfirmedEpisodeDates: []ConfirmedEpisodeDate{{Number: 1, Date: "2026-11-19", Reference: source}}},
	}}
	timedRelease := time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)
	candidate := Snapshot{Version: 1, Provider: "synthetic", ObservedAt: now, Titles: []Title{
		{ExternalID: "one", Title: "Synthetic title", MediaType: "TV", Status: "FINISHED",
			ConfirmedEpisodeDates: []ConfirmedEpisodeDate{
				{Number: 1, Date: "2026-11-20", Reference: "https://example.test/independent-record"},
				{Number: 2, Date: "2026-11-20", Reference: source},
				{Number: 4, Date: "2026-11-23", Reference: source},
			},
			Episodes: []Episode{{Number: 3, Track: "UNKNOWN", ReleasedAt: &timedRelease}}},
		{ExternalID: "other", Title: "Synthetic other title", MediaType: "TV", Status: "FINISHED"},
	}}
	const field = "confirmedEpisodeDates"
	coverage := candidate.Coverage()
	if coverage.Fields[field] != 1 || coverage.ConfirmedEpisodeDateRows != 3 || coverage.Tracks["UNKNOWN"].ReleasedRows != 1 {
		t.Fatalf("unexpected coverage: %+v", coverage)
	}
	accuracy, review, err := ReviewFieldAccuracy(candidate, reference, now)
	if err != nil || accuracy.Fields[field] != (JudgedField{Correct: 1, Mismatch: 1, Missing: 2}) {
		t.Fatalf("unexpected judgments: %+v %v", accuracy, err)
	}
	want := []FieldDiscrepancy{
		{ExternalID: "one", Field: field, Episode: 2, Outcome: "mismatch"},
		{ExternalID: "one", Field: field, Episode: 3, Outcome: "missing"},
		{ExternalID: "missing", Field: field, Episode: 1, Outcome: "missing"},
	}
	var dates []FieldDiscrepancy
	for _, discrepancy := range review.Discrepancies {
		if discrepancy.Field == field {
			dates = append(dates, discrepancy)
		}
	}
	if !slices.Equal(dates, want) {
		t.Fatalf("unexpected date discrepancies: %+v", dates)
	}
	minPresence, minAccuracy := 0.5, 0.25
	policy := QualityPolicy{
		Version: 1, MinTitles: 2,
		Presence: map[string]*float64{field: &minPresence},
		Accuracy: map[string]AccuracyThreshold{field: {MinJudgments: 4, MinCorrectRate: &minAccuracy}},
	}
	result, err := EvaluateQuality(policy, coverage, &accuracy)
	if err != nil || !result.Passed {
		t.Fatalf("expected the calendar date quality gate to pass: %+v %v", result, err)
	}
	minAccuracy = 0.5
	result, err = EvaluateQuality(policy, coverage, &accuracy)
	if err != nil || result.Passed || !result.Presence[field].Passed || result.Accuracy[field].Passed {
		t.Fatalf("expected only the calendar date accuracy gate to fail: %+v %v", result, err)
	}
}
