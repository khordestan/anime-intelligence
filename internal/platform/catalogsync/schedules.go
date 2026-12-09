package catalogsync

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
	"github.com/khordestan/anime-intelligence/internal/providers/shoboi"
)

// applySelectedSchedules uses only existing exact provider mappings. A first
// scoped observation baselines historical confirmations independently for each
// title. Missing fields never claim metadata authority or retract confirmations.
func applySelectedSchedules(ctx context.Context, tx pgx.Tx, s feed.Snapshot, source string, now time.Time, options ImportOptions) (Result, error) {
	out := Result{SchedulesOnly: true}
	for _, title := range s.Titles {
		var id string
		err := tx.QueryRow(ctx, `SELECT anime_id::text FROM anime_external_ids
 WHERE provider=$1 AND external_id=$2 FOR UPDATE`, s.Provider, title.ExternalID).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return Result{}, ErrConflict
		}
		if err != nil {
			return Result{}, err
		}
		var total *int
		var mediaType string
		if err = tx.QueryRow(ctx, `SELECT episode_count,media_type FROM anime WHERE id=$1 FOR UPDATE`, id).Scan(&total, &mediaType); err != nil {
			return Result{}, err
		}
		if s.Provider == shoboi.Provider {
			// Reviewed cumulative numbering belongs to the declared installment. Only
			// compare known numeric fields; missing metadata adds no identity evidence.
			var conflict bool
			err = tx.QueryRow(ctx, `SELECT EXISTS (
    SELECT FROM catalog_metadata m
    CROSS JOIN LATERAL (VALUES (m.payload->'seasonNumber', $2::integer),
                               (m.payload->'partNumber', $3::integer)) AS v(retained, incoming)
    WHERE m.anime_id=$1 AND incoming>0 AND jsonb_typeof(retained)='number'
      AND retained>'0'::jsonb AND retained<>to_jsonb(incoming)
   )`, id, title.SeasonNumber, title.PartNumber).Scan(&conflict)
			if err != nil {
				return Result{}, err
			}
			if conflict {
				return Result{}, ErrConflict
			}
		}
		var previous time.Time
		err = tx.QueryRow(ctx, `SELECT observed_at FROM catalog_schedule_observations
 WHERE source_id=$1 AND anime_id=$2 FOR UPDATE`, source, id).Scan(&previous)
		known := err == nil
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return Result{}, err
		}
		if known && !s.ObservedAt.After(previous) {
			return Result{}, ErrStale
		}
		observation := episodeObservation{
			source: source, provider: s.Provider, animeID: id, mediaType: mediaType,
			observed: s.ObservedAt, previous: previous, importedAt: now, eligible: known,
			scheduleChanges: options.ScheduleChangeEvents,
		}
		for _, episode := range title.Episodes {
			// A conflicting season match must not stretch an authoritative known total.
			if total != nil && episode.Number > *total {
				return Result{}, ErrConflict
			}
			result, err := syncEpisode(ctx, tx, observation, episode)
			if err != nil {
				return Result{}, err
			}
			out.ScheduleRevisions += result.revisions
			out.ReleaseEvents += result.releases
			out.ScheduleChangeEvents += result.scheduleChanges
		}
		if _, err = tx.Exec(ctx, `INSERT INTO catalog_schedule_observations(source_id,anime_id,observed_at)
 VALUES($1,$2,$3) ON CONFLICT(source_id,anime_id) DO UPDATE SET observed_at=excluded.observed_at`, source, id, s.ObservedAt); err != nil {
			return Result{}, err
		}
		out.Titles++
		out.SkippedConfirmedEpisodeDateRows += len(title.ConfirmedEpisodeDates)
	}
	return out, nil
}
