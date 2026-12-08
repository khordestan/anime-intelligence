package catalogsync

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
	"github.com/khordestan/anime-intelligence/internal/providers/shoboi"
)

func TestShoboiRejectsMetadataAndReleasePromotionBeforeDatabase(t *testing.T) {
	now := time.Now().UTC()
	stamp := now.Add(-time.Hour)
	for _, entry := range []struct {
		track   string
		release *time.Time
		opts    ImportOptions
	}{
		{track: "UNKNOWN"},
		{track: "UNKNOWN", opts: ImportOptions{SchedulesOnly: true, ScheduleChangeEvents: true}},
		{track: "UNKNOWN", release: &stamp, opts: ImportOptions{SchedulesOnly: true}},
		{track: "SUB", opts: ImportOptions{SchedulesOnly: true}},
	} {
		s := feed.Snapshot{Version: 1, Provider: shoboi.Provider, ObservedAt: now, Titles: []feed.Title{
			{ExternalID: "3300", Title: "Synthetic title", MediaType: "UNKNOWN", Status: "UNKNOWN",
				Episodes: []feed.Episode{{Number: 1, Track: entry.track, ScheduledAt: &stamp, ReleasedAt: entry.release}}},
		}}
		if s.Validate(now) != nil {
			t.Fatal("test requires a valid neutral feed")
		}
		if _, err := ImportWithOptions(context.Background(), nil, s, now, entry.opts); !errors.Is(err, feed.ErrInvalid) {
			t.Fatalf("unsafe Shoboi import: %v", err)
		}
	}
}
