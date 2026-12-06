package postgres

import (
	"context"
	"errors"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

var (
	ErrCombineNotes   = errors.New("combined notes exceed the library note limit")
	ErrCombineRatings = errors.New("conflicting ratings require a reviewed choice")
)

type CombineViewingOptions struct {
	SourceUpdatedAt      time.Time
	DestinationUpdatedAt time.Time
	RatingPreference     string
}

type combineEntry struct {
	id, animeID, status, note string
	version                   time.Time
	cycle, count              int
	numbers                   []int32
	total                     *int
}

// CombineViewing reconciles two entries owned by the verified session.
func (r *Repository) CombineViewing(ctx context.Context, sourceID, targetAnimeID string, options CombineViewingOptions) (store.Entry, bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	tx, owner, err := r.db.productTx(ctx, r.token)
	if err != nil {
		return store.Entry{}, false, err
	}
	defer rollback(tx)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(742019684)`); err != nil {
		return store.Entry{}, false, err
	}
	rows, err := tx.Query(ctx, `SELECT id::text,anime_id::text,watch_status,COALESCE(notes,''),updated_at,watch_cycle,id=$2
		FROM user_anime WHERE user_id=$1 AND (id=$2 OR anime_id=$3) ORDER BY id FOR UPDATE`, owner.ID, sourceID, targetAnimeID)
	if err != nil {
		return store.Entry{}, false, err
	}
	var source, target combineEntry
	for rows.Next() {
		var item combineEntry
		var isSource bool
		if err := rows.Scan(&item.id, &item.animeID, &item.status, &item.note, &item.version, &item.cycle, &isSource); err != nil {
			rows.Close()
			return store.Entry{}, false, err
		}
		if isSource {
			source = item
		} else {
			target = item
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return store.Entry{}, false, err
	}
	if source.id == "" {
		return store.Entry{}, false, nil
	}
	if target.id == "" || !source.version.Equal(options.SourceUpdatedAt) || !target.version.Equal(options.DestinationUpdatedAt) {
		return store.Entry{}, true, ErrPlanningRelinkConflict
	}

	note := target.note
	if note == "" {
		note = source.note
	} else if source.note != "" && source.note != note {
		note += "\n\n" + source.note
	}
	if utf8.RuneCountInString(note) > 2000 {
		return store.Entry{}, true, ErrCombineNotes
	}

	var total *int
	if err := tx.QueryRow(ctx, `SELECT episode_count FROM anime WHERE id=$1`, target.animeID).Scan(&total); err != nil {
		return store.Entry{}, true, err
	}
	for _, item := range []*combineEntry{&source, &target} {
		err := tx.QueryRow(ctx, `SELECT episodes_watched,watched_episode_numbers,total_episodes FROM watch_progress
			WHERE user_id=$1 AND anime_id=$2`, owner.ID, item.animeID).Scan(&item.count, &item.numbers, &item.total)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return store.Entry{}, true, err
		}
		if item.total != nil && (total == nil || *item.total != *total) {
			return store.Entry{}, true, ErrPlanningRelinkProgress
		}
	}
	numbers, count, ok := combineProgress(source, target)
	highest := count
	if len(numbers) > 0 {
		highest = int(numbers[len(numbers)-1])
	}
	if !ok || highest > 0 && (total == nil || highest > *total) {
		return store.Entry{}, true, ErrPlanningRelinkProgress
	}
	storedTotal := target.total
	if storedTotal == nil {
		storedTotal = source.total
	}
	var archive []byte
	var sourcePasses, targetPasses, highestArchived int
	err = tx.QueryRow(ctx, `SELECT count(*) FILTER (WHERE anime_id=$2 AND cycle_number<$4),
		count(*) FILTER (WHERE anime_id=$3 AND cycle_number<$5),
		COALESCE(max(COALESCE(watched_episode_numbers[cardinality(watched_episode_numbers)],episodes_watched)),0),
		COALESCE(jsonb_agg(to_jsonb(c) ORDER BY cycle_number) FILTER (WHERE anime_id=$2),'[]'::jsonb)
		FROM watch_cycles c WHERE user_id=$1 AND anime_id IN ($2,$3)
		HAVING count(*)=$4::int+$5::int-2`, owner.ID, source.animeID, target.animeID, source.cycle, target.cycle).
		Scan(&sourcePasses, &targetPasses, &highestArchived, &archive)
	if errors.Is(err, pgx.ErrNoRows) {
		return store.Entry{}, true, ErrPlanningRelinkConflict
	}
	if err != nil {
		return store.Entry{}, true, err
	}
	passes := sourcePasses + targetPasses
	if sourcePasses != source.cycle-1 || targetPasses != target.cycle-1 || passes > 999 {
		return store.Entry{}, true, ErrPlanningRelinkConflict
	}
	if highestArchived > 0 && (total == nil || highestArchived > *total) {
		return store.Entry{}, true, ErrPlanningRelinkProgress
	}

	if err := combineRatings(ctx, tx, owner.ID, source.animeID, target.animeID, options.RatingPreference); err != nil {
		return store.Entry{}, true, err
	}
	active := target
	if target.status == "PLANNING" {
		active = source
	}
	if _, err := tx.Exec(ctx, `UPDATE user_anime dest SET id=gen_random_uuid(),notes=NULLIF($4,''),
		watch_status=active.watch_status,started_at=active.started_at,completed_at=active.completed_at,
		watch_cycle=$5,updated_at=now()
		FROM user_anime active WHERE dest.user_id=$1 AND active.user_id=$1 AND dest.id=$2 AND active.id=$3`,
		owner.ID, target.id, active.id, note, passes+1); err != nil {
		return store.Entry{}, true, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM user_anime WHERE user_id=$1 AND id=$2`, owner.ID, source.id); err != nil {
		return store.Entry{}, true, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM watch_progress WHERE user_id=$1 AND anime_id=$2`, owner.ID, source.animeID); err != nil {
		return store.Entry{}, true, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO watch_progress(user_id,anime_id,episodes_watched,watched_episode_numbers,total_episodes)
		VALUES($1,$2,$3,$4,$5) ON CONFLICT(user_id,anime_id) DO UPDATE SET
		episodes_watched=excluded.episodes_watched,watched_episode_numbers=excluded.watched_episode_numbers,
		total_episodes=excluded.total_episodes,updated_at=now()`, owner.ID, target.animeID, count, numbers, storedTotal); err != nil {
		return store.Entry{}, true, err
	}
	if passes > targetPasses {
		// Target passes are already numbered. Append source passes in their original order.
		if _, err := tx.Exec(ctx, `INSERT INTO watch_cycles
			(id,user_id,anime_id,cycle_number,episodes_watched,total_episodes,watched_episode_numbers,rating,archived_at)
			SELECT id,$1,$2,cycle_number+$4,episodes_watched,total_episodes,watched_episode_numbers,rating,archived_at
			FROM jsonb_populate_recordset(NULL::watch_cycles,$3::jsonb)`,
			owner.ID, target.animeID, archive, targetPasses); err != nil {
			return store.Entry{}, true, err
		}
	}
	entry, err := scanEntry(tx.QueryRow(ctx, entrySelect+` WHERE ua.user_id=$1 AND ua.anime_id=$2`, owner.ID, target.animeID))
	if err != nil {
		return store.Entry{}, true, err
	}
	return entry, true, tx.Commit(ctx)
}

