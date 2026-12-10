package main

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/premiere"
	"github.com/khordestan/anime-intelligence/internal/platform/catalogsync"
)

const progressionContinuationsProvider = "offline-preview-progression-continuations"
const progressionContinuationsName = "Offline preview: reviewed TV continuations"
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

// Keep the original retained upgrade immutable. New rehearsals include two
// reviewed broadcast days and a separate season-level announcement.
func priorFreshContinuationSnapshot(now time.Time) feed.Snapshot {
	s := progressionContinuationSnapshot(now)
	for i := range s.Titles {
		if s.Titles[i].ExternalID == "shangri-la-frontier-s2" {
			s.Titles[i].ConfirmedEpisodeDates = []feed.ConfirmedEpisodeDate{
				{Number: 24, Date: "2025-03-23", Reference: "https://www.telasa.jp/videos/250193"},
				{Number: 25, Date: "2025-03-30", Reference: "https://www.telasa.jp/videos/250726"},
			}
		}
	}
	s.Titles = append(s.Titles, feed.Title{ExternalID: "shangri-la-frontier-s3", Title: "Shangri-La Frontier Season 3",
		MediaType: "TV", Status: "ANNOUNCED", SeasonNumber: 3, ReleaseYear: 2027,
		Synopsis:  "The producer announced January 10, 2027 as the planned Japanese TV premiere.",
		Relations: []feed.Relation{{ExternalID: "shangri-la-frontier-s2", Type: "PREQUEL"}},
	})
	return s
}

func freshContinuationSnapshot(now time.Time) feed.Snapshot {
	snapshot := priorFreshContinuationSnapshot(now)
	snapshot.Titles[len(snapshot.Titles)-1].PremierePlan = &premiere.Plan{
		Period: "2027-01-10", Reference: "https://anime.shangrilafrontier.com/onair/",
	}
	return snapshot
}

var errPreviewContinuations = errors.New("could not add the reviewed continuations: this rehearsal does not match expected catalog records")

func seedProgressionContinuations(ctx context.Context, admin *pgx.Conn, now time.Time) error {
	s, err := withPreviewBetaGenres(freshContinuationSnapshot(now))
	if err != nil {
		return err
	}
	_, err = importProgressionContinuations(ctx, admin, s, 2, now)
	return err
}

// Explicit upgrades of retained rehearsals still add only the original six titles.
func addProgressionContinuations(ctx context.Context, admin *pgx.Conn, now time.Time) (bool, error) {
	return importProgressionContinuations(ctx, admin, progressionContinuationSnapshot(now), 0, now)
}

func importProgressionContinuations(ctx context.Context, admin *pgx.Conn, s feed.Snapshot, dateCount int, now time.Time) (bool, error) {
	added := false
	err := pgx.BeginFunc(ctx, admin, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(742019684)"); err != nil {
			return err
		}
		anchors, err := continuationAnchors(ctx, tx)
		if err != nil {
			return err
		}
		var sourceExists bool
		err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM data_sources WHERE provider_key=$1)", s.Provider).Scan(&sourceExists)
		if err != nil {
			return err
		}
		if sourceExists {
			if !progressionContinuationsPresent(ctx, tx, s, anchors) &&
				!progressionContinuationsPresent(ctx, tx, freshContinuationSnapshot(now), anchors) &&
				!progressionContinuationsPresent(ctx, tx, priorFreshContinuationSnapshot(now), anchors) {
				withGenres, err := withPreviewBetaGenres(freshContinuationSnapshot(now))
				if err != nil || !progressionContinuationsPresent(ctx, tx, withGenres, anchors) {
					return errPreviewContinuations
				}
			}
			return nil
		}
		var conflict bool
		err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM anime_external_ids WHERE provider=$1)", s.Provider).Scan(&conflict)
		if err != nil || conflict {
			return errPreviewContinuations
		}
		for _, t := range s.Titles {
			err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM anime
				WHERE lower(regexp_replace(canonical_title,'[^[:alnum:]]','','g'))=$1)`,
				classicKey(t.Title)).Scan(&conflict)
			if err != nil || conflict {
				return errPreviewContinuations
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO data_sources(provider_key,display_name,enabled,policy_url)
			VALUES($1,$2,true,$3)`, s.Provider, progressionContinuationsName, progressionContinuationsReview); err != nil {
			return err
		}
		for key, id := range anchors {
			// Only the extra source mapping is added for the original.
			// No observation is imported on an existing installment.
			if _, err := tx.Exec(ctx, `INSERT INTO anime_external_ids(anime_id,provider,external_id)
				VALUES($1,$2,$3)`, id, s.Provider, key); err != nil {
				return err
			}
		}
		if err := bindNewPreviewTitles(ctx, tx, s.Provider, s.Titles); err != nil {
			return err
		}
		result, err := catalogsync.ImportInTransaction(ctx, tx, s, now)
		if err != nil || result.Titles != len(s.Titles) || result.UnresolvedRelations != 0 ||
			result.ConfirmedEpisodeDateRows != dateCount || result.ScheduleRevisions != 0 ||
			result.ReleaseEvents != 0 || result.SeasonAnnouncements != 0 ||
			!progressionContinuationsPresent(ctx, tx, s, anchors) {
			return errPreviewContinuations
		}
		added = true
		return nil
	})
	if err != nil {
		return false, errPreviewContinuations
	}
	return added, nil
}

