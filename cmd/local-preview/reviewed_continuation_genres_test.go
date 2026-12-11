package main

import (
	"slices"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
)

func TestPreviewContinuationGenresRequireExactEdition(t *testing.T) {
	batches := reviewedRecentFranchiseBatches(time.Now().UTC())
	in := batches[1].snapshot
	for _, mutate := range []func(*feed.Title){
		func(t *feed.Title) { t.SeasonNumber = 2 },
		func(t *feed.Title) { t.PartNumber = 1 },
		func(t *feed.Title) { t.Status = "ANNOUNCED" },
		func(t *feed.Title) { t.Title = "Dr. Stone: Different Edition" },
		func(t *feed.Title) { t.ReleaseYear++ },
		func(t *feed.Title) { t.MediaType = "SPECIAL" },
		func(t *feed.Title) { t.EpisodeCount = nil },
		func(t *feed.Title) { t.Genres = []string{"Existing"} },
	} {
		bad := in
		bad.Titles = slices.Clone(in.Titles)
		mutate(&bad.Titles[0])
		if got, err := withPreviewContinuationGenres(bad); err == nil || len(got.Titles) != 0 {
			t.Fatal("a conflicting edition produced a partial genre pack")
		}
	}
	missing := in
	missing.Titles = missing.Titles[1:]
	if got, err := withPreviewContinuationGenres(missing); err == nil || len(got.Titles) != 0 {
		t.Fatal("a missing exact edition produced a partial genre pack")
	}
	projected, err := withPreviewContinuationGenres(in)
	if err != nil {
		t.Fatal(err)
	}
	for i, t0 := range in.Titles {
		title := projected.Titles[i]
		if len(t0.Genres) != 0 {
			t.Fatal("the input snapshot was modified")
		}
		if (title.MediaType != "TV" || title.Status == "ANNOUNCED") && len(title.Genres) != 0 {
			t.Fatal("an unreviewed neighbor inherited TV genres")
		}
		if !slices.Equal(title.ConfirmedEpisodeDates, t0.ConfirmedEpisodeDates) {
			t.Fatal("the genre projection changed episode date evidence")
		}
	}
}
