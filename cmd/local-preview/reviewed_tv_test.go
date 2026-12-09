package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
)

func TestReviewedTVPreviewUsesRegularInstallmentTotalsOnly(t *testing.T) {
	now := time.Date(2026, 12, 9, 2, 0, 0, 0, time.UTC)
	raw, err := os.ReadFile(filepath.Join("..", "..", reviewedTVFixture))
	if err != nil {
		t.Fatal(err)
	}
	s, err := decodeReviewedTV(bytes.NewReader(raw), now)
	if err != nil {
		t.Fatal(err)
	}
	totals := map[string]int{"C10296": 220, "C10997": 366, "C12499": 25, "C15838": 12,
		"C12663": 26, "C8806": 46, "C9249": 26}
	for _, title := range s.Titles {
		if total := totals[title.ExternalID]; total == 0 || total != *title.EpisodeCount {
			t.Fatalf("unexpected regular-TV total for %s: %v", title.ExternalID, title.EpisodeCount)
		}
	}
	for name, modify := range map[string]func(*feed.Title){
		"alternate broadcast": func(t *feed.Title) { t.ExternalID = "C9604" },
		"duplicate scope":     func(t *feed.Title) { t.ExternalID = "C10997" },
		"aired dates": func(t *feed.Title) {
			t.ConfirmedEpisodeDates = []feed.ConfirmedEpisodeDate{{Number: 1, Date: "2002-10-03", Reference: "https://example.test/preview"}}
		},
		"availability": func(t *feed.Title) {
			t.Episodes = []feed.Episode{{Number: 1, Track: "SUB", ReleasedAt: &now}}
		},
		"current status": func(t *feed.Title) { t.Status = "RELEASING" },
	} {
		t.Run(name, func(t *testing.T) {
			var candidate feed.Snapshot
			if err := json.Unmarshal(raw, &candidate); err != nil {
				t.Fatal(err)
			}
			modify(&candidate.Titles[0])
			b, err := json.Marshal(candidate)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := decodeReviewedTV(bytes.NewReader(b), now); err == nil {
				t.Fatal("out-of-scope fixture should fail before import")
			}
		})
	}
}
