package feed

import (
	"cmp"
	"slices"
	"time"
)

type ConfirmedEpisodeDateChange struct {
	ExternalID string                `json:"externalId"`
	Number     int                   `json:"number"`
	Previous   *ConfirmedEpisodeDate `json:"previous,omitempty"`
	Current    *ConfirmedEpisodeDate `json:"current,omitempty"`
}

// ConfirmedEpisodeDateChanges compares evidence on titles supplied in the next
// snapshot. An omitted title keeps its primary observation on partial imports.
func ConfirmedEpisodeDateChanges(previous *Snapshot, next Snapshot, now time.Time) ([]ConfirmedEpisodeDateChange, error) {
	if err := validateSnapshotPair(previous, next, now); err != nil {
		return nil, err
	}
	priorTitles := make(map[string][]ConfirmedEpisodeDate)
	if previous != nil {
		for _, title := range previous.Titles {
			priorTitles[title.ExternalID] = title.ConfirmedEpisodeDates
		}
	}
	changes := []ConfirmedEpisodeDateChange{}
	for _, title := range next.Titles {
		priorDates := priorTitles[title.ExternalID]
		byEpisode := make(map[int]ConfirmedEpisodeDate, len(priorDates))
		for _, item := range priorDates {
			byEpisode[item.Number] = item
		}
		for _, current := range title.ConfirmedEpisodeDates {
			prior, found := byEpisode[current.Number]
			delete(byEpisode, current.Number)
			change := ConfirmedEpisodeDateChange{ExternalID: title.ExternalID, Number: current.Number, Current: &current}
			switch {
			case !found:
				changes = append(changes, change)
			case prior != current:
				change.Previous = &prior
				changes = append(changes, change)
			}
		}
		for number, prior := range byEpisode {
			changes = append(changes, ConfirmedEpisodeDateChange{ExternalID: title.ExternalID, Number: number, Previous: &prior})
		}
	}
	slices.SortFunc(changes, func(a, b ConfirmedEpisodeDateChange) int {
		if order := cmp.Compare(a.ExternalID, b.ExternalID); order != 0 {
			return order
		}
		return cmp.Compare(a.Number, b.Number)
	})
	return changes, nil
}
