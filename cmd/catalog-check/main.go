// catalog-check validates an offline catalog feed and previews release events.
// It never writes the database or sends notifications.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
)

func read(path string, now time.Time) (feed.Snapshot, error) {
	f, err := os.Open(path)
	if err != nil {
		return feed.Snapshot{}, feed.ErrInvalid
	}
	defer f.Close()
	return feed.Decode(f, now)
}

var (
	errQuality         = errors.New("catalog quality thresholds were not met")
	errReviewReference = errors.New("-review-discrepancies requires -reference")
)

func run() error {
	input := flag.String("input", "", "Snapshot JSON file (required)")
	baseline := flag.String("previous", "", "Optional previous snapshot JSON file")
	referencePath := flag.String("reference", "", "independent reviewed snapshot for field accuracy scoring")
	reviewDiscrepancies := flag.Bool("review-discrepancies", false, "include offline review details (requires -reference)")
	policyPath := flag.String("quality-policy", "", "optional offline field quality policy JSON file")
	coverage := flag.Bool("coverage", false, "report aggregate field and schedule presence for the snapshot")
	changes := flag.Bool("schedule-changes", false, "preview schedule moves between the supplied snapshots")
	dateChanges := flag.Bool("confirmed-date-changes", false, "preview added, corrected or removed calendar date evidence")
	flag.Parse()
	if *reviewDiscrepancies && *referencePath == "" {
		return errReviewReference
	}
	now := time.Now().UTC()
	next, err := read(*input, now)
	if err != nil {
		return err
	}
	var previous *feed.Snapshot
	if *baseline != "" {
		s, err := read(*baseline, now)
		if err != nil {
			return err
		}
		previous = &s
	}
	events, err := feed.Releases(previous, next, now)
	if err != nil {
		return err
	}
	var report *feed.SnapshotCoverage
	if *coverage || *policyPath != "" {
		counts := next.Coverage()
		report = &counts
	}
	var accuracy *feed.FieldAccuracy
	var review *feed.FieldAccuracyReview
	if *referencePath != "" {
		reference, err := read(*referencePath, now)
		if err != nil {
			return err
		}
		var scored feed.FieldAccuracy
		if *reviewDiscrepancies {
			var details feed.FieldAccuracyReview
			scored, details, err = feed.ReviewFieldAccuracy(next, reference, now)
			review = &details
		} else {
			scored, err = feed.CompareReviewedFields(next, reference, now)
		}
		if err != nil {
			return err
		}
		accuracy = &scored
	}
	var scheduleChanges *[]feed.ScheduleChange
	if *changes {
		moves, err := feed.ScheduleChanges(previous, next, now)
		if err != nil {
			return err
		}
		scheduleChanges = &moves
	}
	var confirmedDateChanges *[]feed.ConfirmedEpisodeDateChange
	if *dateChanges {
		dates, err := feed.ConfirmedEpisodeDateChanges(previous, next, now)
		if err != nil {
			return err
		}
		confirmedDateChanges = &dates
	}
	var quality *feed.QualityReport
	if *policyPath != "" {
		policyFile, err := os.Open(*policyPath)
		if err != nil {
			return feed.ErrInvalid
		}
		defer policyFile.Close()
		policy, err := feed.DecodeQualityPolicy(policyFile)
		if err != nil {
			return err
		}
		qualityResult, err := feed.EvaluateQuality(policy, *report, accuracy)
		if err != nil {
			return err
		}
		quality = &qualityResult
	}
	if err := json.NewEncoder(os.Stdout).Encode(struct {
		Titles               int                                `json:"titles"`
		Events               []feed.Event                       `json:"events"`
		Coverage             *feed.SnapshotCoverage             `json:"coverage,omitempty"`
		ScheduleChanges      *[]feed.ScheduleChange             `json:"scheduleChanges,omitempty"`
		ConfirmedDateChanges *[]feed.ConfirmedEpisodeDateChange `json:"confirmedDateChanges,omitempty"`
		Accuracy             *feed.FieldAccuracy                `json:"accuracy,omitempty"`
		AccuracyReview       *feed.FieldAccuracyReview          `json:"accuracyReview,omitempty"`
		Quality              *feed.QualityReport                `json:"quality,omitempty"`
	}{len(next.Titles), events, report, scheduleChanges, confirmedDateChanges, accuracy, review, quality}); err != nil {
		return err
	}
	if quality != nil && !quality.Passed {
		return errQuality
	}
	return nil
}

func main() {
	if err := run(); errors.Is(err, errQuality) || errors.Is(err, errReviewReference) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	} else if err != nil {
		fmt.Fprintln(os.Stderr, "catalog validation failed")
		os.Exit(1)
	}
}
