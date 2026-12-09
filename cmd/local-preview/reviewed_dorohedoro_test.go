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

func TestDorohedoroPreviewAllowsReviewedDaysNotReleaseObservations(t *testing.T) {
	now := time.Date(2026, 12, 9, 3, 0, 0, 0, time.UTC)
	raw, err := os.ReadFile(filepath.Join("..", "..", doroFixture))
	if err != nil {
		t.Fatal(err)
	}
	s, err := decodeDoroRehearsal(bytes.NewReader(raw), now)
	if err != nil || len(s.Titles) != 3 {
		t.Fatal("reviewed franchise could not load", err)
	}
	wantDays := []string{"2026-04-01", "2026-04-01", "2026-04-01", "2026-04-08", "2026-04-15",
		"2026-04-22", "2026-04-29", "2026-05-06", "2026-05-13", "2026-05-20", "2026-05-27"}
	if got := s.Titles[1].ConfirmedEpisodeDates; len(got) != len(wantDays) {
		t.Fatalf("expected all 11 exact past dates, got %d", len(got))
	} else {
		for i, date := range got {
			if date.Number != i+1 || date.Date != wantDays[i] {
				t.Fatalf("episode %d: unexpected date %+v", i+1, date)
			}
		}
	}
	for name, modify := range map[string]func(*feed.Snapshot){
		"season one date spill": func(s *feed.Snapshot) {
			s.Titles[0].ConfirmedEpisodeDates = []feed.ConfirmedEpisodeDate{s.Titles[1].ConfirmedEpisodeDates[0]}
		},
		"switch to invented hours": func(s *feed.Snapshot) {
			s.Titles[1].Episodes = []feed.Episode{{Number: 6, Track: "SUB", ReleasedAt: &now}}
		},
		"premiere screening mixed with release": func(s *feed.Snapshot) {
			s.Titles[1].ConfirmedEpisodeDates[0].Reference = "https://dorohedoro.net/news/news_20260308_03.html"
		},
		"guess season three year": func(s *feed.Snapshot) { s.Titles[2].ReleaseYear = 2027 },
		"unreviewed prequel number": func(s *feed.Snapshot) {
			s.Titles[2].Relations[0].ExternalID = s.Titles[0].ExternalID
		},
	} {
		t.Run(name, func(t *testing.T) {
			var candidate feed.Snapshot
			if err := json.Unmarshal(raw, &candidate); err != nil {
				t.Fatal(err)
			}
			modify(&candidate)
			b, err := json.Marshal(candidate)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := decodeDoroRehearsal(bytes.NewReader(b), now); err == nil {
				t.Fatal("disallowed factual fixture extension")
			}
		})
	}
}
