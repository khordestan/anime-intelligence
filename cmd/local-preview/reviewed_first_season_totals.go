package main

import (
	"errors"
	"slices"

	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
)

type firstSeasonTotal struct {
	title       string
	year, total int
}

// Exact episode totals for five finished TV editions are reviewed separately
// from the shared setting/style fixture. See the cited publisher evidence in
// docs/evidence/academy-dungeon/PREVIEW_TOTALS.md.
var academyFirstSeasonTotals = map[string]firstSeasonTotal{
	"wistoria-s1":     {"Wistoria: Wand and Sword", 2024, 12},
	"mashle-s1":       {"Mashle: Magic and Muscles", 2023, 12},
	"little-witch-tv": {"Little Witch Academia", 2017, 25},
	"danmachi-s1":     {"Is It Wrong to Try to Pick Up Girls in a Dungeon?", 2015, 13},
	"delicious-s1":    {"Delicious in Dungeon", 2024, 24},
}

func withAcademyFirstSeasonTotals(input feed.Snapshot) (feed.Snapshot, error) {
	bad := errors.New("could not attach episode totals to the exact reviewed first seasons")
	if input.Provider != "editorial-setting-s1" || len(input.Titles) != len(academyFirstSeasonTotals) {
		return feed.Snapshot{}, bad
	}
	out := input
	out.Titles = slices.Clone(input.Titles)
	seen := make(map[string]bool, len(input.Titles))
	for i, row := range input.Titles {
		want, ok := academyFirstSeasonTotals[row.ExternalID]
		if !ok || seen[row.ExternalID] || row.Title != want.title || row.ReleaseYear != want.year ||
			row.MediaType != "TV" || row.Status != "UNKNOWN" || row.SeasonNumber != 1 || row.PartNumber != 0 ||
			row.EpisodeCount != nil || len(row.Episodes) > 0 || len(row.ConfirmedEpisodeDates) > 0 || row.PremierePlan != nil {
			return feed.Snapshot{}, bad
		}
		seen[row.ExternalID] = true
		total := want.total
		if row.ExternalID == "danmachi-s1" && !slices.Contains(row.Synonyms, "DanMachi") {
			// Publisher shorthand for the same original, not another edition.
			out.Titles[i].Synonyms = append(slices.Clone(row.Synonyms), "DanMachi")
		}
		out.Titles[i].EpisodeCount = &total
		out.Titles[i].Status = "FINISHED"
	}
	return out, nil
}
