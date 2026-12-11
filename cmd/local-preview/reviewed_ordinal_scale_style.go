package main

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/platform/curation"
)

const ordinalScaleStyleReference = "https://sao-movie.net/sp/story/ordinal-scale.html"

func seedReviewedOrdinalScaleStyle(ctx context.Context, admin, curator *pgx.Conn, now time.Time) error {
	// The production glossary describes a deliberately increased rank that
	// changes player stats in the AR game. The setting is physically real;
	// the progression is still determined by a game they are playing.
	const title = "Sword Art Online the Movie: Ordinal Scale"
	const key = "ordinal-scale"
	failure := errors.New("could not load exact reviewed Ordinal Scale progression")
	var id string
	if err := admin.QueryRow(ctx, `SELECT a.id::text FROM anime a
   JOIN anime_external_ids x ON x.anime_id=a.id
   JOIN data_sources d ON d.provider_key=x.provider
   JOIN catalog_metadata m ON m.source_id=d.id AND m.anime_id=a.id
   WHERE a.id=$1 AND x.provider=$2 AND x.external_id=$3 AND a.canonical_title=$4
   AND d.enabled AND a.media_type='MOVIE' AND a.release_year=2017 AND a.status='FINISHED'
   AND a.episode_count IS NULL AND NOT (m.payload ? 'seasonNumber' OR m.payload ? 'partNumber')
   AND NOT EXISTS (SELECT 1 FROM anime_redirects WHERE retired_id=a.id)`,
		previewTitleID(swordArtOnlineProvider, key), swordArtOnlineProvider, key, title).Scan(&id); err != nil {
		return failure
	}
	positive := 1.0
	s := curation.Snapshot{Version: 1, ObservedAt: now}
	for _, feature := range []string{generalLeveling, insideLeveling} {
		s.Records = append(s.Records, curation.Record{
			AnimeID: id, FeatureKey: feature, Value: &positive, Confidence: &positive,
			Reference: ordinalScaleStyleReference, PublishReference: true,
		})
	}
	got, err := curation.Apply(ctx, curator, s, now)
	if err != nil || got.Inserted != len(s.Records) {
		return failure
	}
	return nil
}
