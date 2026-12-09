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

// WatchListCatalogIssue reports only the position and a fixed reason for
// the first incompatible input entry. It never contains tracker data.
type WatchListCatalogIssue struct {
	EntryNumber int
	Reason      string
}

func (e *WatchListCatalogIssue) Error() string { return ErrWatchListCatalog.Error() }
func (e *WatchListCatalogIssue) Unwrap() error { return ErrWatchListCatalog }

type WatchListImportResult struct {
	Added      int `json:"added"`
	Skipped    int `json:"skipped"`
	Redirected int `json:"redirected,omitempty"`
}

const watchListRows = `ROWS FROM (jsonb_to_recordset($1::jsonb) AS (
	"animeId" uuid, "watchStatus" text, "episodesWatched" integer,
	"watchedEpisodeNumbers" integer[], rating integer, "seasonRating" jsonb)) WITH ORDINALITY AS x`

func (r *Repository) ImportWatchList(ctx context.Context, list WatchListExport) (WatchListImportResult, error) {
	return r.processWatchList(ctx, list, false)
}

func (r *Repository) PreviewWatchList(ctx context.Context, list WatchListExport) (WatchListImportResult, error) {
	return r.processWatchList(ctx, list, true)
}

func (r *Repository) processWatchList(ctx context.Context, list WatchListExport, preview bool) (WatchListImportResult, error) {
	if (list.Version != 1 && list.Version != 2) || list.Entries == nil || len(list.Entries) > 10000 {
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
		if season := entry.SeasonRating; season != nil &&
			(list.Version != 2 || season.Score < 1 || season.Score > 5 || season.SeasonNumber < 1 ||
				(season.PartNumber != nil && *season.PartNumber < 1) || !validWatchListMediaType(season.MediaType)) {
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
	// Ordinality is the original file order, not UUID sort or query row order.
	// Resolve one error in the same snapshot used to decide the write gate.
	const input = `WITH input AS MATERIALIZED (
		SELECT COALESCE(d.anime_id, x."animeId") AS "animeId", x."watchStatus",
			x."episodesWatched", x."watchedEpisodeNumbers", x.rating, x."seasonRating", x.ordinality::integer AS entry_number,
			d.retired_id IS NOT NULL AS redirected,
			CASE WHEN a.id IS NULL THEN 'missing_catalog_title'
			     WHEN COALESCE(x."watchedEpisodeNumbers"[cardinality(x."watchedEpisodeNumbers")], 0) > a.episode_count
			       THEN 'invalid_episode_selection'
			     WHEN x."seasonRating" IS NOT NULL AND (
			       NOT COALESCE(` + catalogHasSeasonNumber + `, false)
			       OR NOT COALESCE(` + catalogPartNumberValid + `, false)
			       OR (cm.payload->'seasonNumber') IS DISTINCT FROM (x."seasonRating"->'seasonNumber')
			       OR (cm.payload->'partNumber') IS DISTINCT FROM (x."seasonRating"->'partNumber')
			       OR a.media_type IS DISTINCT FROM (x."seasonRating"->>'mediaType'))
			       THEN 'invalid_season_rating_scope' END AS catalog_issue
		FROM ` + watchListRows + `
		LEFT JOIN anime_redirects d ON d.retired_id=x."animeId"
		LEFT JOIN anime a ON a.id=COALESCE(d.anime_id, x."animeId")
		LEFT JOIN catalog_metadata cm ON x."seasonRating" IS NOT NULL AND cm.anime_id=a.id
	), classified AS (
		SELECT entry_number, COALESCE(catalog_issue,
			CASE WHEN row_number() OVER (PARTITION BY "animeId" ORDER BY entry_number) > 1
				THEN 'duplicate_destination' END) AS reason
		FROM input
	), first_issue AS (
		SELECT entry_number, reason FROM classified
		WHERE reason IS NOT NULL ORDER BY entry_number LIMIT 1
	), validation AS (
		SELECT NOT EXISTS (SELECT 1 FROM first_issue) AS valid,
			COALESCE((SELECT entry_number FROM first_issue), 0) AS issue_entry,
			COALESCE((SELECT reason FROM first_issue), '') AS issue_reason,
			count(*) FILTER (WHERE redirected) AS redirected
		FROM input
	)`
	const previewRows = ` SELECT validation.valid, validation.issue_entry, validation.issue_reason, validation.redirected, (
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
		INSERT INTO user_ratings(user_id,anime_id,scope,season_key,score)
		SELECT $2::uuid, i.anime_id, 'SERIES', NULL::text, x.rating
		FROM inserted i JOIN input x ON x."animeId"=i.anime_id WHERE x.rating IS NOT NULL
		UNION ALL
		SELECT $2::uuid, i.anime_id, 'SEASON', '` + canonicalSeasonRatingKey + `', (x."seasonRating"->>'score')::integer
		FROM inserted i JOIN input x ON x."animeId"=i.anime_id WHERE x."seasonRating" IS NOT NULL
	) SELECT validation.valid, validation.issue_entry, validation.issue_reason, validation.redirected, (SELECT count(*) FROM inserted) FROM validation`

	var valid bool
	var issue WatchListCatalogIssue
	var result WatchListImportResult
	query := input + applyRows
	if preview {
		query = input + previewRows
	}
	err = tx.QueryRow(ctx, query, payload, owner.ID).Scan(&valid, &issue.EntryNumber, &issue.Reason, &result.Redirected, &result.Added)
	if err != nil {
		return WatchListImportResult{}, err
	}
	if !valid {
		return WatchListImportResult{}, &issue
	}
	if err := tx.Commit(ctx); err != nil {
		return WatchListImportResult{}, err
	}
	result.Skipped = len(list.Entries) - result.Added
	return result, nil
}

func validWatchListMediaType(value string) bool {
	switch value {
	case "TV", "MOVIE", "OVA", "ONA", "SPECIAL", "MUSIC", "UNKNOWN":
		return true
	}
	return false
}
