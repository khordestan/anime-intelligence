package main

import (
	"slices"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
)

func TestReviewedBetaGenreOverlayRequiresExactIdentity(t *testing.T) {
	now := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	before := reviewedTVNumberingSnapshot(now)
	out, err := withPreviewBetaGenres(before)
	if err != nil {
		t.Fatal(err)
	}
	for i, title := range out.Titles {
		var want []string
		switch title.ExternalID {
		case "eighty-six-original-tv":
			want = []string{"Action", "Sci-Fi"}
		case "kaiju-no-8-2025-tv":
			want = []string{"Action"}
		}
		if len(before.Titles[i].Genres) != 0 || !slices.Equal(title.Genres, want) {
			t.Fatalf("genre changed an unreviewed title or the retained snapshot: %s", title.ExternalID)
		}
	}
	for _, tc := range []struct {
		name   string
		change func(*feed.Title)
	}{
		{"lookalike mapping", func(t *feed.Title) { t.ExternalID += "-remake" }},
		{"alternate format", func(t *feed.Title) { t.MediaType = "SPECIAL" }},
		{"wrong season", func(t *feed.Title) { t.SeasonNumber = 1 }},
		{"split part", func(t *feed.Title) { t.PartNumber = 2 }},
		{"not finished", func(t *feed.Title) { t.Status = "ANNOUNCED" }},
		{"different total", func(t *feed.Title) { n := 23; t.EpisodeCount = &n }},
		{"existing labels", func(t *feed.Title) { t.Genres = []string{"Drama"} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := reviewedTVNumberingSnapshot(now)
			for i := range s.Titles {
				if s.Titles[i].ExternalID == "kaiju-no-8-2025-tv" {
					tc.change(&s.Titles[i])
				}
			}
			got, err := withPreviewBetaGenres(s)
			if err == nil || len(got.Titles) != 0 {
				t.Fatal("unsafe or partial genre overlay escaped exact identity review")
			}
		})
	}
}
