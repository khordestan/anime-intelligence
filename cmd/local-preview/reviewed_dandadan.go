package main

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/premiere"
)

const dandadanPreviewProvider = "offline-preview-reviewed-dandadan"
const dandadanPremiereSource = "https://anime-dandadan.com/news/2673/"

var errPreviewDandadan = errors.New("could not load the reviewed Dandadan editions")

func reviewedDandadanBatch(now time.Time) reviewedPreviewBatch {
	first, second := 12, 12
	prequel := func(key string) []feed.Relation { return []feed.Relation{{ExternalID: key, Type: "PREQUEL"}} }
	s := feed.Snapshot{Version: 1, ObservedAt: now, Provider: dandadanPreviewProvider, Titles: []feed.Title{
		{ExternalID: "season-1", Title: "Dandadan", NativeTitle: "ダンダダン", MediaType: "TV",
			Status: "FINISHED", ReleaseYear: 2024, SeasonNumber: 1, EpisodeCount: &first},
		// The publisher's #13–24 refer to the 12 episodes of season 2.
		{ExternalID: "season-2", Title: "Dandadan Season 2", NativeTitle: "ダンダダン 第2期", MediaType: "TV",
			Status: "FINISHED", ReleaseYear: 2025, SeasonNumber: 2, EpisodeCount: &second, Relations: prequel("season-1")},
		{ExternalID: "season-3", Title: "Dandadan Season 3", NativeTitle: "ダンダダン 第3期", MediaType: "TV",
			Status: "ANNOUNCED", ReleaseYear: 2027, SeasonNumber: 3, Relations: prequel("season-2"),
			PremierePlan: &premiere.Plan{Period: "2027", Reference: dandadanPremiereSource}},
	}}
	return reviewedPreviewBatch{s, "Offline preview: reviewed Dandadan seasons",
		"https://github.com/khordestan/anime-intelligence/blob/main/docs/evidence/preview-dandadan/README.md", 0}
}

func seedReviewedDandadan(ctx context.Context, admin *pgx.Conn, now time.Time) error {
	_, err := applyReviewedPreviewBatches(ctx, admin, now, []reviewedPreviewBatch{reviewedDandadanBatch(now)}, errPreviewDandadan)
	return err
}
