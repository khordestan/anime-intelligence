package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
)

func TestReviewedEpisodeScopeFixtureDoesNotAssertReleases(t *testing.T) {
	now := time.Date(2026, 12, 8, 20, 45, 0, 0, time.UTC)
	root := filepath.Join("..", "..", "docs", "evidence", "madb-1.2.22-episode-scope")
	candidate, err := read(filepath.Join(root, "candidate.json"), now)
	if err != nil {
		t.Fatal(err)
	}
	reference, err := read(filepath.Join(root, "reference.json"), now)
	if err != nil {
		t.Fatal(err)
	}
	accuracy, review, err := feed.ReviewFieldAccuracy(candidate, reference, now)
	if err != nil || accuracy.ReviewedTitles != 2 || accuracy.MatchedTitles != 2 {
		t.Fatalf("scope fixture did not compare both exact IDs: %+v %v", accuracy, err)
	}
	fields := map[string]feed.JudgedField{
		"episodeCount": {Missing: 1, Mismatch: 1},
		"mediaType":    {Correct: 2},
		"releaseYear":  {Correct: 2},
		"title":        {Mismatch: 2},
	}
	if !reflect.DeepEqual(accuracy.Fields, fields) {
		t.Fatalf("scope-only field judgments changed: %+v", accuracy.Fields)
	}
	wantBreadth := map[string]feed.FieldTitleCoverage{
		"episodeCount": {Reviewed: 2, WithEvidence: 1},
		"mediaType":    {Reviewed: 2, WithEvidence: 2, FullyCorrect: 2},
		"releaseYear":  {Reviewed: 2, WithEvidence: 2, FullyCorrect: 2},
		"title":        {Reviewed: 2, WithEvidence: 2},
	}
	if !reflect.DeepEqual(accuracy.FieldTitleCoverage, wantBreadth) {
		t.Fatalf("scope fixture breadth changed: %+v", accuracy.FieldTitleCoverage)
	}
	want := []feed.FieldDiscrepancy{
		{ExternalID: "C16209", Field: "episodeCount", Outcome: "mismatch"},
		{ExternalID: "C16209", Field: "title", Outcome: "mismatch"},
		{ExternalID: "C440816", Field: "episodeCount", Outcome: "missing"},
		{ExternalID: "C440816", Field: "title", Outcome: "mismatch"},
	}
	if review.Omitted != 0 || !reflect.DeepEqual(review.Discrepancies, want) {
		t.Fatalf("scope discrepancies changed: %+v", review)
	}
	for _, s := range []feed.Snapshot{candidate, reference} {
		events, err := feed.Releases(nil, s, now)
		if err != nil || len(events) != 0 || s.Coverage().ConfirmedEpisodeDateRows != 0 {
			t.Fatalf("historical comparison asserted a release: %+v %v", events, err)
		}
	}
}

func TestReviewedIdentityHoldoutKeepsSpecialConflictVisible(t *testing.T) {
	now := time.Date(2026, 12, 10, 4, 43, 0, 0, time.UTC)
	root := filepath.Join("..", "..", "docs", "evidence", "madb-1.2.22-identity-holdout")
	candidate, err := read(filepath.Join(root, "candidate.json"), now)
	if err != nil {
		t.Fatal(err)
	}
	reference, err := read(filepath.Join(root, "reference.json"), now)
	if err != nil {
		t.Fatal(err)
	}
	accuracy, review, err := feed.ReviewFieldAccuracy(candidate, reference, now)
	wantFields := map[string]feed.JudgedField{
		"title": {Correct: 3, Mismatch: 1}, "releaseYear": {Correct: 3, Mismatch: 1},
	}
	if err != nil || accuracy.ReviewedTitles != 4 || accuracy.MatchedTitles != 4 || !reflect.DeepEqual(accuracy.Fields, wantFields) {
		t.Fatalf("unexpected four-candidate comparison: %+v %v", accuracy, err)
	}
	want := []feed.FieldDiscrepancy{
		{ExternalID: "C10588", Field: "releaseYear", Outcome: "mismatch"},
		{ExternalID: "C10588", Field: "title", Outcome: "mismatch"},
	}
	if review.Omitted != 0 || !reflect.DeepEqual(review.Discrepancies, want) {
		t.Fatalf("the rejected identity must retain both discrepancies: %+v", review)
	}
	policyFile, err := os.Open(filepath.Join(root, "quality-policy.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer policyFile.Close()
	policy, err := feed.DecodeQualityPolicy(policyFile)
	if err != nil {
		t.Fatal(err)
	}
	runGate := func(s feed.Snapshot) feed.QualityReport {
		t.Helper()
		fields, err := feed.CompareReviewedFields(s, reference, now)
		if err != nil {
			t.Fatal(err)
		}
		report, err := feed.EvaluateQuality(policy, s.Coverage(), &fields)
		if err != nil {
			t.Fatal(err)
		}
		return report
	}
	report := runGate(candidate)
	if report.Passed || !report.EnoughCandidates {
		t.Fatalf("all four IDs exist but the proposed link must not pass: %+v", report)
	}
	for _, field := range []string{"title", "releaseYear"} {
		r := report.Accuracy[field]
		if r.Passed || r.Numerator != 3 || r.Denominator != 4 ||
			r.TitleBreadth == nil || !r.TitleBreadth.Passed {
			t.Fatalf("the %s gate must reject the mismatch, not missing breadth: %+v", field, r)
		}
	}
	candidateWithoutConflict := candidate
	candidateWithoutConflict.Titles = candidate.Titles[:len(candidate.Titles)-1]
	if r := runGate(candidateWithoutConflict); r.Passed || r.EnoughCandidates {
		t.Fatalf("dropping the rejected identity must not turn this cohort green: %+v", r)
	}
	// A self-comparison checks wiring only and is not new accuracy evidence.
	if r := runGate(reference); !r.Passed {
		t.Fatalf("the exact four reviewed values must satisfy the fixture policy: %+v", r)
	}
	for _, s := range []feed.Snapshot{candidate, reference} {
		events, err := feed.Releases(nil, s, now)
		if err != nil || len(events) != 0 {
			t.Fatalf("identity review asserted releases: %+v %v", events, err)
		}
		for _, title := range s.Titles {
			if title.MediaType != "UNKNOWN" || title.EpisodeCount != nil ||
				len(title.Episodes) != 0 || len(title.ConfirmedEpisodeDates) != 0 || title.PremierePlan != nil {
				t.Fatal("identity review asserted format, total or release evidence")
			}
		}
	}
}
