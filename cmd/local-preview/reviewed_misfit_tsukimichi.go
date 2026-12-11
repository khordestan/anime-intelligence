package main

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
)

const misfitPreviewProvider = "offline-preview-reviewed-misfit"
const tsukimichiPreviewProvider = "offline-preview-reviewed-tsukimichi"
const misfitTsukimichiReview = "https://github.com/khordestan/anime-intelligence/blob/main/docs/evidence/preview-misfit-tsukimichi/README.md"
const misfitTitle = "The Misfit of Demon King Academy"
const tsukimichiTitle = "Tsukimichi: Moonlit Fantasy"

var errMisfitTsukimichi = errors.New("could not load the reviewed Misfit and Tsukimichi editions")

func reviewedMisfitTsukimichiBatches(now time.Time) []reviewedPreviewBatch {
	twelve, thirteen, twentyFive := 12, 13, 25
	prequel := func(key string) []feed.Relation { return []feed.Relation{{ExternalID: key, Type: "PREQUEL"}} }
	misfit := feed.Snapshot{Version: 1, Provider: misfitPreviewProvider, ObservedAt: now, Titles: []feed.Title{
		{ExternalID: "season-1", Title: misfitTitle, NativeTitle: "魔王学院の不適合者",
			MediaType: "TV", Status: "FINISHED", ReleaseYear: 2020, SeasonNumber: 1, EpisodeCount: &thirteen,
			Synonyms: []string{"Maou Gakuin no Futekigousha"}},
		{ExternalID: "season-2-part-1", Title: misfitTitle + " Season 2 Part 1", NativeTitle: "魔王学院の不適合者 Ⅱ 第1クール",
			MediaType: "TV", Status: "FINISHED", ReleaseYear: 2023, SeasonNumber: 2, PartNumber: 1, EpisodeCount: &twelve,
			Relations: prequel("season-1")},
		// In the official season numbering this covers episodes 13–24.
		// The catalog entry and progress limit are local to the 12-episode part.
		{ExternalID: "season-2-part-2", Title: misfitTitle + " Season 2 Part 2", NativeTitle: "魔王学院の不適合者 Ⅱ 第2クール",
			MediaType: "TV", Status: "FINISHED", ReleaseYear: 2024, SeasonNumber: 2, PartNumber: 2, EpisodeCount: &twelve,
			Relations: prequel("season-2-part-1")},
	}}
	tsukimichi := feed.Snapshot{Version: 1, Provider: tsukimichiPreviewProvider, ObservedAt: now, Titles: []feed.Title{
		{ExternalID: "season-1", Title: tsukimichiTitle, NativeTitle: "月が導く異世界道中",
			MediaType: "TV", Status: "FINISHED", ReleaseYear: 2021, SeasonNumber: 1, EpisodeCount: &twelve,
			Synonyms: []string{"Tsuki ga Michibiku Isekai Douchuu"}},
		{ExternalID: "season-2", Title: tsukimichiTitle + " Season 2", NativeTitle: "月が導く異世界道中 第二幕",
			MediaType: "TV", Status: "FINISHED", ReleaseYear: 2024, SeasonNumber: 2, EpisodeCount: &twentyFive,
			Relations: prequel("season-1")},
		{ExternalID: "season-3", Title: tsukimichiTitle + " Season 3", NativeTitle: "月が導く異世界道中 第三幕",
			MediaType: "TV", Status: "ANNOUNCED", SeasonNumber: 3, Relations: prequel("season-2")},
	}}
	return []reviewedPreviewBatch{
		{misfit, "Offline preview: reviewed Misfit TV editions", misfitTsukimichiReview + "#the-misfit-of-demon-king-academy", 0},
		{tsukimichi, "Offline preview: reviewed Tsukimichi TV editions", misfitTsukimichiReview + "#tsukimichi-moonlit-fantasy", 0},
	}
}

func seedMisfitTsukimichi(ctx context.Context, admin *pgx.Conn, now time.Time) error {
	_, err := applyReviewedPreviewBatches(ctx, admin, now, reviewedMisfitTsukimichiBatches(now), errMisfitTsukimichi)
	return err
}
