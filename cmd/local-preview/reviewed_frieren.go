package main

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/premiere"
)

const frierenPreviewProvider = "offline-preview-reviewed-frieren"
const frierenPreviewName = "Offline preview: reviewed Frieren television seasons"
const frierenPreviewReview = "https://github.com/khordestan/anime-intelligence/blob/main/docs/evidence/preview-frieren/README.md"
const frierenTitle = "Frieren: Beyond Journey's End"

func frierenOriginalSnapshot(now time.Time) feed.Snapshot {
	const premiere = "https://frieren-anime.jp/1st-anniv/"
	original := []feed.ConfirmedEpisodeDate{
		{Number: 1, Date: "2023-09-29", Reference: premiere},
		{Number: 2, Date: "2023-09-29", Reference: premiere},
		{Number: 3, Date: "2023-09-29", Reference: premiere},
		{Number: 4, Date: "2023-09-29", Reference: premiere},
		{Number: 28, Date: "2024-03-22", Reference: "https://frieren-anime.jp/story/ep28/"},
	}
	// The production site records cumulative #29–38 for Season 2.
	// These are individual historical days, not a calendar prediction.
	secondDays := [...]string{
		"2026-01-16", "2026-01-23", "2026-01-30", "2026-02-06", "2026-02-13",
		"2026-02-27", "2026-03-06", "2026-03-13", "2026-03-20", "2026-03-27",
	}
	second := make([]feed.ConfirmedEpisodeDate, 0, len(secondDays))
	for i, day := range secondDays {
		second = append(second, feed.ConfirmedEpisodeDate{
			Number: i + 1, Date: day,
			Reference: fmt.Sprintf("https://frieren-anime.jp/story/2nd/ep%d/", i+29),
		})
	}
	firstCount, secondCount := 28, 10
	return feed.Snapshot{Version: 1, Provider: frierenPreviewProvider, ObservedAt: now, Titles: []feed.Title{
		{ExternalID: "frieren-s1", Title: frierenTitle, NativeTitle: "葬送のフリーレン",
			MediaType: "TV", SeasonNumber: 1, Status: "FINISHED", ReleaseYear: 2023, EpisodeCount: &firstCount,
			ConfirmedEpisodeDates: original, Synonyms: []string{"Sousou no Frieren"}},
		{ExternalID: "frieren-s2", Title: frierenTitle + " Season 2", NativeTitle: "葬送のフリーレン 第2期",
			MediaType: "TV", SeasonNumber: 2, Status: "FINISHED", ReleaseYear: 2026, EpisodeCount: &secondCount,
			ConfirmedEpisodeDates: second, Relations: []feed.Relation{{ExternalID: "frieren-s1", Type: "PREQUEL"}}},
		{ExternalID: "frieren-s3", Title: frierenTitle + " Season 3", NativeTitle: "葬送のフリーレン 第3期",
			MediaType: "TV", SeasonNumber: 3, Status: "ANNOUNCED", ReleaseYear: 2027,
			Synopsis:  "The producer announced October 2027 as the planned Japanese television premiere month.",
			Relations: []feed.Relation{{ExternalID: "frieren-s2", Type: "PREQUEL"}}},
	}}
}

func frierenPreviewSnapshot(now time.Time) feed.Snapshot {
	snapshot := frierenOriginalSnapshot(now)
	snapshot.Titles[2].PremierePlan = &premiere.Plan{Period: "2027-10", Reference: "https://frieren-anime.jp/news/5417/"}
	return snapshot
}

func frierenFreshSnapshot(now time.Time) (feed.Snapshot, error) {
	return withPreviewBetaGenres(frierenPreviewSnapshot(now))
}

func seedPreviewFrieren(ctx context.Context, admin *pgx.Conn, now time.Time) error {
	s, err := frierenFreshSnapshot(now)
	if err != nil {
		return err
	}
	return seedNewPreviewSnapshot(ctx, admin, s, now, frierenPreviewName, frierenPreviewReview, 15)
}
