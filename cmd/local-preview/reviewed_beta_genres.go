package main

import (
	"errors"
	"slices"

	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
)

type betaGenreReview struct {
	title, format string
	year, total   int
	season        int32
	labels        []string
}

// Independent positive-only observations for the seven finished editions
// in the frozen beta sample. See the adjacent genre source review. It does
// not classify another edition by relationship or title similarity.
var betaGenreReviews = map[string]map[string]betaGenreReview{
	doroProvider: {
		"season-1": {"Dorohedoro", "TV", 2020, 12, 1, []string{"Fantasy"}},
		"season-2": {"Dorohedoro Season 2", "ONA", 2026, 11, 2, []string{"Fantasy"}},
	},
	reviewedTVNumberingProvider: {
		"eighty-six-original-tv": {"86 Eighty-Six", "TV", 2021, 23, 0, []string{"Action", "Sci-Fi"}},
		"kaiju-no-8-2025-tv":     {"Kaiju No. 8 Season 2", "TV", 2025, 11, 2, []string{"Action"}},
	},
	frierenPreviewProvider: {
		"frieren-s2": {"Frieren: Beyond Journey's End Season 2", "TV", 2026, 10, 2, []string{"Adventure", "Fantasy"}},
	},
	progressionContinuationsProvider: {
		"solo-leveling-s2":       {"Solo Leveling Season 2: Arise from the Shadow", "TV", 2025, 13, 2, []string{"Action", "Fantasy"}},
		"shangri-la-frontier-s2": {"Shangri-La Frontier Season 2", "TV", 2024, 25, 2, []string{"Action"}},
	},
}

var errPreviewBetaGenres = errors.New("could not attach genres to the exact reviewed beta preview editions")

// Called only by fresh preview seed paths. Fail closed if the exact reviewed
// title changes; do not overwrite existing labels or mutate a source fixture.
func withPreviewBetaGenres(snapshot feed.Snapshot) (feed.Snapshot, error) {
	want := betaGenreReviews[snapshot.Provider]
	if len(want) == 0 {
		return feed.Snapshot{}, errPreviewBetaGenres
	}
	titles := slices.Clone(snapshot.Titles)
	seen := map[string]bool{}
	for i, t := range titles {
		row, reviewed := want[t.ExternalID]
		if !reviewed {
			continue
		}
		if seen[t.ExternalID] || t.Title != row.title || t.MediaType != row.format ||
			t.SeasonNumber != row.season || t.PartNumber != 0 || t.ReleaseYear != row.year ||
			t.Status != "FINISHED" || t.EpisodeCount == nil || *t.EpisodeCount != row.total || len(t.Genres) != 0 {
			return feed.Snapshot{}, errPreviewBetaGenres
		}
		titles[i].Genres = slices.Clone(row.labels)
		seen[t.ExternalID] = true
	}
	if len(seen) != len(want) {
		return feed.Snapshot{}, errPreviewBetaGenres
	}
	snapshot.Titles = titles
	return snapshot, nil
}
