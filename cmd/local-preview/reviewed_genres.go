package main

import (
	"errors"
	"slices"

	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
)

type previewGenreReview struct {
	title  string
	year   int
	total  int // zero only for the earlier identity reviews without a pinned total here
	labels []string
}

// These positive editorial labels are scoped to exact existing TV editions.
// Review links and the evidence boundary are in docs/evidence/preview-genres/README.md.
var previewGenreReviews = map[string]map[string]previewGenreReview{
	"editorial-setting-s1": {
		"wistoria-s1":     {"Wistoria: Wand and Sword", 2024, 0, []string{"Action", "Fantasy"}},
		"mashle-s1":       {"Mashle: Magic and Muscles", 2023, 0, []string{"Comedy", "Fantasy"}},
		"little-witch-tv": {"Little Witch Academia", 2017, 0, []string{"Fantasy"}},
		"danmachi-s1":     {"Is It Wrong to Try to Pick Up Girls in a Dungeon?", 2015, 0, []string{"Adventure", "Fantasy"}},
		"delicious-s1":    {"Delicious in Dungeon", 2024, 0, []string{"Comedy", "Fantasy"}},
	},
	progressionProvider: {
		"solo-leveling-s1": {"Solo Leveling", 2024, 0, []string{"Action", "Fantasy"}},
	},
	reviewedTVProvider: {
		"C10296": {"Naruto", 2002, 220, []string{"Action", "Fantasy"}},
		"C10997": {"Bleach", 2004, 366, []string{"Action", "Fantasy"}},
		"C12663": {"Cowboy Bebop", 1998, 26, []string{"Action", "Sci-Fi"}},
		"C8806":  {"Sailor Moon", 1992, 46, []string{"Action", "Fantasy"}},
		"C9249":  {"Neon Genesis Evangelion", 1995, 26, []string{"Action", "Sci-Fi"}},
		"C15838": {"Mob Psycho 100", 2016, 0, []string{"Comedy", "Supernatural"}},
		"C12499": {"Code Geass: Lelouch of the Rebellion", 2006, 0, []string{"Sci-Fi"}},
	},
	classicBatchProvider: {
		"naruto-shippuden":   {"Naruto Shippuden", 2007, 500, []string{"Action", "Fantasy"}},
		"code-geass-r2":      {"Code Geass: Lelouch of the Rebellion R2", 2008, 25, []string{"Sci-Fi"}},
		"yu-yu-hakusho-1992": {"Yu Yu Hakusho", 1992, 112, []string{"Action", "Fantasy"}},
		"hikaru-no-go-2001":  {"Hikaru no Go", 2001, 75, []string{"Drama", "Sports"}},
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
			title.PartNumber != 0 || len(title.Genres) != 0 ||
			(row.total != 0 && (title.EpisodeCount == nil || *title.EpisodeCount != row.total)) {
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
