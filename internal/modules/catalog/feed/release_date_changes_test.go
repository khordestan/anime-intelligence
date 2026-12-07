package feed

import (
	"reflect"
	"testing"
	"time"
)

func TestConfirmedEpisodeDateChangesMatchPartialPrimaryImport(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	const source = "https://example.test/release"
	first := ConfirmedEpisodeDate{Number: 1, Date: "2026-11-18", Reference: source}
	second := ConfirmedEpisodeDate{Number: 2, Date: "2026-11-19", Reference: source}
	third := ConfirmedEpisodeDate{Number: 3, Date: "2026-11-20", Reference: source}
	fourth := ConfirmedEpisodeDate{Number: 4, Date: "2026-11-21", Reference: source}
	addition := ConfirmedEpisodeDate{Number: 5, Date: "2026-11-22", Reference: source}
	corrected := first
	corrected.Date = "2026-11-17"
	newSource := third
	newSource.Reference += "#episode-3"
	previous := Snapshot{Version: 1, Provider: "synthetic", ObservedAt: now.Add(-time.Hour), Titles: []Title{
		{ExternalID: "one", Title: "Synthetic title", MediaType: "TV", Status: "FINISHED", ConfirmedEpisodeDates: []ConfirmedEpisodeDate{first, second, third, fourth}},
		{ExternalID: "omitted", Title: "Synthetic omitted title", MediaType: "TV", Status: "FINISHED", ConfirmedEpisodeDates: []ConfirmedEpisodeDate{first}},
	}}
	next := Snapshot{Version: 1, Provider: "synthetic", ObservedAt: now, Titles: []Title{
		{ExternalID: "one", Title: "Synthetic title", MediaType: "TV", Status: "FINISHED", ConfirmedEpisodeDates: []ConfirmedEpisodeDate{addition, corrected, fourth, newSource}},
	}}
	got, err := ConfirmedEpisodeDateChanges(&previous, next, now)
	want := []ConfirmedEpisodeDateChange{
		{ExternalID: "one", Number: 1, Previous: &first, Current: &corrected},
		{ExternalID: "one", Number: 2, Previous: &second},
		{ExternalID: "one", Number: 3, Previous: &third, Current: &newSource},
		{ExternalID: "one", Number: 5, Current: &addition},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected preview: %+v %v", got, err)
	}
	got, err = ConfirmedEpisodeDateChanges(nil, next, now)
	if err != nil || len(got) != 4 || got[0].Previous != nil || got[0].Current == nil || *got[0].Current != corrected {
		t.Fatalf("unexpected first snapshot preview: %+v %v", got, err)
	}
	if _, err := ConfirmedEpisodeDateChanges(&next, next, now); err == nil {
		t.Fatal("accepted a baseline with the same observation time")
	}
}
