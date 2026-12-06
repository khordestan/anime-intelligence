package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

var (
	ErrPlanningRelinkConflict = errors.New("planning entry or destination changed")
	ErrPlanningRelinkProgress = errors.New("destination episode total cannot cover reviewed progress")
	ErrViewingRelinkSeason    = errors.New("destination has incompatible season or part evidence")
	ErrPlanningRelinkTarget   = errors.New("planning destination does not exist")
)

type ViewingRelinkOptions struct {
	ReplacePlanningUpdatedAt *time.Time
	KeepHistory              bool
	KeepNote                 bool
	KeepProgress             bool
	KeepSeriesRating         bool
	KeepSeasonRating         bool
}

// RelinkPlanning replaces a first-pass planning entry with explicitly reviewed episode progress. A new ID
// prevents stale writes to the reviewed source entry from updating the destination.
func (r *Repository) RelinkPlanning(ctx context.Context, entryID, targetAnimeID string, expected time.Time, options ViewingRelinkOptions) (store.Entry, bool, error) {
	return r.relinkViewing(ctx, entryID, targetAnimeID, "PLANNING", false, expected, options)
}

// RelinkWatching moves a reviewed first viewing while preserving its start date.
func (r *Repository) RelinkWatching(ctx context.Context, entryID, targetAnimeID string, expected time.Time, options ViewingRelinkOptions) (store.Entry, bool, error) {
	return r.relinkViewing(ctx, entryID, targetAnimeID, "WATCHING", false, expected, options)
}

// RelinkRewatch carries the active rewatch and its complete archive to a reviewed destination.
func (r *Repository) RelinkRewatch(ctx context.Context, entryID, targetAnimeID string, expected time.Time, options ViewingRelinkOptions) (store.Entry, bool, error) {
	return r.relinkViewing(ctx, entryID, targetAnimeID, "WATCHING", true, expected, options)
}

// RelinkCompleted preserves a completed entry's dates and any explicitly reviewed archive.
func (r *Repository) RelinkCompleted(ctx context.Context, entryID, targetAnimeID string, expected time.Time, options ViewingRelinkOptions) (store.Entry, bool, error) {
	return r.relinkViewing(ctx, entryID, targetAnimeID, "COMPLETED", false, expected, options)
}

func (r *Repository) RelinkOnHold(ctx context.Context, entryID, targetAnimeID string, expected time.Time, options ViewingRelinkOptions) (store.Entry, bool, error) {
	return r.relinkViewing(ctx, entryID, targetAnimeID, "ON_HOLD", false, expected, options)
}

func (r *Repository) RelinkDropped(ctx context.Context, entryID, targetAnimeID string, expected time.Time, options ViewingRelinkOptions) (store.Entry, bool, error) {
	return r.relinkViewing(ctx, entryID, targetAnimeID, "DROPPED", false, expected, options)
}

