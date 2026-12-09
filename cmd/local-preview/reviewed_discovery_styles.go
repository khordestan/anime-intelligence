package main

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/platform/curation"
)

// Fresh synthetic previews only. Resolve each independently reviewed
// edition by its exact canonical ID and provider key. Never copy a
// feature from a franchise neighbor or seed from evaluator judgments.
func seedReviewedDiscoveryStyles(ctx context.Context, admin, curator *pgx.Conn, now time.Time) error {
	const feature = "protagonist.overpowered"
	errStyle := errors.New("could not load exact reviewed protagonist evidence")
	positive := 1.0
	snapshot := curation.Snapshot{Version: 1, ObservedAt: now}
	for _, review := range []struct {
		id, provider, key, title, source string
		year, season                     int
		confidence                       float64
	}{
		{
			previewTitleID(progressionContinuationsProvider, "one-punch-man-s2").String(),
			progressionContinuationsProvider, "one-punch-man-s2", "One-Punch Man Season 2",
			"https://www.viz.com/anime/tv-show/one-punch-man-video/video-unit/44", 2019, 2, 1,
		},
		{
			"33100000-0000-4000-8000-000000000002",
			"editorial-setting-s1", "mashle-s1", "Mashle: Magic and Muscles",
			"https://mashleanime.com/1st/character/", 2023, 1, 1,
		},
		{
			previewTitleID(reviewedTVProvider, "C15838").String(),
			reviewedTVProvider, "C15838", "Mob Psycho 100",
			"https://mobpsycho100.com/1st/special/officialcomment01.html", 2016, 0, 0.95,
		},
	} {
		var id string
		err := admin.QueryRow(ctx, `SELECT a.id::text FROM anime a
			JOIN anime_external_ids i ON i.anime_id=a.id
			JOIN data_sources d ON d.provider_key=i.provider
			JOIN catalog_metadata m ON m.anime_id=a.id AND m.source_id=d.id
			WHERE a.id=$1 AND i.provider=$2 AND i.external_id=$3 AND a.canonical_title=$4
			AND a.media_type='TV' AND a.release_year=$5
			AND COALESCE((m.payload->>'seasonNumber')::int,0)=$6 AND d.enabled
			AND NOT EXISTS (
				SELECT 1 FROM anime_feature_observations o JOIN anime_features f ON f.id=o.feature_id
				WHERE o.anime_id=a.id AND f.feature_key=$7)`,
			review.id, review.provider, review.key, review.title, review.year, review.season, feature).Scan(&id)
		if err != nil {
			return errStyle
		}
		snapshot.Records = append(snapshot.Records, curation.Record{
			AnimeID: id, FeatureKey: feature, Value: &positive, Confidence: &review.confidence,
			Reference: review.source, PublishReference: true,
		})
	}
	// The catalog match above is read-only. Only the restricted curator
	// inserts the three non-spoiler observations, in one transaction.
	result, err := curation.Apply(ctx, curator, snapshot, now)
	if err != nil || result.Inserted != len(snapshot.Records) {
		return errStyle
	}
	return nil
}
