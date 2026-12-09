package postgres

import (
	"context"
	"errors"
	"time"
)

var (
	ErrWatchListVersion     = errors.New("unsupported watch-list version")
	ErrWatchListSeasonScope = errors.New("watch-list season rating has no reviewed installment scope")
)

type WatchListExport struct {
	Version int                    `json:"version"`
	Entries []WatchListExportEntry `json:"entries"`
}

type WatchListExportEntry struct {
	AnimeID               string                 `json:"animeId"`
	Title                 string                 `json:"title"`
	WatchStatus           string                 `json:"watchStatus"`
	EpisodesWatched       int                    `json:"episodesWatched"`
	WatchedEpisodeNumbers []int32                `json:"watchedEpisodeNumbers"`
	Rating                *int                   `json:"rating"`
	SeasonRating          *WatchListSeasonRating `json:"seasonRating,omitempty"`
}

// The rating attaches to the exact canonical installment, not a series
// average or a previous viewing pass. Scope travels with it to detect drift.
type WatchListSeasonRating struct {
	Score        int    `json:"score"`
	SeasonNumber int32  `json:"seasonNumber"`
	PartNumber   *int32 `json:"partNumber,omitempty"`
	MediaType    string `json:"mediaType"`
}

const catalogPartNumberValid = `(NOT (cm.payload ? 'partNumber') OR cm.payload @? 'strict $.partNumber ? (@.type() == "number" && @ >= 1 && @ <= 2147483647 && @.floor() == @)')`

func (r *Repository) ExportWatchList(ctx context.Context) (WatchListExport, error) {
	return r.ExportWatchListVersion(ctx, 1)
}

// ExportWatchListVersion reads a consistent owner-only tracker projection.
// Version 1 intentionally does not include season scores. Neither version
// includes notes, prior viewing passes, follows, or account data.
func (r *Repository) ExportWatchListVersion(ctx context.Context, version int) (WatchListExport, error) {
	if version != 1 && version != 2 {
		return WatchListExport{}, ErrWatchListVersion
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, owner, err := r.db.productTx(ctx, r.token)
	if err != nil {
		return WatchListExport{}, err
	}
	defer rollback(tx)

	rows, err := tx.Query(ctx, `SELECT ua.anime_id::text, a.canonical_title, ua.watch_status,
  COALESCE(wp.episodes_watched, 0), wp.watched_episode_numbers, ur.score,
  sr.score IS NOT NULL,
  CASE WHEN sr.score IS NOT NULL AND `+catalogHasSeasonNumber+` AND `+catalogPartNumberValid+`
   THEN jsonb_strip_nulls(jsonb_build_object('score', sr.score,
     'seasonNumber', cm.payload->'seasonNumber', 'partNumber', cm.payload->'partNumber', 'mediaType', a.media_type))
  END
 FROM user_anime ua
 JOIN anime a ON a.id=ua.anime_id
 LEFT JOIN watch_progress wp ON wp.user_id=ua.user_id AND wp.anime_id=ua.anime_id
 LEFT JOIN user_ratings ur ON ur.user_id=ua.user_id AND ur.anime_id=ua.anime_id
  AND ur.scope='SERIES' AND ur.season_key IS NULL
 LEFT JOIN user_ratings sr ON $2 AND sr.user_id=ua.user_id AND sr.anime_id=ua.anime_id
  AND sr.scope='SEASON' AND sr.season_key=$3
 LEFT JOIN catalog_metadata cm ON $2 AND cm.anime_id=ua.anime_id
 WHERE ua.user_id=$1 ORDER BY ua.anime_id`, owner.ID, version == 2, canonicalSeasonRatingKey)
	if err != nil {
		return WatchListExport{}, err
	}
	defer rows.Close()

	export := WatchListExport{Version: version, Entries: []WatchListExportEntry{}}
	for rows.Next() {
		var entry WatchListExportEntry
		var hasSeasonRating bool
		if err := rows.Scan(&entry.AnimeID, &entry.Title, &entry.WatchStatus, &entry.EpisodesWatched, &entry.WatchedEpisodeNumbers, &entry.Rating,
			&hasSeasonRating, &entry.SeasonRating); err != nil {
			return WatchListExport{}, err
		}
		if hasSeasonRating && entry.SeasonRating == nil {
			return WatchListExport{}, ErrWatchListSeasonScope
		}
		export.Entries = append(export.Entries, entry)
	}
	if err := rows.Err(); err != nil {
		return WatchListExport{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return WatchListExport{}, err
	}
	return export, nil
}
