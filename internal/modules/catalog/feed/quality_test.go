package feed

import (
	"reflect"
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

func TestQualityGateRequiresDistinctTitlesWithEvidence(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	release := now.Add(-time.Hour)
	wrongDay := release.Add(-24 * time.Hour)
	const field = "releasedAt.SUB"
	const dateField = "confirmedEpisodeDates"
	const url = "https://example.test/independent-record"
	episodes := []Episode{
		{Number: 1, Track: "SUB", ReleasedAt: &release},
		{Number: 2, Track: "SUB", ReleasedAt: &release},
		{Number: 3, Track: "SUB", ReleasedAt: &release},
		{Number: 4, Track: "SUB", ReleasedAt: &release},
	}
	date := ConfirmedEpisodeDate{Number: 1, Date: "2026-12-09", Reference: url}
	reference := Snapshot{Version: 1, Provider: "synthetic", ObservedAt: now, Titles: []Title{
		{ExternalID: "one", Title: "Synthetic original", MediaType: "TV", Status: "FINISHED", Episodes: episodes, ConfirmedEpisodeDates: []ConfirmedEpisodeDate{
			date, {Number: 2, Date: date.Date, Reference: url},
		}},
		{ExternalID: "two", Title: "Synthetic sequel", MediaType: "TV", Status: "FINISHED", Episodes: episodes[:1], ConfirmedEpisodeDates: []ConfirmedEpisodeDate{date}},
		{ExternalID: "missing", Title: "Synthetic third season", MediaType: "TV", Status: "FINISHED", Episodes: episodes[:1]},
	}}
	candidate := Snapshot{Version: 1, Provider: "synthetic", ObservedAt: now, Titles: []Title{
		reference.Titles[0],
		{ExternalID: "two", Title: "Synthetic sequel", MediaType: "TV", Status: "FINISHED", Episodes: []Episode{{Number: 1, Track: "DUB", ReleasedAt: &release}}},
		{ExternalID: "elsewhere", Title: "Synthetic third season", MediaType: "TV", Status: "FINISHED", Episodes: episodes[:1], ConfirmedEpisodeDates: []ConfirmedEpisodeDate{date}},
	}}
	policy, err := DecodeQualityPolicy(strings.NewReader(`{
		"version":1,"minTitles":3,"accuracy":{
			"releasedAt.SUB":{"minJudgments":6,"minCorrectRate":0.65},
			"confirmedEpisodeDates":{"minJudgments":3,"minCorrectRate":0.65}
		}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	compare := func() FieldAccuracy {
		t.Helper()
		accuracy, review, err := ReviewFieldAccuracy(candidate, reference, now)
		var episodeDiscrepancies int
		for _, d := range review.Discrepancies {
			if d.Field == "releasedAt" || d.Field == dateField {
				episodeDiscrepancies++
			}
		}
		if err != nil || episodeDiscrepancies != 3 {
			t.Fatalf("unexpected discrepancies: %+v %v", review, err)
		}
		ordinary, err := CompareReviewedFields(candidate, reference, now)
		if err != nil || !reflect.DeepEqual(accuracy, ordinary) {
			t.Fatalf("discrepancy toggle changed scoring: %v", err)
		}
		return accuracy
	}
	got := compare()
	if got.FieldTitleCoverage[field] != (FieldTitleCoverage{Reviewed: 3, WithEvidence: 1, FullyCorrect: 1}) ||
		got.FieldTitleCoverage[dateField] != (FieldTitleCoverage{Reviewed: 2, WithEvidence: 1, FullyCorrect: 1}) ||
		got.FieldTitleCoverage["releasedAt.DUB"] != (FieldTitleCoverage{}) {
		t.Fatalf("incorrect exact per-field/track breadth: %+v", got.FieldTitleCoverage)
	}
	legacy, err := EvaluateQuality(policy, candidate.Coverage(), &got)
	if err != nil || !legacy.Passed || legacy.Accuracy[field].TitleBreadth != nil {
		t.Fatalf("legacy accuracy policy changed: %+v %v", legacy, err)
	}
	minimum := 2
	rule := policy.Accuracy[field]
	rule.MinTitlesWithEvidence = &minimum
	policy.Accuracy[field] = rule
	blocked, err := EvaluateQuality(policy, candidate.Coverage(), &got)
	r := blocked.Accuracy[field]
	if err != nil || blocked.Passed || r.Passed || r.Numerator != 4 || r.Denominator != 6 ||
		r.TitleBreadth == nil || *r.TitleBreadth != (TitleBreadthResult{Reviewed: 3, WithEvidence: 1, Minimum: 2, Passed: false}) ||
		!blocked.Accuracy[dateField].Passed {
		t.Fatalf("a long single title supplied false breadth: %+v %v", blocked, err)
	}

	// A present but incorrect SUB judgment covers the exact second title;
	// it remains a mismatch, while the unrelated same-name title stays missing.
	candidate.Titles[1].Episodes = append(candidate.Titles[1].Episodes, Episode{Number: 1, Track: "SUB", ReleasedAt: &wrongDay})
	got = compare()
	enough, err := EvaluateQuality(policy, candidate.Coverage(), &got)
	r = enough.Accuracy[field]
	if err != nil || !enough.Passed || r.TitleBreadth == nil || r.TitleBreadth.WithEvidence != 2 ||
		got.Fields[field] != (JudgedField{Correct: 4, Mismatch: 1, Missing: 1}) {
		t.Fatalf("exact second title did not satisfy breadth independently from its accuracy: %+v %+v %v", enough, got, err)
	}
	for _, invalid := range []int{0, -1, 10001} {
		minimum = invalid
		if _, err := EvaluateQuality(policy, candidate.Coverage(), &got); err == nil {
			t.Fatalf("bad breadth threshold accepted: %d", invalid)
		}
	}
}

func TestQualityGateRequiresFullyCorrectReviewedTitles(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	release := now.Add(-24 * time.Hour)
	wrong := release.Add(time.Minute)
	longRun := make([]Episode, 24)
	for i := range longRun {
		longRun[i] = Episode{Number: i + 1, Track: "SUB", ReleasedAt: &release}
	}
	shortRun := []Episode{
		{Number: 1, Track: "SUB", ReleasedAt: &release},
		{Number: 2, Track: "SUB", ReleasedAt: &release},
		{Number: 1, Track: "DUB", ReleasedAt: &release},
	}
	reference := Snapshot{Version: 1, Provider: "synthetic", ObservedAt: now, Titles: []Title{
		{ExternalID: "long", Title: "Synthetic original", MediaType: "TV", Status: "FINISHED", Episodes: longRun},
		{ExternalID: "short", Title: "Synthetic returning season", MediaType: "TV", Status: "FINISHED", Episodes: shortRun},
		{ExternalID: "missing", Title: "Synthetic missing installment", MediaType: "TV", Status: "FINISHED", Episodes: shortRun[:1]},
		{ExternalID: "unjudged", Title: "Synthetic announced installment", MediaType: "TV", Status: "ANNOUNCED"},
	}}
	candidate := reference
	candidate.Titles = []Title{reference.Titles[0], reference.Titles[1], reference.Titles[3]}
	candidate.Titles[1].Episodes = slices.Clone(shortRun)
	// The first SUB episode is wrong even though the
	// later episode and the other track match.
	candidate.Titles[1].Episodes[0].ReleasedAt = &wrong
	const field, otherTrack = "releasedAt.SUB", "releasedAt.DUB"
	policy, err := DecodeQualityPolicy(strings.NewReader(`{
		"version":1,"minTitles":3,"accuracy":{
			"releasedAt.SUB":{"minJudgments":27,"minCorrectRate":0.9,"minTitlesWithEvidence":2},
			"releasedAt.DUB":{"minJudgments":1,"minCorrectRate":1,"minFullyCorrectTitleRate":1}
		}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	check := func(candidate Snapshot) (FieldAccuracy, QualityReport) {
		t.Helper()
		accuracy, err := CompareReviewedFields(candidate, reference, now)
		if err != nil {
			t.Fatal(err)
		}
		report, err := EvaluateQuality(policy, candidate.Coverage(), &accuracy)
		if err != nil {
			t.Fatal(err)
		}
		return accuracy, report
	}
	accuracy, legacy := check(candidate)
	if !legacy.Passed || legacy.Accuracy[field].FullyCorrectTitles != nil ||
		accuracy.Fields[field] != (JudgedField{Correct: 25, Mismatch: 1, Missing: 1}) ||
		accuracy.FieldTitleCoverage[field] != (FieldTitleCoverage{Reviewed: 3, WithEvidence: 2, FullyCorrect: 1}) ||
		accuracy.FieldTitleCoverage[otherTrack] != (FieldTitleCoverage{Reviewed: 1, WithEvidence: 1, FullyCorrect: 1}) {
		t.Fatalf("unexpected legacy result: %+v %+v", accuracy, legacy)
	}

	rule := policy.Accuracy[field]
	bound := 0.75
	rule.MinFullyCorrectTitleRate = &bound
	policy.Accuracy[field] = rule
	_, blocked := check(candidate)
	r := blocked.Accuracy[field]
	rc := r.FullyCorrectTitles
	if blocked.Passed || r.Passed || r.Rate == nil || *r.Rate < 0.9 || r.TitleBreadth == nil || !r.TitleBreadth.Passed ||
		rc == nil || rc.Reviewed != 3 || rc.FullyCorrect != 1 || rc.Rate == nil || *rc.Rate != 1.0/3 || rc.MinimumRate != 0.75 || rc.Passed ||
		!blocked.Accuracy[otherTrack].Passed {
		t.Fatalf("long series masked failures on other titles: %+v %+v", r, rc)
	}
	_, corrected := check(reference)
	if !corrected.Passed || !corrected.Accuracy[field].FullyCorrectTitles.Passed ||
		*corrected.Accuracy[field].FullyCorrectTitles.Rate != 1 {
		t.Fatalf("fully correct reference did not pass: %+v", corrected)
	}
	for _, invalid := range []float64{-0.01, 1.01} {
		bound = invalid
		if _, err := EvaluateQuality(policy, candidate.Coverage(), &accuracy); err == nil {
			t.Fatalf("accepted out-of-range minimum: %v", invalid)
		}
	}
	bound = 0
	delete(accuracy.FieldTitleCoverage, field)
	absent, err := EvaluateQuality(policy, candidate.Coverage(), &accuracy)
	if err != nil || absent.Passed || absent.Accuracy[field].FullyCorrectTitles.Rate != nil {
		t.Fatalf("zero threshold with no scored titles should not pass: %+v %v", absent, err)
	}
}