func combineProgress(source, target combineEntry) ([]int32, int, bool) {
	if source.numbers == nil && target.numbers == nil {
		return nil, max(source.count, target.count), true
	}
	numbers := append(append([]int32{}, source.numbers...), target.numbers...)
	slices.Sort(numbers)
	numbers = slices.Compact(numbers)
	return numbers, len(numbers), len(numbers) >= max(source.count, target.count)
}

func combineRatings(ctx context.Context, tx pgx.Tx, owner, source, target, preference string) error {
	var conflicts, sourceSeason, unsupported bool
	err := tx.QueryRow(ctx, `SELECT
		EXISTS(SELECT 1 FROM user_ratings a JOIN user_ratings b ON a.scope=b.scope AND a.season_key IS NOT DISTINCT FROM b.season_key
			WHERE a.user_id=$1 AND b.user_id=$1 AND a.anime_id=$2 AND b.anime_id=$3 AND a.score<>b.score),
		EXISTS(SELECT 1 FROM user_ratings WHERE user_id=$1 AND anime_id=$2 AND scope='SEASON'),
		EXISTS(SELECT 1 FROM user_ratings WHERE user_id=$1 AND anime_id IN ($2,$3)
			AND NOT ((scope='SERIES' AND season_key IS NULL) OR (scope='SEASON' AND season_key IS NOT DISTINCT FROM $4)))`,
		owner, source, target, canonicalSeasonRatingKey).Scan(&conflicts, &sourceSeason, &unsupported)
	if err != nil {
		return err
	}
	if unsupported || (conflicts && preference != "source" && preference != "destination") {
		return ErrCombineRatings
	}
	if sourceSeason {
		compatible, err := matchingRelinkSeason(ctx, tx, source, target)
		if err != nil {
			return err
		}
		if !compatible {
			return ErrViewingRelinkSeason
		}
	}
	winner, loser := target, source
	if preference == "source" {
		winner, loser = source, target
	}
	if _, err := tx.Exec(ctx, `DELETE FROM user_ratings a USING user_ratings b
		WHERE a.user_id=$1 AND b.user_id=$1 AND a.anime_id=$2 AND b.anime_id=$3
		AND a.scope=b.scope AND a.season_key IS NOT DISTINCT FROM b.season_key`, owner, loser, winner); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE user_ratings SET anime_id=$3 WHERE user_id=$1 AND anime_id=$2`, owner, source, target)
	return err
}
