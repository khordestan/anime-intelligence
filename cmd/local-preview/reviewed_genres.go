package main

import (
	"errors"
	"slices"

	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
)

type previewGenreReview struct {
	title  string
	year   int
	labels []string
}

// These positive editorial labels are scoped to exact existing TV editions.
// Review links and the evidence boundary are in docs/evidence/preview-genres/README.md.
var previewGenreReviews = map[string]map[string]previewGenreReview{
	"editorial-setting-s1": {
		"wistoria-s1":     {"Wistoria: Wand and Sword", 2024, []string{"Action", "Fantasy"}},
		"mashle-s1":       {"Mashle: Magic and Muscles", 2023, []string{"Comedy", "Fantasy"}},
		"little-witch-tv": {"Little Witch Academia", 2017, []string{"Fantasy"}},
		"danmachi-s1":     {"Is It Wrong to Try to Pick Up Girls in a Dungeon?", 2015, []string{"Adventure", "Fantasy"}},
		"delicious-s1":    {"Delicious in Dungeon", 2024, []string{"Comedy", "Fantasy"}},
	},
	progressionProvider: {
		"solo-leveling-s1": {"Solo Leveling", 2024, []string{"Action", "Fantasy"}},
	},
	reviewedTVProvider: {
		"C15838": {"Mob Psycho 100", 2016, []string{"Comedy", "Supernatural"}},
		"C12499": {"Code Geass: Lelouch of the Rebellion", 2006, []string{"Sci-Fi"}},
	},
}

// Add only to a validated, fresh-preview seed before the normal import.
// Keep shared source fixtures and every retained-installation path unchanged.
func withPreviewGenres(snapshot feed.Snapshot) (feed.Snapshot, error) {
	invalid := errors.New("could not attach genres to the exact reviewed preview editions")
	reviewed, ok := previewGenreReviews[snapshot.Provider]
	if !ok {
		return feed.Snapshot{}, invalid
	}
	titles := slices.Clone(snapshot.Titles)
	seen := make(map[string]bool, len(reviewed))
	for i, title := range titles {
		row, ok := reviewed[title.ExternalID]
		if !ok {
			continue
		}
		if seen[title.ExternalID] || title.MediaType != "TV" || title.Title != row.title || title.ReleaseYear != row.year ||
			title.PartNumber != 0 || len(title.Genres) != 0 {
			return feed.Snapshot{}, invalid
		}
		seen[title.ExternalID] = true
		titles[i].Genres = slices.Clone(row.labels)
	}
	if len(seen) != len(reviewed) {
		return feed.Snapshot{}, invalid
	}
	snapshot.Titles = titles
	return snapshot, nil
}
