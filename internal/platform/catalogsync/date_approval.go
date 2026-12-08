package catalogsync

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
)

type DateDecision struct {
	Receipt string               `json:"receipt"`
	State   string               `json:"state"`
	Review  *SecondaryDateReview `json:"review,omitempty"`
}

func dateDecisionTx(ctx context.Context, conn *pgx.Conn, work func(pgx.Tx) (DateDecision, error)) (DateDecision, error) {
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return DateDecision{}, ErrImport
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = tx.Rollback(cleanup)
	}()
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(742019684)"); err != nil {
		return DateDecision{}, ErrImport
	}
	result, err := work(tx)
	if err != nil {
		return DateDecision{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return DateDecision{}, ErrImport
	}
	return result, nil
}

// PrepareSecondaryDate records one pending decision. Its receipt refers to the
// exact proposal, mapping incarnation and primary snapshot the operator saw.
func PrepareSecondaryDate(ctx context.Context, conn *pgx.Conn, s feed.Snapshot, now time.Time, id, ref string) (DateDecision, error) {
	return dateDecisionTx(ctx, conn, func(tx pgx.Tx) (DateDecision, error) {
		review, err := compareSecondaryDates(ctx, tx, s, now, id, ref)
		if err != nil {
			return DateDecision{}, err
		}
		if len(review.Comparisons) != 1 || review.Comparisons[0].Outcome != "missing_primary" {
			return DateDecision{}, ErrConflict
		}
		row := review.Comparisons[0].Proposed
		// Comparison and insertion share the same snapshot, including the mapping
		// and source bindings. The read view independently fences later changes.
		var result DateDecision
		err = tx.QueryRow(ctx, `INSERT INTO secondary_episode_date_reviews
   (anime_id,mapping_id,binding,external_id,source_id,source_binding,provider,policy_url,primary_source_id,primary_observed_at,episode,day,reference,observed_at)
   SELECT x.anime_id,x.id,x.date_binding,x.external_id,s.id,s.date_binding,s.provider_key,s.policy_url,m.source_id,m.observed_at,$6,$7::date,$8,$9
   FROM anime_external_ids x JOIN data_sources s ON s.provider_key=x.provider AND s.enabled AND s.policy_url<>''
   JOIN catalog_metadata m ON m.anime_id=x.anime_id JOIN data_sources p ON p.id=m.source_id
   WHERE x.anime_id=$1 AND x.provider=$2 AND x.external_id=$3 AND p.provider_key=$4 AND m.observed_at=$5
   ON CONFLICT (binding,episode) WHERE state<>'withdrawn' DO NOTHING RETURNING receipt::text,state`,
			id, s.Provider, review.ExternalID, review.PrimaryProvider, review.PrimaryObservedAt, row.Number, row.Date, ref, s.ObservedAt).Scan(&result.Receipt, &result.State)
		if errors.Is(err, pgx.ErrNoRows) {
			err = tx.QueryRow(ctx, `SELECT e.receipt::text,e.state FROM eligible_secondary_episode_dates e JOIN secondary_episode_date_reviews r USING(receipt)
    WHERE e.anime_id=$1 AND e.provider=$2 AND r.external_id=$3 AND e.episode=$4 AND e.day=$5::date AND e.reference=$6 AND r.observed_at=$7`,
				id, s.Provider, review.ExternalID, row.Number, row.Date, ref, s.ObservedAt).Scan(&result.Receipt, &result.State)
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return DateDecision{}, ErrConflict
		}
		if err != nil {
			return DateDecision{}, ErrImport
		}
		result.Review = &review
		return result, nil
	})
}

// Withdrawal also works after mappings or authority have changed. A withdrawn
// receipt cannot be accepted again; restoring evidence requires a fresh preview.
func DecideSecondaryDate(ctx context.Context, conn *pgx.Conn, receipt string, withdraw bool) (DateDecision, error) {
	return dateDecisionTx(ctx, conn, func(tx pgx.Tx) (DateDecision, error) {
		var result DateDecision
		query := `UPDATE secondary_episode_date_reviews r SET state='accepted' WHERE receipt=$1
    AND EXISTS(SELECT 1 FROM eligible_secondary_episode_dates e WHERE e.receipt=r.receipt) RETURNING receipt::text,state`
		if withdraw {
			query = `UPDATE secondary_episode_date_reviews SET state='withdrawn' WHERE receipt=$1 RETURNING receipt::text,state`
		}
		err := tx.QueryRow(ctx, query, receipt).Scan(&result.Receipt, &result.State)
		if errors.Is(err, pgx.ErrNoRows) {
			return DateDecision{}, ErrConflict
		}
		if err != nil {
			return DateDecision{}, ErrImport
		}
		return result, nil
	})
}
