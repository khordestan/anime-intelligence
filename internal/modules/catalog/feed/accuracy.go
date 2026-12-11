package feed

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
)

type JudgedField struct {
	Correct  int `json:"correct"`
	Missing  int `json:"missing"`
	Mismatch int `json:"mismatch"`
}

// FieldTitleCoverage counts distinct exact reference IDs, not episodes.
type FieldTitleCoverage struct {
	Reviewed     int `json:"reviewed"`
	WithEvidence int `json:"withEvidence"`
	FullyCorrect int `json:"fullyCorrect"`
}

type FieldAccuracy struct {
	ReviewedTitles      int                           `json:"reviewedTitles"`
	MatchedTitles       int                           `json:"matchedTitles"`
	CandidateObservedAt time.Time                     `json:"candidateObservedAt"`
	ReferenceObservedAt time.Time                     `json:"referenceObservedAt"`
	Fields              map[string]JudgedField        `json:"fields"`
	FieldTitleCoverage  map[string]FieldTitleCoverage `json:"fieldTitleCoverage"`
}

type FieldDiscrepancy struct {
	ExternalID string `json:"externalId"`
	Field      string `json:"field"`
	Episode    int    `json:"episode,omitempty"`
	Track      string `json:"track,omitempty"`
	Outcome    string `json:"outcome"`
}

type FieldAccuracyReview struct {
	Discrepancies []FieldDiscrepancy `json:"discrepancies"`
	Omitted       int                `json:"omitted"`
}

// CompareReviewedFields scores known reference values at exact provider IDs.
// Unknown reference values leave the field unjudged. A missing candidate title
// contributes missing values for every field judged for that title.
func CompareReviewedFields(candidate, reference Snapshot, now time.Time) (FieldAccuracy, error) {
	return compareReviewedFields(candidate, reference, now, nil)
}

// ReviewFieldAccuracy includes a bounded, value-free list of discrepancies for offline review.
func ReviewFieldAccuracy(candidate, reference Snapshot, now time.Time) (FieldAccuracy, FieldAccuracyReview, error) {
	review := FieldAccuracyReview{Discrepancies: []FieldDiscrepancy{}}
	accuracy, err := compareReviewedFields(candidate, reference, now, &review)
	return accuracy, review, err
}

func compareReviewedFields(candidate, reference Snapshot, now time.Time, review *FieldAccuracyReview) (FieldAccuracy, error) {
	if candidate.Provider != reference.Provider || len(reference.Titles) == 0 ||
		candidate.Validate(now) != nil || reference.Validate(now) != nil {
		return FieldAccuracy{}, ErrInvalid
	}
	result := FieldAccuracy{
		ReviewedTitles:      len(reference.Titles),
		CandidateObservedAt: candidate.ObservedAt,
		ReferenceObservedAt: reference.ObservedAt,
		Fields:              map[string]JudgedField{},
		FieldTitleCoverage:  map[string]FieldTitleCoverage{},
	}
	byID := make(map[string]Title, len(candidate.Titles))
	for _, title := range candidate.Titles {
		byID[title.ExternalID] = title
	}
	for _, title := range reference.Titles {
		actual, found := byID[title.ExternalID]
		if found {
			result.MatchedTitles++
		}
		seen := map[string]struct{ present, allCorrect bool }{}
		score := func(key string, present, equal bool, discrepancy FieldDiscrepancy) {
			scoreField(result.Fields, key, present, equal, review, discrepancy)
			count, alreadyJudged := seen[key]
			count.present = count.present || present
			count.allCorrect = present && equal && (!alreadyJudged || count.allCorrect)
			seen[key] = count
		}
		actualFields, expectedFields := judgmentFields(actual), judgmentFields(title)
		for _, key := range slices.Sorted(maps.Keys(expectedFields)) {
			expected := expectedFields[key]
			if len(expected) != 0 {
				values := actualFields[key]
				score(key, len(values) != 0, slices.Equal(values, expected),
					FieldDiscrepancy{ExternalID: title.ExternalID, Field: key})
			}
		}
		compareEpisodeJudgments(actual.Episodes, title, score)
		compareConfirmedDateJudgments(actual.ConfirmedEpisodeDates, title, score)
		for field, judgments := range seen {
			count := result.FieldTitleCoverage[field]
			count.Reviewed++
			if judgments.present {
				count.WithEvidence++
			}
			if judgments.allCorrect {
				count.FullyCorrect++
			}
			result.FieldTitleCoverage[field] = count
		}
	}
	return result, nil
}

type judgmentScorer func(key string, present, equal bool, discrepancy FieldDiscrepancy)

