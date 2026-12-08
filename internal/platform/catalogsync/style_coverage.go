package catalogsync

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// CheckDiagnosticsReader permits the fixed aggregate view in addition to the
// existing public catalog tables. Other views, private tables and definer
// functions remain rejected through the common privilege check.
func CheckDiagnosticsReader(ctx context.Context, conn *pgx.Conn) error {
	return checkPublicRole(ctx, conn, false, true)
}

type ReviewedStyleCoverage struct {
	ObservedAt                  time.Time `json:"observedAt"`
	Titles                      int64     `json:"titles"`
	TitlesWithPositive          int64     `json:"titlesWithPositive"`
	TitlesWithWithdrawalsOnly   int64     `json:"titlesWithWithdrawalsOnly"`
	TitlesWithoutEligibleReview int64     `json:"titlesWithoutEligibleReview"`
}

func InspectReviewedStyleCoverage(ctx context.Context, conn *pgx.Conn) (ReviewedStyleCoverage, error) {
	out := ReviewedStyleCoverage{}
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return out, ErrStatus
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = tx.Rollback(cleanup)
	}()
	if _, err = tx.Exec(ctx, "SET LOCAL statement_timeout='2s'"); err != nil {
		return out, ErrStatus
	}
	err = tx.QueryRow(ctx, `SELECT observed_at,titles,titles_with_positive,titles_with_withdrawals_only,
		titles_without_eligible_review FROM public.catalog_reviewed_style_coverage`).Scan(&out.ObservedAt, &out.Titles,
		&out.TitlesWithPositive, &out.TitlesWithWithdrawalsOnly, &out.TitlesWithoutEligibleReview)
	if err != nil || out.Titles < 0 || out.TitlesWithPositive < 0 || out.TitlesWithWithdrawalsOnly < 0 ||
		out.TitlesWithoutEligibleReview < 0 || out.TitlesWithPositive+out.TitlesWithWithdrawalsOnly+
		out.TitlesWithoutEligibleReview != out.Titles || out.ObservedAt.IsZero() {
		return ReviewedStyleCoverage{}, ErrStatus
	}
	if err = tx.Commit(ctx); err != nil {
		return ReviewedStyleCoverage{}, ErrStatus
	}
	out.ObservedAt = out.ObservedAt.UTC()
	return out, nil
}