func (r *Repository) relinkViewing(ctx context.Context, entryID, targetAnimeID, status string, rewatch bool, expected time.Time, options ViewingRelinkOptions) (store.Entry, bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	tx, owner, err := r.db.productTx(ctx, r.token)
	if err != nil {
		return store.Entry{}, false, err
	}
	defer rollback(tx)
	if options.KeepSeasonRating {
		// Serialize installment validation with provider imports and catalog corrections.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(742019684)`); err != nil {
			return store.Entry{}, false, err
		}
	}

	if options.ReplacePlanningUpdatedAt != nil {
		// Lock both reviewed entries in a stable order before checking either.
		if _, err := tx.Exec(ctx, `SELECT id FROM user_anime WHERE user_id=$1 AND (id=$2 OR anime_id=$3) ORDER BY id FOR UPDATE`,
			owner.ID, entryID, targetAnimeID); err != nil {
			return store.Entry{}, false, err
		}
	}

	var source string
	var updatedAt time.Time
	var cycle int
	var eligible bool
	var notes *string
	err = tx.QueryRow(ctx, `SELECT anime_id::text,updated_at,
		watch_status=$3 AND ($3 IN ('COMPLETED','ON_HOLD','DROPPED')
		  OR ($3='WATCHING' AND completed_at IS NULL)
		  OR ($3='PLANNING' AND started_at IS NULL AND completed_at IS NULL)),
		notes,watch_cycle
		FROM user_anime WHERE id=$1 AND user_id=$2 FOR UPDATE`, entryID, owner.ID, status).Scan(&source, &updatedAt, &eligible, &notes, &cycle)
	if errors.Is(err, pgx.ErrNoRows) {
		return store.Entry{}, false, nil
	}
	if err != nil {
		return store.Entry{}, false, err
	}
	carryArchive := rewatch || (status != "PLANNING" && status != "WATCHING" && options.KeepHistory && cycle > 1)
	if !eligible || (cycle > 1) != carryArchive || (!options.KeepNote && notes != nil && *notes != "") || !updatedAt.Equal(expected) || source == targetAnimeID {
		return store.Entry{}, true, ErrPlanningRelinkConflict
	}

	if options.ReplacePlanningUpdatedAt != nil {
		ok, err := removeReviewedPlanningDestination(ctx, tx, owner.ID, targetAnimeID, *options.ReplacePlanningUpdatedAt)
		if err != nil {
			return store.Entry{}, true, err
		}
		if !ok {
			return store.Entry{}, true, ErrPlanningRelinkConflict
		}
	}

	var destination, canMove, hasSeasonRating bool
	var count int
	var numbers []int32
	var destinationTotal, storedTotal *int
	err = tx.QueryRow(ctx, `SELECT a.id IS NOT NULL,a.episode_count,COALESCE(p.episodes_watched,0),p.watched_episode_numbers,
		p.total_episodes,
		NOT EXISTS(SELECT 1 FROM watch_progress WHERE user_id=$1 AND anime_id=$3)
		AND ($5 OR NOT EXISTS(SELECT 1 FROM watch_cycles WHERE user_id=$1 AND anime_id=$2))
		AND NOT EXISTS(SELECT 1 FROM user_ratings WHERE user_id=$1 AND (
			anime_id=$3 OR (anime_id=$2 AND NOT (
				($4 AND scope='SERIES' AND season_key IS NULL)
				OR ($6 AND scope='SEASON' AND season_key IS NOT DISTINCT FROM $7)
			))
		)),
		EXISTS(SELECT 1 FROM user_ratings WHERE user_id=$1 AND anime_id=$2 AND scope='SEASON' AND season_key=$7)
		FROM (SELECT $3::uuid AS target_id) target
		LEFT JOIN anime a ON a.id=target.target_id
		LEFT JOIN watch_progress p ON p.user_id=$1 AND p.anime_id=$2`,
		owner.ID, source, targetAnimeID, options.KeepSeriesRating, carryArchive, options.KeepSeasonRating, canonicalSeasonRatingKey).
		Scan(&destination, &destinationTotal, &count, &numbers, &storedTotal, &canMove, &hasSeasonRating)
	if err != nil {
		return store.Entry{}, true, err
	}
	if !destination {
		return store.Entry{}, true, ErrPlanningRelinkTarget
	}
	highestEpisode := count
	if len(numbers) > 0 {
		highestEpisode = int(numbers[len(numbers)-1])
	}
	if !canMove || (!options.KeepProgress && (count != 0 || numbers != nil || storedTotal != nil)) {
		return store.Entry{}, true, ErrPlanningRelinkConflict
	}

	if hasSeasonRating {
		sameSeason, err := matchingRelinkSeason(ctx, tx, source, targetAnimeID)
		if err != nil {
			return store.Entry{}, true, err
		}
		if !sameSeason {
			return store.Entry{}, true, ErrViewingRelinkSeason
		}
	}

	var archive []byte
	if carryArchive {
		var archived, preceding, maxEpisode int
		err := tx.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE cycle_number<$3),
			COALESCE(max(COALESCE(watched_episode_numbers[cardinality(watched_episode_numbers)],episodes_watched)),0),
			COALESCE(jsonb_agg(to_jsonb(c) ORDER BY cycle_number),'[]'::jsonb)
			FROM watch_cycles c WHERE user_id=$1 AND anime_id=$2`,
			owner.ID, source, cycle).Scan(&archived, &preceding, &maxEpisode, &archive)
		if err != nil {
			return store.Entry{}, true, err
		}
		if archived != cycle-1 || preceding != archived {
			return store.Entry{}, true, ErrPlanningRelinkConflict
		}
		highestEpisode = max(highestEpisode, maxEpisode)
	}

	if (highestEpisode > 0 && (destinationTotal == nil || highestEpisode > *destinationTotal)) ||
		(storedTotal != nil && (destinationTotal == nil || *storedTotal != *destinationTotal)) {
		return store.Entry{}, true, ErrPlanningRelinkProgress
	}

	var newEntryID string
	err = tx.QueryRow(ctx, `INSERT INTO user_anime(user_id,anime_id,watch_status,notes,started_at,completed_at,watch_cycle)
		SELECT user_id,$2,watch_status,notes,started_at,completed_at,watch_cycle FROM user_anime WHERE user_id=$1 AND id=$3
		ON CONFLICT(user_id,anime_id) DO NOTHING RETURNING id::text`,
		owner.ID, targetAnimeID, entryID).Scan(&newEntryID)
	if errors.Is(err, pgx.ErrNoRows) {
		return store.Entry{}, true, ErrPlanningRelinkConflict
	}
	if err != nil {
		return store.Entry{}, true, err
	}
	progress, err := tx.Exec(ctx, `INSERT INTO watch_progress(user_id,anime_id,episodes_watched,watched_episode_numbers,total_episodes)
		VALUES($1,$2,$3,$4,$5) ON CONFLICT(user_id,anime_id) DO NOTHING`, owner.ID, targetAnimeID, count, numbers, storedTotal)
	if err != nil {
		return store.Entry{}, true, err
	}
	if progress.RowsAffected() == 0 {
		return store.Entry{}, true, ErrPlanningRelinkConflict
	}
	if _, err = tx.Exec(ctx, `DELETE FROM watch_progress WHERE user_id=$1 AND anime_id=$2`, owner.ID, source); err != nil {
		return store.Entry{}, true, err
	}
	if options.KeepSeriesRating || options.KeepSeasonRating {
		if _, err = tx.Exec(ctx, `UPDATE user_ratings SET anime_id=$3
			WHERE user_id=$1 AND anime_id=$2 AND (
				($4 AND scope='SERIES' AND season_key IS NULL) OR ($5 AND scope='SEASON' AND season_key=$6)
			)`, owner.ID, source, targetAnimeID, options.KeepSeriesRating, options.KeepSeasonRating, canonicalSeasonRatingKey); err != nil {
			return store.Entry{}, true, err
		}
	}
	if _, err = tx.Exec(ctx, `DELETE FROM user_anime WHERE user_id=$1 AND id=$2`, owner.ID, entryID); err != nil {
		return store.Entry{}, true, err
	}
	if carryArchive {
		// Deleting the source cascades its archive. Restore the exact snapshots
		// with their original IDs for the destination in the same transaction.
		if _, err := tx.Exec(ctx, `INSERT INTO watch_cycles
			(id,user_id,anime_id,cycle_number,episodes_watched,total_episodes,watched_episode_numbers,rating,archived_at)
			SELECT id,$1,$2,cycle_number,episodes_watched,total_episodes,watched_episode_numbers,rating,archived_at
			FROM jsonb_populate_recordset(NULL::watch_cycles,$3::jsonb)`, owner.ID, targetAnimeID, archive); err != nil {
			return store.Entry{}, true, err
		}
	}
	entry, err := scanEntry(tx.QueryRow(ctx, entrySelect+` WHERE ua.user_id=$1 AND ua.id=$2`, owner.ID, newEntryID))
	if err != nil {
		return store.Entry{}, true, err
	}
	return entry, true, tx.Commit(ctx)
}

// The caller holds the destination entry lock. Later failures roll this removal
// back with the rest of the title correction.
func removeReviewedPlanningDestination(ctx context.Context, tx pgx.Tx, ownerID, animeID string, expected time.Time) (bool, error) {
	tag, err := tx.Exec(ctx, `DELETE FROM user_anime ua
		WHERE ua.user_id=$1 AND ua.anime_id=$2 AND ua.updated_at=$3
		  AND ua.watch_status='PLANNING' AND ua.watch_cycle=1 AND COALESCE(ua.notes,'')=''
		  AND ua.started_at IS NULL AND ua.completed_at IS NULL
		  AND NOT EXISTS(SELECT 1 FROM watch_progress p WHERE p.user_id=$1 AND p.anime_id=$2
			AND (p.episodes_watched<>0 OR p.total_episodes IS NOT NULL OR p.watched_episode_numbers IS NOT NULL))
		  AND NOT EXISTS(SELECT 1 FROM user_ratings WHERE user_id=$1 AND anime_id=$2)
		  AND NOT EXISTS(SELECT 1 FROM watch_cycles WHERE user_id=$1 AND anime_id=$2)`, ownerID, animeID, expected)
	if err != nil || tag.RowsAffected() != 1 {
		return false, err
	}
	_, err = tx.Exec(ctx, `DELETE FROM watch_progress WHERE user_id=$1 AND anime_id=$2`, ownerID, animeID)
	return err == nil, err
}

func matchingRelinkSeason(ctx context.Context, tx pgx.Tx, source, destination string) (bool, error) {
	var sameSeason bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (
			SELECT 1 FROM anime source_title JOIN anime target_title ON target_title.id=$2
			JOIN catalog_metadata cm ON cm.anime_id=source_title.id
			JOIN catalog_metadata target_metadata ON target_metadata.anime_id=target_title.id
			WHERE source_title.id=$1 AND source_title.canonical_title=target_title.canonical_title
			  AND source_title.media_type=target_title.media_type
			  AND source_title.release_year=target_title.release_year
			  AND cm.source_id=target_metadata.source_id
			  AND `+catalogHasSeasonNumber+`
			  AND cm.payload->'seasonNumber'=target_metadata.payload->'seasonNumber'
			  AND (cm.payload->'partNumber') IS NOT DISTINCT FROM (target_metadata.payload->'partNumber')
			  AND (NOT (cm.payload ? 'partNumber') OR cm.payload @? 'strict $.partNumber ? (@.type() == "number" && @ >= 1 && @ <= 2147483647 && @.floor() == @)')
		)`, source, destination).Scan(&sameSeason)
	return sameSeason, err
}
