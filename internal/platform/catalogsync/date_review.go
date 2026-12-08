package catalogsync

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
	"github.com/khordestan/anime-intelligence/internal/providers/shoboi"
)

type DateComparison struct {
	Proposed feed.ConfirmedEpisodeDate  `json:"proposed"`
	Primary  *feed.ConfirmedEpisodeDate `json:"primary,omitempty"`
	Outcome  string                     `json:"outcome"`
}

type SecondaryDateReview struct {
	AnimeID           string           `json:"animeId"`
	ExternalID        string           `json:"externalId"`
	Provider          string           `json:"proposedProvider"`
	ObservedAt        time.Time        `json:"proposedObservedAt"`
	PrimaryProvider   string           `json:"primaryProvider"`
	PrimaryObservedAt time.Time        `json:"primaryObservedAt"`
	Comparisons       []DateComparison `json:"comparisons"`
}

// ReviewSecondaryDates compares one independently identified installment and one
// operator-reviewed reference against the currently served primary date evidence.
func ReviewSecondaryDates(ctx context.Context, conn *pgx.Conn, s feed.Snapshot, now time.Time, animeID, reference string) (SecondaryDateReview, error) {
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return SecondaryDateReview{}, ErrImport
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = tx.Rollback(cleanup)
	}()
	return compareSecondaryDates(ctx, tx, s, now, animeID, reference)
}

func compareSecondaryDates(ctx context.Context, tx pgx.Tx, s feed.Snapshot, now time.Time, animeID, reference string) (SecondaryDateReview, error) {
	var result SecondaryDateReview
	if s.Validate(now) != nil || s.Provider == shoboi.Provider || len(s.Titles) != 1 || animeID == "" || reference == "" {
		return result, feed.ErrInvalid
	}
	title := s.Titles[0]
	if len(title.ConfirmedEpisodeDates) == 0 || len(title.Episodes) != 0 {
		return result, feed.ErrInvalid
	}
	for _, date := range title.ConfirmedEpisodeDates {
		if date.Reference != reference {
			return result, feed.ErrInvalid
		}
	}
	var approved bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM data_sources WHERE provider_key=$1 AND enabled AND COALESCE(policy_url,'')<>'')`, s.Provider).Scan(&approved)
	if err != nil {
		return result, ErrImport
	}
	if !approved {
		return result, ErrSource
	}
	var total *int
	var primaryJSON []byte
	err = tx.QueryRow(ctx, `SELECT a.episode_count,p.provider_key,m.observed_at,COALESCE(m.payload->'confirmedEpisodeDates','[]'::jsonb)
 FROM anime_external_ids x JOIN anime a ON a.id=x.anime_id JOIN catalog_metadata m ON m.anime_id=a.id
 JOIN data_sources p ON p.id=m.source_id
 WHERE x.provider=$1 AND x.external_id=$2 AND a.id::text=$3 AND p.provider_key<>$1
 AND NOT EXISTS (
   SELECT FROM (VALUES (m.payload->'seasonNumber', $4::integer),
                       (m.payload->'partNumber', $5::integer)) AS v(retained, incoming)
   WHERE incoming>0 AND jsonb_typeof(retained)='number' AND retained>'0'::jsonb
     AND retained<>to_jsonb(incoming)
 )`, s.Provider, title.ExternalID, animeID, title.SeasonNumber, title.PartNumber).Scan(&total, &result.PrimaryProvider, &result.PrimaryObservedAt, &primaryJSON)
	if errors.Is(err, pgx.ErrNoRows) {
		return SecondaryDateReview{}, ErrConflict
	}
	if err != nil {
		return SecondaryDateReview{}, ErrImport
	}
	var primary []feed.ConfirmedEpisodeDate
	if json.Unmarshal(primaryJSON, &primary) != nil {
		return SecondaryDateReview{}, ErrImport
	}
	byNumber := make(map[int]*feed.ConfirmedEpisodeDate, len(primary))
	for i := range primary {
		byNumber[primary[i].Number] = &primary[i]
	}
	result.AnimeID, result.ExternalID, result.Provider, result.ObservedAt = animeID, title.ExternalID, s.Provider, s.ObservedAt
	for _, date := range title.ConfirmedEpisodeDates {
		if total != nil && date.Number > *total {
			return SecondaryDateReview{}, ErrConflict
		}
		existing := byNumber[date.Number]
		outcome := "missing_primary"
		if existing != nil {
			if existing.Date == date.Date {
				outcome = "agreement"
			} else {
				outcome = "conflict"
			}
		}
		result.Comparisons = append(result.Comparisons, DateComparison{date, existing, outcome})
	}
	return result, nil
}
