package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

var (
	ErrWatchListImport  = errors.New("invalid watch list")
	ErrWatchListCatalog = errors.New("watch list does not match the catalog")
)

type WatchListImportResult struct {
	Added      int `json:"added"`
	Skipped    int `json:"skipped"`
	Redirected int `json:"redirected,omitempty"`
}

const watchListRows = `jsonb_to_recordset($1::jsonb) AS x(
	"animeId" uuid, "watchStatus" text, "episodesWatched" integer,
	"watchedEpisodeNumbers" integer[], rating integer)`

func (r *Repository) ImportWatchList(ctx context.Context, list WatchListExport) (WatchListImportResult, error) {
	return r.processWatchList(ctx, list, false)
}

func (r *Repository) PreviewWatchList(ctx context.Context, list WatchListExport) (WatchListImportResult, error) {
	return r.processWatchList(ctx, list, true)
}

func (r *Repository) processWatchList(ctx context.Context, list WatchListExport, preview bool) (WatchListImportResult, error) {
	if list.Version != 1 || list.Entries == nil || len(list.Entries) > 10000 {
		return WatchListImportResult{}, ErrWatchListImport
	}
	seen := make(map[[16]byte]struct{}, len(list.Entries))
	for _, entry := range list.Entries {
		var id pgtype.UUID
		if err := id.Scan(entry.AnimeID); err != nil || !id.Valid {
			return WatchListImportResult{}, ErrWatchListImport
		}
		if _, duplicate := seen[id.Bytes]; duplicate {
			return WatchListImportResult{}, ErrWatchListImport
		}
		seen[id.Bytes] = struct{}{}
		switch entry.WatchStatus {
		case "PLANNING", "WATCHING", "COMPLETED", "ON_HOLD", "DROPPED":
		default:
			return WatchListImportResult{}, ErrWatchListImport
		}
		if entry.EpisodesWatched < 0 || int64(entry.EpisodesWatched) > 2147483647 ||
			(entry.Rating != nil && (*entry.Rating < 1 || *entry.Rating > 5)) {
			return WatchListImportResult{}, ErrWatchListImport
		}
		numbers := entry.WatchedEpisodeNumbers
		if numbers != nil && (len(numbers) > 10000 || len(numbers) != entry.EpisodesWatched) {
			return WatchListImportResult{}, ErrWatchListImport
		}
		var previous int32
		for _, number := range numbers {
			if number <= previous || number > 100000 {
				return WatchListImportResult{}, ErrWatchListImport
			}
			previous = number
		}
	}

	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	tx, owner, err := r.db.productTx(ctx, r.token)
	if err != nil {
		return WatchListImportResult{}, err
	}
	defer rollback(tx)
	payload, err := json.Marshal(list.Entries)
	if err != nil {
		return WatchListImportResult{}, err
	}
	// Only the catalog's reviewed canonical redirects can replace supplied IDs.
	// Resolve and validate once in the same statement as the insert. In
	// particular, the progress and rating rows must follow exactly the IDs
	// inserted by this import, not a separately looked up mapping.
	const input = `WITH input AS MATERIALIZED (
		SELECT COALESCE(d.anime_id, x."animeId") AS "animeId", x."watchStatus",
			x."episodesWatched", x."watchedEpisodeNumbers", x.rating,
			d.retired_id IS NOT NULL AS redirected,
			a.id IS NOT NULL AND (a.episode_count IS NULL OR
				COALESCE(x."watchedEpisodeNumbers"[cardinality(x."watchedEpisodeNumbers")], 0) <= a.episode_count) AS valid
		FROM ` + watchListRows + `
		LEFT JOIN anime_redirects d ON d.retired_id=x."animeId"
		LEFT JOIN anime a ON a.id=COALESCE(d.anime_id, x."animeId")
	), validation AS (
		SELECT COALESCE(bool_and(valid), true) AND count(DISTINCT "animeId")=count(*) AS valid,
			count(*) FILTER (WHERE redirected) AS redirected
		FROM input
	)`
	const previewRows = ` SELECT validation.valid, validation.redirected, (
		SELECT count(*) FROM input WHERE NOT EXISTS (
			SELECT 1 FROM user_anime WHERE user_id=$2 AND anime_id=input."animeId"
		) ) FROM validation`
	const applyRows = `, inserted AS (
		INSERT INTO user_anime(user_id,anime_id,watch_status)
		SELECT $2, "animeId", "watchStatus" FROM input
		WHERE (SELECT valid FROM validation) ORDER BY "animeId"
		ON CONFLICT (user_id,anime_id) DO NOTHING RETURNING anime_id
	), progress AS (
		INSERT INTO watch_progress(user_id,anime_id,episodes_watched,watched_episode_numbers)
		SELECT $2, i.anime_id, x."episodesWatched", x."watchedEpisodeNumbers"
		FROM inserted i JOIN input x ON x."animeId"=i.anime_id
	), ratings AS (
		INSERT INTO user_ratings(user_id,anime_id,scope,score)
		SELECT $2, i.anime_id, 'SERIES', x.rating
		FROM inserted i JOIN input x ON x."animeId"=i.anime_id WHERE x.rating IS NOT NULL
	) SELECT validation.valid, validation.redirected, (SELECT count(*) FROM inserted) FROM validation`

	var valid bool
	var result WatchListImportResult
	query := input + applyRows
	if preview {
		query = input + previewRows
	}
	err = tx.QueryRow(ctx, query, payload, owner.ID).Scan(&valid, &result.Redirected, &result.Added)
	if err != nil {
		return WatchListImportResult{}, err
	}
	if !valid {
		return WatchListImportResult{}, ErrWatchListCatalog
	}
	if err := tx.Commit(ctx); err != nil {
		return WatchListImportResult{}, err
	}
	result.Skipped = len(list.Entries) - result.Added
	return result, nil
}
