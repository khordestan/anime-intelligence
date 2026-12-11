package main

import (
	"errors"
	"slices"

	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
)

type continuationGenreReview struct {
	title, status       string
	year, season, total int
	labels              []string
}

// Independently reviewed positive labels for exact already-imported TV
// editions. The editor's basis and official edition links are recorded in
// docs/evidence/preview-continuation-genres/README.md.
var continuationGenreReviews = map[string]map[string]continuationGenreReview{
	classicBatchProvider: {
		"mob-psycho-ii":            {"Mob Psycho 100 II", "UNKNOWN", 2019, 0, 13, []string{"Supernatural"}},
		"mob-psycho-iii":           {"Mob Psycho 100 III", "UNKNOWN", 2022, 0, 12, []string{"Supernatural"}},
		"sailor-moon-r":            {"Sailor Moon R", "UNKNOWN", 1993, 0, 43, []string{"Action", "Fantasy"}},
		"sailor-moon-s":            {"Sailor Moon S", "UNKNOWN", 1994, 0, 38, []string{"Action", "Fantasy"}},
		"sailor-moon-supers":       {"Sailor Moon SuperS", "UNKNOWN", 1995, 0, 39, []string{"Action", "Fantasy"}},
		"sailor-moon-sailor-stars": {"Sailor Moon Sailor Stars", "UNKNOWN", 1996, 0, 34, []string{"Action", "Fantasy"}},
	},
	fireForcePreviewProvider: {
		"season-1": {"Fire Force", "FINISHED", 2019, 1, 24, []string{"Action", "Fantasy"}},
		"season-2": {"Fire Force Season 2", "FINISHED", 2020, 2, 24, []string{"Action", "Fantasy"}},
		"season-3": {"Fire Force Season 3", "FINISHED", 2025, 3, 25, []string{"Action", "Fantasy"}},
	},
	drStonePreviewProvider: {
		"season-1": {"Dr. Stone", "FINISHED", 2019, 1, 24, []string{"Sci-Fi"}},
		"season-2": {"Dr. Stone: Stone Wars", "FINISHED", 2021, 2, 11, []string{"Sci-Fi"}},
		"season-3": {"Dr. Stone: New World", "FINISHED", 2023, 3, 22, []string{"Adventure", "Sci-Fi"}},
		"season-4": {"Dr. Stone: Science Future", "FINISHED", 2025, 4, 37, []string{"Sci-Fi"}},
	},
}

var errPreviewContinuationGenres = errors.New("could not attach genres to the exact reviewed TV continuations")

func withPreviewContinuationGenres(in feed.Snapshot) (feed.Snapshot, error) {
	want, ok := continuationGenreReviews[in.Provider]
	if !ok {
		return feed.Snapshot{}, errPreviewContinuationGenres
	}
	titles := slices.Clone(in.Titles)
	seen := make(map[string]bool, len(want))
	for i, t := range titles {
		row, reviewed := want[t.ExternalID]
		if !reviewed {
			continue
		}
		if seen[t.ExternalID] || t.Title != row.title || t.MediaType != "TV" || t.Status != row.status ||
			t.ReleaseYear != row.year || int(t.SeasonNumber) != row.season || t.PartNumber != 0 ||
			t.EpisodeCount == nil || *t.EpisodeCount != row.total || len(t.Genres) > 0 {
			return feed.Snapshot{}, errPreviewContinuationGenres
		}
		titles[i].Genres = slices.Clone(row.labels)
		seen[t.ExternalID] = true
	}
	if len(seen) != len(want) {
		return feed.Snapshot{}, errPreviewContinuationGenres
	}
	in.Titles = titles
	return in, nil
}
