package main

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
	"github.com/khordestan/anime-intelligence/internal/platform/curation"
)

// Fresh rehearsal only. The setting-only review deliberately has no observation.
func seedLevelingCases(ctx context.Context, admin, curator *pgx.Conn, now time.Time) error {
	const provider = "offline-preview-leveling-cases"
	const dendro = "infinite-dendrogram-tv"
	const review = "https://github.com/khordestan/anime-intelligence/blob/main/docs/evidence/leveling-cases/README.md"
	total, logHorizonTotal := 13, 25
	s := feed.Snapshot{Version: 1, Provider: provider, ObservedAt: now, Titles: []feed.Title{
		{ExternalID: dendro, Title: "Infinite Dendrogram", MediaType: "TV", SeasonNumber: 1, Status: "UNKNOWN", EpisodeCount: &total,
			Synopsis: "Players can raise their job levels to learn skills in a virtual world."},
		{ExternalID: "log-horizon-s1", Title: "Log Horizon", MediaType: "TV", ReleaseYear: 2013, SeasonNumber: 1, Status: "FINISHED", EpisodeCount: &logHorizonTotal,
			Synopsis: "Shiroe finds himself inside the online world of Elder Tale."},
	}}
	if err := seedNewPreviewSnapshot(ctx, admin, s, now, "Reviewed TV leveling and game settings", review, 0); err != nil {
		return err
	}
	// Read the original preview's exact mapping instead of creating a second DanMachi.
	var bellID string
	if err := admin.QueryRow(ctx, `SELECT anime_id::text FROM anime_external_ids
		WHERE provider='editorial-setting-s1' AND external_id='danmachi-s1'
		AND anime_id='33100000-0000-4000-8000-000000000004'`).Scan(&bellID); err != nil {
		return err
	}
	positive := 1.0
	styles := curation.Snapshot{Version: 1, ObservedAt: now}
	for _, caseRow := range []struct{ id, contextKey, citation string }{
		{previewTitleID(provider, dendro).String(), insideLeveling, "https://dendro-anime.jp/special/words/"},
		{bellID, outsideLeveling, "https://danmachi.com/danmachi/special/index.html"},
	} {
		for _, key := range []string{generalLeveling, caseRow.contextKey} {
			styles.Records = append(styles.Records, curation.Record{AnimeID: caseRow.id, FeatureKey: key,
				Value: &positive, Confidence: &positive, Reference: caseRow.citation, PublishReference: true})
		}
	}
	result, err := curation.Apply(ctx, curator, styles, now)
	if err != nil || result.Inserted != len(styles.Records) {
		return errors.New("could not load the four reviewed leveling observations")
	}
	return nil
}