// Schedule judgments match the exact provider title, episode number and track.
// The reference may judge a prediction, a confirmation, or both independently.
func compareEpisodeJudgments(candidate []Episode, reference Title, score judgmentScorer) {
	if len(reference.Episodes) == 0 {
		return
	}
	type episodeIdentity struct {
		number int
		track  string
	}
	byEpisode := make(map[episodeIdentity]Episode, len(candidate))
	for _, episode := range candidate {
		byEpisode[episodeIdentity{episode.Number, episode.Track}] = episode
	}
	for _, expected := range reference.Episodes {
		actual := byEpisode[episodeIdentity{expected.Number, expected.Track}]
		discrepancy := FieldDiscrepancy{ExternalID: reference.ExternalID, Episode: expected.Number, Track: expected.Track}
		discrepancy.Field = "scheduledAt"
		compareTimestamp(actual.ScheduledAt, expected.ScheduledAt, discrepancy, score)
		discrepancy.Field = "releasedAt"
		compareTimestamp(actual.ReleasedAt, expected.ReleasedAt, discrepancy, score)
	}
}

func compareConfirmedDateJudgments(candidate []ConfirmedEpisodeDate, reference Title, score judgmentScorer) {
	if len(reference.ConfirmedEpisodeDates) == 0 {
		return
	}
	byEpisode := make(map[int]string, len(candidate))
	for _, item := range candidate {
		byEpisode[item.Number] = item.Date
	}
	const field = "confirmedEpisodeDates"
	for _, expected := range reference.ConfirmedEpisodeDates {
		actual, present := byEpisode[expected.Number]
		score(field, present, actual == expected.Date,
			FieldDiscrepancy{ExternalID: reference.ExternalID, Field: field, Episode: expected.Number})
	}
}

func compareTimestamp(candidate, reference *time.Time, discrepancy FieldDiscrepancy, score judgmentScorer) {
	if reference != nil {
		score(discrepancy.Field+"."+discrepancy.Track, candidate != nil,
			candidate != nil && candidate.Equal(*reference), discrepancy)
	}
}

func scoreField(fields map[string]JudgedField, key string, present, equal bool, review *FieldAccuracyReview, discrepancy FieldDiscrepancy) {
	count := fields[key]
	switch {
	case !present:
		count.Missing++
		discrepancy.Outcome = "missing"
	case equal:
		count.Correct++
	default:
		count.Mismatch++
		discrepancy.Outcome = "mismatch"
	}
	fields[key] = count
	if review != nil && discrepancy.Outcome != "" {
		if len(review.Discrepancies) < 1000 {
			review.Discrepancies = append(review.Discrepancies, discrepancy)
		} else {
			review.Omitted++
		}
	}
}

func judgmentFields(title Title) map[string][]string {
	values := map[string][]string{
		"genres":           normalizedJudgmentLabels(title.Genres),
		"demographics":     normalizedJudgmentLabels(title.Demographics),
		"studios":          normalizedJudgmentLabels(title.Studios),
		"themes":           normalizedJudgmentLabels(title.Themes),
		"staffCredits":     normalizedJudgmentCredits(title.StaffCredits),
		"characterCredits": normalizedJudgmentCredits(title.CharacterCredits),
	}
	for key, value := range map[string]string{
		"title": title.Title, "nativeTitle": title.NativeTitle,
		"mediaType": title.MediaType, "status": title.Status, "season": title.Season,
	} {
		if value = strings.TrimSpace(value); value != "" && (value != "UNKNOWN" || (key != "mediaType" && key != "status")) {
			values[key] = []string{value}
		}
	}
	if title.SeasonNumber > 0 {
		values["seasonNumber"] = []string{strconv.Itoa(int(title.SeasonNumber))}
	}
	if title.PartNumber > 0 {
		values["partNumber"] = []string{strconv.Itoa(int(title.PartNumber))}
	}
	if title.ReleaseYear != 0 {
		values["releaseYear"] = []string{strconv.Itoa(title.ReleaseYear)}
	}
	if title.EpisodeCount != nil {
		values["episodeCount"] = []string{strconv.Itoa(*title.EpisodeCount)}
	}
	return values
}

func normalizedJudgmentLabels(labels []string) []string {
	values := make([]string, len(labels))
	for i, label := range labels {
		values[i] = strings.ToLower(strings.TrimSpace(label))
	}
	slices.Sort(values)
	return values
}

// Validation excludes NUL from both labels, so the separator preserves the pair.
func normalizedJudgmentCredits(credits []Credit) []string {
	values := make([]string, len(credits))
	for i, credit := range credits {
		values[i] = strings.ToLower(credit.Name) + "\x00" + strings.ToLower(credit.Role)
	}
	slices.Sort(values)
	return values
}
