package main

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/premiere"
)

const shieldReturnProvider = "offline-preview-reviewed-shield-return"
const mushokuPreviewProvider = "offline-preview-reviewed-mushoku-tensei"
const returningIsekaiReview = "https://github.com/khordestan/anime-intelligence/blob/main/docs/evidence/preview-returning-isekai/README.md"
const shieldSeasonThreeKey = "shield-hero-s3"
const shieldFinaleSource = "https://group.kadokawa.co.jp/information/promotional_topics/article-13180.html"
const shieldPlanSource = "https://shieldhero-anime.jp/news/"
const mushokuFirstDaySource = "https://mushokutensei.jp/5th-anniversary/"
const mushokuPartTwoSource = "https://mushokutensei.jp/news/260929_2/"

var errReturningIsekai = errors.New("could not add the reviewed Shield Hero and Mushoku Tensei editions: the exact Shield Hero Season 3 anchor is missing or the catalog conflicts; no editions were added")

func reviewedReturningIsekaiBatches(now time.Time) []reviewedPreviewBatch {
	prequel := func(key string) []feed.Relation { return []feed.Relation{{ExternalID: key, Type: "PREQUEL"}} }
	twelve, twentyThree, twentyFour, fourteen := 12, 23, 24, 14
	shield := feed.Snapshot{Version: 1, Provider: shieldReturnProvider, ObservedAt: now, Titles: []feed.Title{
		{ExternalID: "season-4", Title: "The Rising of the Shield Hero Season 4",
			NativeTitle: "盾の勇者の成り上がり Season 4", MediaType: "TV", Status: "FINISHED",
			ReleaseYear: 2025, SeasonNumber: 4, EpisodeCount: &twelve, Relations: prequel(shieldSeasonThreeKey),
			ConfirmedEpisodeDates: []feed.ConfirmedEpisodeDate{{Number: 12, Date: "2025-09-24", Reference: shieldFinaleSource}}},
		{ExternalID: "season-5", Title: "The Rising of the Shield Hero Season 5",
			NativeTitle: "盾の勇者の成り上がり Season 5", MediaType: "TV", Status: "ANNOUNCED",
			ReleaseYear: 2027, SeasonNumber: 5, Relations: prequel("season-4"),
			PremierePlan: &premiere.Plan{Period: "2027", Reference: shieldPlanSource}},
	}}
	mushoku := feed.Snapshot{Version: 1, Provider: mushokuPreviewProvider, ObservedAt: now, Titles: []feed.Title{
		{ExternalID: "season-1", Title: "Mushoku Tensei: Jobless Reincarnation",
			NativeTitle: "無職転生 ～異世界行ったら本気だす～", MediaType: "TV", Status: "FINISHED",
			ReleaseYear: 2021, SeasonNumber: 1, EpisodeCount: &twentyThree,
			ConfirmedEpisodeDates: []feed.ConfirmedEpisodeDate{{Number: 1, Date: "2021-01-10", Reference: mushokuFirstDaySource}}},
		// Season 2 has 25 programs including #0. The tracker covers #1–#24
		// without generating a nonexistent regular #25 or renumbering #0.
		{ExternalID: "season-2", Title: "Mushoku Tensei: Jobless Reincarnation Season 2",
			NativeTitle: "無職転生Ⅱ ～異世界行ったら本気だす～", MediaType: "TV", Status: "FINISHED",
			ReleaseYear: 2023, SeasonNumber: 2, EpisodeCount: &twentyFour, Relations: prequel("season-1")},
		{ExternalID: "season-3-part-1", Title: "Mushoku Tensei: Jobless Reincarnation Season 3 Part 1",
			NativeTitle: "無職転生Ⅲ ～異世界行ったら本気だす～ 第1クール", MediaType: "TV", Status: "FINISHED",
			ReleaseYear: 2026, SeasonNumber: 3, PartNumber: 1, EpisodeCount: &fourteen, Relations: prequel("season-2")},
		{ExternalID: "season-3-part-2", Title: "Mushoku Tensei: Jobless Reincarnation Season 3 Part 2",
			NativeTitle: "無職転生Ⅲ ～異世界行ったら本気だす～ 第2クール", MediaType: "TV", Status: "ANNOUNCED",
			ReleaseYear: 2027, SeasonNumber: 3, PartNumber: 2, Relations: prequel("season-3-part-1"),
			PremierePlan: &premiere.Plan{Period: "2027", Reference: mushokuPartTwoSource}},
	}}
	return []reviewedPreviewBatch{
		{shield, "Offline preview: reviewed Shield Hero return", returningIsekaiReview + "#the-rising-of-the-shield-hero", 1},
		{mushoku, "Offline preview: reviewed Mushoku Tensei TV", returningIsekaiReview + "#mushoku-tensei", 1},
	}
}

// Use the existing exact Season 3 mapping as a link target. Do not copy
// metadata, alter the public identity, or touch any previously saved follow.
func reviewedShieldReturnAnchors(ctx context.Context, tx pgx.Tx) ([]reviewedBatchAnchor, error) {
	id := previewTitleID(progressionContinuationsProvider, shieldSeasonThreeKey).String()
	var exact bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (
        SELECT 1 FROM anime a
        JOIN anime_external_ids i ON i.anime_id=a.id
        JOIN data_sources d ON d.provider_key=i.provider
        JOIN catalog_metadata m ON m.anime_id=a.id AND m.source_id=d.id
        WHERE i.provider=$1 AND i.external_id=$2 AND a.id=$3 AND d.enabled
          AND a.canonical_title='The Rising of the Shield Hero Season 3' AND a.media_type='TV'
          AND a.status='FINISHED' AND a.release_year=2023 AND a.episode_count=12
          AND m.payload->'seasonNumber'='3'::jsonb AND NOT (m.payload ? 'partNumber')
          AND NOT EXISTS (SELECT 1 FROM anime_redirects WHERE retired_id=a.id)
    )`, progressionContinuationsProvider, shieldSeasonThreeKey, id).Scan(&exact)
	if err != nil || !exact {
		return nil, errReturningIsekai
	}
	return []reviewedBatchAnchor{{shieldSeasonThreeKey, id}}, nil
}

func seedReturningIsekai(ctx context.Context, admin *pgx.Conn, now time.Time) error {
	_, err := addReturningIsekaiCatalog(ctx, admin, now)
	return err
}

func addReturningIsekaiCatalog(ctx context.Context, admin *pgx.Conn, now time.Time) (int, error) {
	return applyReviewedPreviewBatches(ctx, admin, now, reviewedReturningIsekaiBatches(now), errReturningIsekai)
}
