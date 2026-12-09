package feed

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestQualityGateSeparatesPresenceJudgmentsAndMissingValues(t *testing.T) {
	policy, err := DecodeQualityPolicy(strings.NewReader(`{"version":1,"minTitles":2,"presence":{"seasonNumber":0.5},
	"accuracy":{"partNumber":{"minJudgments":2,"minCorrectRate":0.5},"demographics":{"minJudgments":1,"minCorrectRate":1}}}`))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	candidate := Snapshot{Version: 1, Provider: "synthetic", ObservedAt: now, Titles: []Title{
		{ExternalID: "a", Title: "Synthetic A", MediaType: "TV", Status: "UNKNOWN", SeasonNumber: 2, PartNumber: 1},
		{ExternalID: "b", Title: "Synthetic B", MediaType: "TV", Status: "UNKNOWN", Demographics: []string{"Synthetic demographic"}},
	}}
	reference := candidate
	reference.Titles = append([]Title(nil), candidate.Titles...)
	reference.Titles[1].SeasonNumber = 2
	reference.Titles[1].PartNumber = 2
	accuracy, err := CompareReviewedFields(candidate, reference, now)
	if err != nil {
		t.Fatal(err)
	}
	out, err := EvaluateQuality(policy, candidate.Coverage(), &accuracy)
	if err != nil || !out.Passed || !out.EnoughCandidates || out.Presence["seasonNumber"].Numerator != 1 ||
		out.Accuracy["partNumber"].Numerator != 1 || out.Accuracy["partNumber"].Denominator != 2 ||
		out.Accuracy["demographics"].Denominator != 1 {
		t.Fatalf("quality: %+v, err=%v", out, err)
	}

	delete(accuracy.Fields, "demographics")
	out, err = EvaluateQuality(policy, candidate.Coverage(), &accuracy)
	if err != nil || out.Passed || out.Accuracy["demographics"].Passed || out.Accuracy["demographics"].Rate != nil {
		t.Fatalf("no judgments must fail: %+v, err=%v", out, err)
	}
	if _, err = EvaluateQuality(policy, candidate.Coverage(), nil); err == nil {
		t.Fatal("accepted an accuracy policy without judgments")
	}
	policy.Presence["seasonNumber"] = nil
	if _, err = EvaluateQuality(policy, candidate.Coverage(), &accuracy); err == nil {
		t.Fatal("accepted a null threshold")
	}
}

func TestCreditQualityMatchesCompletePairs(t *testing.T) {
	policy, err := DecodeQualityPolicy(strings.NewReader(`{"version":1,"minTitles":2,"presence":{"staffCredits":1,"characterCredits":0.5},
	"accuracy":{"staffCredits":{"minJudgments":2,"minCorrectRate":0.5},"characterCredits":{"minJudgments":2,"minCorrectRate":0.5}}}`))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	candidate := Snapshot{Version: 1, Provider: "synthetic", ObservedAt: now, Titles: []Title{
		{ExternalID: "a", Title: "Synthetic A", MediaType: "TV", Status: "UNKNOWN",
			StaffCredits:     []Credit{{"Person One", "Director"}, {"Person Two", "Writer"}},
			CharacterCredits: []Credit{{"Character One", "Lead"}}},
		{ExternalID: "b", Title: "Synthetic B", MediaType: "TV", Status: "UNKNOWN",
			StaffCredits: []Credit{{"Person One", "Writer"}, {"Person Two", "Director"}}},
	}}
	reference := candidate
	reference.Titles = append([]Title(nil), candidate.Titles...)
	reference.Titles[0].StaffCredits = []Credit{{"person two", "writer"}, {"PERSON ONE", "DIRECTOR"}}
	reference.Titles[1].StaffCredits = candidate.Titles[0].StaffCredits
	reference.Titles[1].CharacterCredits = []Credit{{"Character Two", "Supporting"}}
	accuracy, err := CompareReviewedFields(candidate, reference, now)
	if err != nil {
		t.Fatal(err)
	}
	if accuracy.Fields["staffCredits"] != (JudgedField{Correct: 1, Mismatch: 1}) ||
		accuracy.Fields["characterCredits"] != (JudgedField{Correct: 1, Missing: 1}) {
		t.Fatalf("unexpected credit judgments: %+v", accuracy.Fields)
	}
	result, err := EvaluateQuality(policy, candidate.Coverage(), &accuracy)
	if err != nil || !result.Passed || result.Presence["staffCredits"].Numerator != 2 ||
		result.Presence["characterCredits"].Numerator != 1 || result.Accuracy["staffCredits"].Denominator != 2 {
		t.Fatalf("unexpected credit quality: %+v, %v", result, err)
	}
}