func continuationAnchors(ctx context.Context, tx pgx.Tx) (map[string]string, error) {
	anchors := make(map[string]string, len(previewProgression))
	for _, edition := range previewProgression {
		var id string
		err := tx.QueryRow(ctx, `SELECT a.id::text FROM anime a
			JOIN anime_external_ids i ON i.anime_id=a.id
			JOIN data_sources d ON d.provider_key=i.provider
			JOIN catalog_metadata m ON m.anime_id=a.id AND m.source_id=d.id
			WHERE a.id=$1 AND i.provider=$2 AND i.external_id=$3 AND a.canonical_title=$4 AND a.native_title=$5
			AND a.media_type='TV' AND a.release_year=$6 AND a.episode_count=$7 AND a.status='FINISHED' AND d.enabled`,
			edition.id, progressionProvider, edition.key, edition.name, edition.native, edition.year, edition.total).Scan(&id)
		if err != nil || id != edition.id {
			return nil, errPreviewContinuations
		}
		anchors[edition.key] = id
	}
	return anchors, nil
}

func progressionContinuationsPresent(ctx context.Context, tx pgx.Tx, s feed.Snapshot, anchors map[string]string) bool {
	var good bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM data_sources d JOIN catalog_sync_state s ON s.source_id=d.id
		WHERE d.provider_key=$1 AND d.display_name=$2 AND d.policy_url=$3 AND d.enabled)
		AND (SELECT count(*) FROM anime_external_ids WHERE provider=$1)=$4
		AND (SELECT count(*) FROM anime_relations r JOIN data_sources d ON d.id=r.source_id WHERE d.provider_key=$1)=$5`,
		s.Provider, progressionContinuationsName, progressionContinuationsReview, len(anchors)+len(s.Titles), len(s.Titles)).Scan(&good); err != nil || !good {
		return false
	}
	ids := make(map[string]string, len(anchors)+len(s.Titles))
	for key, id := range anchors {
		ids[key] = id
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM anime_external_ids WHERE provider=$1 AND external_id=$2 AND anime_id=$3)`,
			s.Provider, key, id).Scan(&good); err != nil || !good {
			return false
		}
	}
	for _, title := range s.Titles {
		ids[title.ExternalID] = previewTitleID(s.Provider, title.ExternalID).String()
	}
	for _, title := range s.Titles {
		body, err := json.Marshal(title)
		if err != nil {
			return false
		}
		edge := title.Relations[0]
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM anime_external_ids i JOIN data_sources d ON d.provider_key=i.provider
			JOIN anime a ON a.id=i.anime_id
			JOIN catalog_base_metadata b ON b.anime_id=a.id AND b.source_id=d.id
			JOIN catalog_metadata m ON m.anime_id=a.id AND m.source_id=d.id
			JOIN anime_relations r ON r.source_id=d.id AND r.source_anime_id=a.id
			WHERE i.provider=$1 AND i.external_id=$2 AND a.id=$3 AND a.canonical_title=$4
			AND a.episode_count IS NOT DISTINCT FROM $5 AND a.media_type='TV' AND a.release_year=$6 AND a.status=$10
			AND b.payload=$7::jsonb AND m.payload=$7::jsonb AND r.target_anime_id=$8 AND r.relation_type=$9)`,
			s.Provider, title.ExternalID, ids[title.ExternalID], title.Title, title.EpisodeCount,
			title.ReleaseYear, body, ids[edge.ExternalID], edge.Type, title.Status).Scan(&good)
		if err != nil || !good {
			return false
		}
	}
	return true
}
