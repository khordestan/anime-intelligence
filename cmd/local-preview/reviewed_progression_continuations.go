package main

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
	"github.com/khordestan/anime-intelligence/internal/platform/catalogsync"
)

const progressionContinuationsProvider = "offline-preview-progression-continuations"
const progressionContinuationsReview = "https://github.com/khordestan/anime-intelligence/blob/main/docs/evidence/preview-progression-continuations/README.md"

type progressionContinuation struct {
	key, title, prequel string
	year, total         int
	season              int32
}

var progressionContinuations = []progressionContinuation{
	{"solo-leveling-s2", "Solo Leveling Season 2: Arise from the Shadow", "solo-leveling-s1", 2025, 13, 2},
	{"shangri-la-frontier-s2", "Shangri-La Frontier Season 2", "shangri-la-frontier-s1", 2024, 25, 2},
	{"bofuri-s2", "BOFURI: I Don't Want to Get Hurt, so I'll Max Out My Defense. Season 2", "bofuri-s1", 2023, 12, 2},
	{"shield-hero-s2", "The Rising of the Shield Hero Season 2", "shield-hero-s1", 2022, 13, 2},
	{"shield-hero-s3", "The Rising of the Shield Hero Season 3", "shield-hero-s2", 2023, 12, 3},
	{"one-punch-man-s2", "One-Punch Man Season 2", "one-punch-man-s1", 2019, 12, 2},
}

func progressionContinuationSnapshot(now time.Time) feed.Snapshot {
	s := feed.Snapshot{Version: 1, Provider: progressionContinuationsProvider, ObservedAt: now}
	for _, edition := range progressionContinuations {
		total := edition.total
		s.Titles = append(s.Titles, feed.Title{
			ExternalID: edition.key, Title: edition.title, MediaType: "TV", Status: "FINISHED",
			ReleaseYear: edition.year, SeasonNumber: edition.season, EpisodeCount: &total,
			Relations: []feed.Relation{{ExternalID: edition.prequel, Type: "PREQUEL"}},
		})
	}
	return s
}

// Add new reviewed installments to fresh previews. A second mapping for each
// exact original is only a relation anchor: no metadata is imported on it.
func seedProgressionContinuations(ctx context.Context, admin *pgx.Conn, now time.Time) error {
	failure := errors.New("could not load exact continuation records for the reviewed preview titles")
	err := pgx.BeginFunc(ctx, admin, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(742019684)"); err != nil {
			return err
		}
		s := progressionContinuationSnapshot(now)
		if _, err := tx.Exec(ctx, `INSERT INTO data_sources(provider_key,display_name,enabled,policy_url)
			VALUES($1,'Offline preview: reviewed TV continuations',true,$2)`, progressionContinuationsProvider, progressionContinuationsReview); err != nil {
			return err
		}
		anchors := make(map[string]bool)
		for _, t := range s.Titles {
			var conflict bool
			err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM anime
				WHERE lower(regexp_replace(canonical_title,'[^[:alnum:]]','','g'))=$1)`,
				classicKey(t.Title)).Scan(&conflict)
			if err != nil || conflict {
				return failure
			}
			anchors[t.Relations[0].ExternalID] = true
		}
		for _, edition := range previewProgression {
			if !anchors[edition.key] {
				continue
			}
			tag, err := tx.Exec(ctx, `INSERT INTO anime_external_ids(anime_id,provider,external_id)
				SELECT a.id,$1,$2 FROM anime a
				JOIN anime_external_ids i ON i.anime_id=a.id
				JOIN data_sources d ON d.provider_key=i.provider
				JOIN catalog_metadata m ON m.anime_id=a.id AND m.source_id=d.id
				WHERE a.id=$3 AND i.provider=$4 AND i.external_id=$2 AND a.canonical_title=$5 AND a.native_title=$6
				AND a.media_type='TV' AND a.release_year=$7 AND a.episode_count=$8`,
				progressionContinuationsProvider, edition.key, edition.id, progressionProvider, edition.name, edition.native, edition.year, edition.total)
			if err != nil || tag.RowsAffected() != 1 {
				return failure
			}
		}
		if err := bindNewPreviewTitles(ctx, tx, s.Provider, s.Titles); err != nil {
			return err
		}
		result, err := catalogsync.ImportInTransaction(ctx, tx, s, now)
		if err != nil || result.Titles != len(s.Titles) || result.UnresolvedRelations != 0 ||
			result.ConfirmedEpisodeDateRows != 0 || result.ScheduleRevisions != 0 ||
			result.ReleaseEvents != 0 || result.SeasonAnnouncements != 0 {
			return failure
		}
		return nil
	})
	if err != nil {
		return failure
	}
	return nil
}
