package main

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
)

const jujutsuKaisenPreviewProvider = "offline-preview-reviewed-jujutsu-kaisen"

var errPreviewJujutsuKaisen = errors.New("could not load the reviewed Jujutsu Kaisen editions")

func reviewedJujutsuKaisenBatch(now time.Time) reviewedPreviewBatch {
	first, second, third := 24, 23, 12
	prequel := func(key string) []feed.Relation { return []feed.Relation{{ExternalID: key, Type: "PREQUEL"}} }
	s := feed.Snapshot{Version: 1, ObservedAt: now, Provider: jujutsuKaisenPreviewProvider, Titles: []feed.Title{
		{ExternalID: "season-1", Title: "Jujutsu Kaisen", NativeTitle: "呪術廻戦", MediaType: "TV",
			Status: "FINISHED", ReleaseYear: 2020, SeasonNumber: 1, EpisodeCount: &first,
			Synonyms:  []string{"Jujutsu Kaisen Season 1"},
			Relations: []feed.Relation{{ExternalID: "film-0", Type: "SIDE_STORY"}}},
		// The official #25–47 run has 23 regular episodes across both arcs.
		{ExternalID: "season-2", Title: "Jujutsu Kaisen Season 2", NativeTitle: "呪術廻戦 懐玉・玉折／渋谷事変", MediaType: "TV",
			Status: "FINISHED", ReleaseYear: 2023, SeasonNumber: 2, EpisodeCount: &second, Relations: prequel("season-1")},
		// The producer identifies cumulative #59 as Season 3 Episode 12.
		{ExternalID: "season-3", Title: "Jujutsu Kaisen Season 3", NativeTitle: "呪術廻戦 死滅回游 前編", MediaType: "TV",
			Status: "FINISHED", ReleaseYear: 2026, SeasonNumber: 3, EpisodeCount: &third, Relations: prequel("season-2")},
		// The publisher explicitly numbers the later Culling Game arc as
		// Season 4, not a second part of Season 3. No premiere is reviewed.
		{ExternalID: "season-4", Title: "Jujutsu Kaisen Season 4", NativeTitle: "呪術廻戦 死滅回游 後編", MediaType: "TV",
			Status: "ANNOUNCED", SeasonNumber: 4, Relations: prequel("season-3")},
		// This narrative prequel is discoverable outside the TV season chain.
		{ExternalID: "film-0", Title: "Jujutsu Kaisen 0", NativeTitle: "劇場版 呪術廻戦 0", MediaType: "MOVIE",
			Status: "FINISHED", ReleaseYear: 2021},
	}}
	return reviewedPreviewBatch{s, "Offline preview: reviewed Jujutsu Kaisen seasons and original film",
		"https://github.com/khordestan/anime-intelligence/blob/main/docs/evidence/preview-jujutsu-kaisen/README.md", 0}
}

func seedReviewedJujutsuKaisen(ctx context.Context, admin *pgx.Conn, now time.Time) error {
	_, err := applyReviewedPreviewBatches(ctx, admin, now, []reviewedPreviewBatch{reviewedJujutsuKaisenBatch(now)}, errPreviewJujutsuKaisen)
	return err
}
