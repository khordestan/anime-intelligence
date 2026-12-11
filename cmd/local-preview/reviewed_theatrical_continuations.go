package main

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/premiere"
)

const soloTheatricalProvider = "offline-preview-reviewed-solo-theatrical"
const kaijuTheatricalProvider = "offline-preview-reviewed-kaiju-theatrical"
const theatricalContinuationsReview = "https://github.com/khordestan/anime-intelligence/blob/main/docs/evidence/preview-theatrical-continuations/README.md"
const kaijuFilmPlanSource = "https://kaiju-no8.net/news/detail_261024_01.html"
const hoshinaSeparateSource = "https://kaiju-no8.net/news/detail_250601_02.html"
const narumiReleaseSource = "https://kaiju-no8.net/news/detail_260905_01.html"

var errTheatricalContinuations = errors.New("could not load the reviewed theatrical continuations: exact TV anchors or editions do not match")

func reviewedTheatricalContinuations(now time.Time) []reviewedPreviewBatch {
	edge := func(key, kind string) []feed.Relation { return []feed.Relation{{ExternalID: key, Type: kind}} }
	one, four := 1, 4
	solo := feed.Snapshot{Version: 1, Provider: soloTheatricalProvider, ObservedAt: now, Titles: []feed.Title{
		{ExternalID: "reawakening", Title: "Solo Leveling: ReAwakening", NativeTitle: "俺だけレベルアップな件 -ReAwakening-",
			MediaType: "MOVIE", Status: "FINISHED", ReleaseYear: 2024, Relations: edge("season-1", "SUMMARY")},
		{ExternalID: "beyond-the-system", Title: "Solo Leveling: Beyond the System", NativeTitle: "劇場版 俺だけレベルアップな件 -Beyond the System-",
			MediaType: "MOVIE", Status: "ANNOUNCED", Relations: edge("season-2", "PREQUEL")},
	}}
	kaiju := feed.Snapshot{Version: 1, Provider: kaijuTheatricalProvider, ObservedAt: now, Titles: []feed.Title{
		{ExternalID: "mission-recon", Title: "Kaiju No. 8: Mission Recon", NativeTitle: "怪獣８号 第1期総集編",
			MediaType: "MOVIE", Status: "FINISHED", ReleaseYear: 2025, Relations: edge("season-1", "SUMMARY")},
		{ExternalID: "final-chapter", Title: "Kaiju No. 8 Final Chapter", NativeTitle: "劇場版 怪獣８号",
			MediaType: "MOVIE", Status: "ANNOUNCED", ReleaseYear: 2027, Relations: edge("season-2", "PREQUEL"),
			PremierePlan: &premiere.Plan{Period: "2027", Reference: kaijuFilmPlanSource}},
		{ExternalID: "hoshinas-day-off", Title: "Kaiju No. 8: Hoshina's Day Off", NativeTitle: "保科の休日",
			MediaType: "SPECIAL", Status: "FINISHED", ReleaseYear: 2025, EpisodeCount: &one, Relations: edge("season-1", "PARENT"),
			ConfirmedEpisodeDates: []feed.ConfirmedEpisodeDate{{Number: 1, Date: "2025-03-28", Reference: hoshinaSeparateSource}}},
		{ExternalID: "narumis-week-at-work", Title: "Kaiju No. 8: Narumi's Week at Work", NativeTitle: "鳴海の平日",
			MediaType: "ONA", Status: "FINISHED", ReleaseYear: 2026, EpisodeCount: &four, Relations: edge("season-2", "PARENT"),
			ConfirmedEpisodeDates: []feed.ConfirmedEpisodeDate{{Number: 1, Date: "2026-09-05", Reference: narumiReleaseSource}}},
	}}
	return []reviewedPreviewBatch{
		{solo, "Offline preview: reviewed Solo Leveling theatrical works", theatricalContinuationsReview + "#solo-leveling", 0},
		{kaiju, "Offline preview: reviewed Kaiju No. 8 films and extras", theatricalContinuationsReview + "#kaiju-no-8", 2},
	}
}

func reviewedTheatricalAnchors(ctx context.Context, tx pgx.Tx, provider string) ([]reviewedBatchAnchor, error) {
	type tvAnchor struct {
		provider, key, id, title string
		year, total              int
	}
	var rows []tvAnchor
	switch provider {
	case soloTheatricalProvider:
		rows = []tvAnchor{
			{progressionProvider, "solo-leveling-s1", "10000000-0000-4000-8000-000000000001", "Solo Leveling", 2024, 12},
			{progressionContinuationsProvider, "solo-leveling-s2", previewTitleID(progressionContinuationsProvider, "solo-leveling-s2").String(), "Solo Leveling Season 2: Arise from the Shadow", 2025, 13},
		}
	case kaijuTheatricalProvider:
		rows = []tvAnchor{
			{reviewedTVNumberingProvider, "kaiju-no-8-2024-tv", previewTitleID(reviewedTVNumberingProvider, "kaiju-no-8-2024-tv").String(), "Kaiju No. 8", 2024, 12},
			{reviewedTVNumberingProvider, "kaiju-no-8-2025-tv", previewTitleID(reviewedTVNumberingProvider, "kaiju-no-8-2025-tv").String(), "Kaiju No. 8 Season 2", 2025, 11},
		}
	default:
		return nil, errTheatricalContinuations
	}
	anchors := make([]reviewedBatchAnchor, 0, len(rows))
	for i, r := range rows {
		var exact bool
		err := tx.QueryRow(ctx, `SELECT EXISTS (
   SELECT 1 FROM anime a
   JOIN anime_external_ids i ON i.anime_id=a.id
   JOIN data_sources d ON d.provider_key=i.provider
   JOIN catalog_metadata m ON m.anime_id=a.id AND m.source_id=d.id
   WHERE i.provider=$1 AND i.external_id=$2 AND a.id=$3 AND d.enabled
     AND a.canonical_title=$4 AND a.media_type='TV' AND a.status='FINISHED'
     AND a.release_year=$5 AND a.episode_count=$6
     AND m.payload->'seasonNumber'=to_jsonb($7::int) AND NOT (m.payload ? 'partNumber')
     AND NOT EXISTS (SELECT 1 FROM anime_redirects WHERE retired_id=a.id)
  )`, r.provider, r.key, r.id, r.title, r.year, r.total, i+1).Scan(&exact)
		if err != nil || !exact {
			return nil, errTheatricalContinuations
		}
		if i == 0 {
			anchors = append(anchors, reviewedBatchAnchor{"season-1", r.id})
		} else {
			anchors = append(anchors, reviewedBatchAnchor{"season-2", r.id})
		}
	}
	return anchors, nil
}

func seedReviewedTheatricalContinuations(ctx context.Context, admin *pgx.Conn, now time.Time) error {
	_, err := applyReviewedPreviewBatches(ctx, admin, now, reviewedTheatricalContinuations(now), errTheatricalContinuations)
	return err
}
