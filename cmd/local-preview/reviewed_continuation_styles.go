package main

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/platform/curation"
)

// These are independently sourced season-two observations, not styles copied
// from an original season. The retained metadata-only upgrade does not run this.
func seedContinuationStyles(ctx context.Context, admin, curator *pgx.Conn, now time.Time) error {
	const soloTitle = "Solo Leveling Season 2: Arise from the Shadow"
	const shangriTitle = "Shangri-La Frontier Season 2"
	errStyle := errors.New("could not load exact reviewed season-two styles")
	positive := 1.0
	snapshot := curation.Snapshot{Version: 1, ObservedAt: now}
	for _, claim := range []struct {
		key, title, feature, source string
		year                        int
	}{
		{"solo-leveling-s2", soloTitle, outsideLeveling, "https://www.aniplex.co.jp/lineup/sololeveling-2/story/", 2025},
		{"shangri-la-frontier-s2", shangriTitle, insideLeveling, "https://anime.shangrilafrontier.com/1st2nd/story/ep30/", 2024},
	} {
		var id string
		err := admin.QueryRow(ctx, `SELECT a.id::text FROM anime a
   JOIN anime_external_ids i ON i.anime_id=a.id
   JOIN data_sources d ON d.provider_key=i.provider
   JOIN catalog_metadata m ON m.anime_id=a.id AND m.source_id=d.id
   WHERE a.id=$1 AND i.provider=$2 AND i.external_id=$3 AND a.canonical_title=$4
   AND a.media_type='TV' AND a.release_year=$5 AND a.status='FINISHED' AND m.payload->'seasonNumber'='2'::jsonb AND d.enabled`,
			previewTitleID(progressionContinuationsProvider, claim.key), progressionContinuationsProvider, claim.key, claim.title, claim.year).Scan(&id)
		if err != nil {
			return errStyle
		}
		for _, key := range []string{generalLeveling, claim.feature} {
			snapshot.Records = append(snapshot.Records, curation.Record{AnimeID: id, FeatureKey: key, Value: &positive, Confidence: &positive, Reference: claim.source, PublishReference: true})
		}
	}
	result, err := curation.Apply(ctx, curator, snapshot, now)
	if err != nil || result.Inserted != len(snapshot.Records) {
		return errStyle
	}
	return nil
}