func TestReviewedEpisodeAccuracyUsesExactTitleEpisodeAndTrack(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	release := now.Add(-time.Hour)
	sameInstant := release.In(time.FixedZone("Fixture offset", -4*60*60))
	later := release.Add(time.Minute)
	candidate := Snapshot{Version: 1, Provider: "synthetic", ObservedAt: now, Titles: []Title{
		{ExternalID: "known", Title: "Synthetic known", MediaType: "TV", Status: "UNKNOWN", Episodes: []Episode{
			{Number: 1, Track: "SUB", ScheduledAt: &sameInstant, ReleasedAt: &later},
			{Number: 1, Track: "DUB", ReleasedAt: &sameInstant},
			{Number: 2, Track: "SUB", ScheduledAt: &later},
			{Number: 3, Track: "SUB", ReleasedAt: &sameInstant},
		}},
	}}
	reference := Snapshot{Version: 1, Provider: "synthetic", ObservedAt: now, Titles: []Title{
		{ExternalID: "known", Title: "Synthetic known", MediaType: "TV", Status: "UNKNOWN", Episodes: []Episode{
			{Number: 1, Track: "SUB", ScheduledAt: &release, ReleasedAt: &release},
			{Number: 1, Track: "DUB", ReleasedAt: &release},
			{Number: 2, Track: "SUB", ReleasedAt: &release},
			{Number: 3, Track: "RAW", ReleasedAt: &release},
		}},
		{ExternalID: "missing", Title: "Synthetic missing", MediaType: "TV", Status: "UNKNOWN", Episodes: []Episode{
			{Number: 1, Track: "SUB", ReleasedAt: &release},
		}},
	}}
	accuracy, review, err := ReviewFieldAccuracy(candidate, reference, now)
	if err != nil {
		t.Fatal(err)
	}
	wantReview := []FieldDiscrepancy{
		{ExternalID: "known", Field: "releasedAt", Episode: 1, Track: "SUB", Outcome: "mismatch"},
		{ExternalID: "known", Field: "releasedAt", Episode: 2, Track: "SUB", Outcome: "missing"},
		{ExternalID: "known", Field: "releasedAt", Episode: 3, Track: "RAW", Outcome: "missing"},
		{ExternalID: "missing", Field: "mediaType", Outcome: "missing"},
		{ExternalID: "missing", Field: "title", Outcome: "missing"},
		{ExternalID: "missing", Field: "releasedAt", Episode: 1, Track: "SUB", Outcome: "missing"},
	}
	if !slices.Equal(review.Discrepancies, wantReview) || review.Omitted != 0 {
		t.Fatalf("unexpected discrepancies: %+v", review)
	}

	for key, want := range map[string]JudgedField{
		"scheduledAt.SUB": {Correct: 1},
		"releasedAt.SUB":  {Mismatch: 1, Missing: 2},
		"releasedAt.DUB":  {Correct: 1},
		"releasedAt.RAW":  {Missing: 1},
	} {
		if accuracy.Fields[key] != want {
			t.Fatalf("%s judgments = %+v, want %+v", key, accuracy.Fields[key], want)
		}
	}
	policy, err := DecodeQualityPolicy(strings.NewReader(`{"version":1,"minTitles":1,"accuracy":{
		"releasedAt.DUB":{"minJudgments":1,"minCorrectRate":1},"releasedAt.SUB":{"minJudgments":3,"minCorrectRate":0.5}}}`))
	if err != nil {
		t.Fatal(err)
	}
	result, err := EvaluateQuality(policy, candidate.Coverage(), &accuracy)
	if err != nil || result.Passed || !result.Accuracy["releasedAt.DUB"].Passed || result.Accuracy["releasedAt.SUB"].Denominator != 3 {
		t.Fatalf("unexpected episode quality: %+v, %v", result, err)
	}
}

func TestQualityGateChecksOptInObservationSkew(t *testing.T) {
	policy, err := DecodeQualityPolicy(strings.NewReader(`{
		"version":1,"minTitles":1,"maxObservationSkewSeconds":300,
		"accuracy":{"status":{"minJudgments":1,"minCorrectRate":1}}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 1, 16, 0, 0, 0, time.UTC)
	snapshot := Snapshot{Version: 1, Provider: "synthetic", ObservedAt: now.Add(-time.Hour), Titles: []Title{
		{ExternalID: "one", Title: "Synthetic installment", MediaType: "TV", Status: "RELEASING"},
	}}
	for _, tc := range []struct {
		name  string
		delta time.Duration
		pass  bool
	}{
		{"same instant, different zone", 0, true},
		{"at the inclusive cutoff", 5 * time.Minute, true},
		{"over the cutoff", 5*time.Minute + time.Microsecond, false},
		{"reference older than candidate", -10 * time.Minute, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reference := snapshot
			reference.ObservedAt = snapshot.ObservedAt.Add(tc.delta).In(time.FixedZone("Fixture", 9*60*60))
			scored, err := CompareReviewedFields(snapshot, reference, now)
			if err != nil {
				t.Fatal(err)
			}
			report, err := EvaluateQuality(policy, snapshot.Coverage(), &scored)
			if err != nil || report.Passed != tc.pass || !report.Accuracy["status"].Passed ||
				report.ObservationSkew == nil || report.ObservationSkew.Passed != tc.pass ||
				report.ObservationSkew.Seconds != tc.delta.Abs().Seconds() || report.ObservationSkew.MaxSeconds != 300 {
				t.Fatalf("unexpected report: %+v %v", report, err)
			}
		})
	}
	if _, err := EvaluateQuality(policy, snapshot.Coverage(), nil); err == nil {
		t.Fatal("accepted a skew threshold without a reference")
	}
	ref := FieldAccuracy{CandidateObservedAt: now}
	if _, err := EvaluateQuality(policy, snapshot.Coverage(), &ref); err == nil {
		t.Fatal("accepted missing reference observation time")
	}
	ref.ReferenceObservedAt = now.In(time.FixedZone("Another zone", -5*60*60))
	ref.Fields = map[string]JudgedField{"status": {Correct: 1}}
	for _, invalid := range []int{-1, 366*24*60*60 + 1} {
		policy.MaxObservationSkewSeconds = &invalid
		if _, err := EvaluateQuality(policy, snapshot.Coverage(), &ref); err == nil {
			t.Fatalf("accepted out-of-range threshold %d", invalid)
		}
	}
	zero := 0
	policy.MaxObservationSkewSeconds = &zero
	report, err := EvaluateQuality(policy, snapshot.Coverage(), &ref)
	if err != nil || !report.Passed || report.ObservationSkew == nil || !report.ObservationSkew.Passed {
		t.Fatalf("zero threshold must accept the same instant: %+v %v", report, err)
	}
}
