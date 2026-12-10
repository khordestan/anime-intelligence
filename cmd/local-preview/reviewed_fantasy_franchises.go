package main

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/premiere"
)

const overlordOriginalID = "10000000-0000-4000-8000-000000000008"
const overlordOriginalKey = "season-1"
const overlordPreviewProvider = "offline-preview-reviewed-overlord"
const eminencePreviewProvider = "offline-preview-reviewed-eminence-in-shadow"
const lostEchoesPremiereSource = "https://store.kadokawa.co.jp/shop/g/g7015027051402/"
const reviewedFantasyFranchises = "https://github.com/khordestan/anime-intelligence/blob/main/docs/evidence/preview-fantasy-franchises/README.md"

var errPreviewFantasyFranchises = errors.New("could not load the reviewed fantasy franchises")

func reviewedFantasyBatches(now time.Time) []reviewedPreviewBatch {
	thirteen, twenty, twelve := 13, 20, 12
	relation := func(key, kind string) []feed.Relation { return []feed.Relation{{ExternalID: key, Type: kind}} }
	overlord := feed.Snapshot{Version: 1, ObservedAt: now, Provider: overlordPreviewProvider, Titles: []feed.Title{
		{ExternalID: "season-2", Title: "Overlord II", NativeTitle: "オーバーロードⅡ", MediaType: "TV",
			Status: "FINISHED", ReleaseYear: 2018, SeasonNumber: 2, EpisodeCount: &thirteen,
			Synonyms: []string{"Overlord Season 2"}, Relations: relation(overlordOriginalKey, "PREQUEL")},
		{ExternalID: "season-3", Title: "Overlord III", NativeTitle: "オーバーロードⅢ", MediaType: "TV",
			Status: "FINISHED", ReleaseYear: 2018, SeasonNumber: 3, EpisodeCount: &thirteen,
			Synonyms: []string{"Overlord Season 3"}, Relations: relation("season-2", "PREQUEL")},
		{ExternalID: "season-4", Title: "Overlord IV", NativeTitle: "オーバーロードⅣ", MediaType: "TV",
			Status: "FINISHED", ReleaseYear: 2022, SeasonNumber: 4, EpisodeCount: &thirteen,
			Synonyms:  []string{"Overlord Season 4"},
			Relations: []feed.Relation{{ExternalID: "season-3", Type: "PREQUEL"}, {ExternalID: "sacred-kingdom", Type: "SIDE_STORY"}}},
		// The studio explicitly describes both 2017 films as compilations.
		{ExternalID: "recap-undead-king", Title: "Overlord: The Undead King", NativeTitle: "劇場版総集編 オーバーロード 不死者の王", MediaType: "MOVIE",
			Status: "FINISHED", ReleaseYear: 2017, Relations: relation(overlordOriginalKey, "SUMMARY")},
		{ExternalID: "recap-dark-hero", Title: "Overlord: The Dark Hero", NativeTitle: "劇場版総集編 オーバーロード 漆黒の英雄", MediaType: "MOVIE",
			Status: "FINISHED", ReleaseYear: 2017, Relations: relation(overlordOriginalKey, "SUMMARY")},
		// A distinct new film, not a recap, Season 5, or prescribed watch order.
		{ExternalID: "sacred-kingdom", Title: "Overlord: The Sacred Kingdom", NativeTitle: "劇場版 オーバーロード 聖王国編", MediaType: "MOVIE",
			Status: "FINISHED", ReleaseYear: 2024, Genres: []string{"Action", "Fantasy"}},
	}}
	eminence := feed.Snapshot{Version: 1, ObservedAt: now, Provider: eminencePreviewProvider, Titles: []feed.Title{
		{ExternalID: "season-1", Title: "The Eminence in Shadow", NativeTitle: "陰の実力者になりたくて！", MediaType: "TV",
			Status: "FINISHED", ReleaseYear: 2022, SeasonNumber: 1, EpisodeCount: &twenty,
			Synonyms: []string{"The Eminence in Shadow Season 1"}},
		{ExternalID: "season-2", Title: "The Eminence in Shadow Season 2", NativeTitle: "陰の実力者になりたくて！ 2nd season", MediaType: "TV",
			Status: "FINISHED", ReleaseYear: 2023, SeasonNumber: 2, EpisodeCount: &twelve,
			Relations: relation("season-1", "PREQUEL")},
		// The only reviewed precision for the film is a month. Do not copy
		// the adjacent game product's exact day into the film's record.
		{ExternalID: "lost-echoes", Title: "The Eminence in Shadow: Lost Echoes", NativeTitle: "劇場版 陰の実力者になりたくて！ 残響編", MediaType: "MOVIE",
			Status: "ANNOUNCED", ReleaseYear: 2027, Relations: relation("season-2", "PREQUEL"),
			PremierePlan: &premiere.Plan{Period: "2027-05", Reference: lostEchoesPremiereSource}},
	}}
	return []reviewedPreviewBatch{
		{overlord, "Offline preview: reviewed Overlord TV and films", reviewedFantasyFranchises, 0},
		{eminence, "Offline preview: reviewed The Eminence in Shadow TV and film", reviewedFantasyFranchises, 0},
	}
}

func seedReviewedFantasy(ctx context.Context, admin *pgx.Conn, now time.Time) error {
	_, err := applyReviewedPreviewBatches(ctx, admin, now, reviewedFantasyBatches(now), errPreviewFantasyFranchises)
	return err
}

// Link the newer TV installments and recaps to the existing Season 1 identity without
// replacing its metadata or moving private tracker and follow records.
func reviewedOverlordAnchors(ctx context.Context, tx pgx.Tx) ([]reviewedBatchAnchor, error) {
	return verifiedReviewedStarterAnchors(ctx, tx, []reviewedStarterEdition{
		{reviewedBatchAnchor{overlordOriginalKey, overlordOriginalID}, "Overlord", "オーバーロード", 2015, 13},
	}, errPreviewFantasyFranchises)
}
