package catalogsync

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// ReleaseEvidenceCoverage keeps primary date-only facts and recorded plans
// separate from latest per-track schedule predictions and timed confirmations.
type ReleaseEvidenceCoverage struct {
	PredictionRows        int `json:"predictionRows"`
	PrimaryCalendarTitles int `json:"primaryCalendarTitles"`
	PrimaryCalendarDates  int `json:"primaryCalendarDates"`
	PrimaryYearPlans      int `json:"primaryYearPlans"`
	PrimaryMonthPlans     int `json:"primaryMonthPlans"`
	PrimaryDayPlans       int `json:"primaryDayPlans"`
}

func (c ReleaseEvidenceCoverage) valid(observedTitles, unconfirmedRows int) bool {
	return c.PredictionRows >= 0 && c.PredictionRows <= unconfirmedRows &&
		c.PrimaryCalendarTitles >= 0 && c.PrimaryCalendarTitles <= observedTitles &&
		c.PrimaryCalendarDates >= c.PrimaryCalendarTitles &&
		c.PrimaryYearPlans >= 0 && c.PrimaryYearPlans <= observedTitles &&
		c.PrimaryMonthPlans >= 0 && c.PrimaryMonthPlans <= observedTitles-c.PrimaryYearPlans &&
		c.PrimaryDayPlans >= 0 && c.PrimaryDayPlans <= observedTitles-c.PrimaryYearPlans-c.PrimaryMonthPlans
}

func inspectReleaseEvidence(ctx context.Context, tx pgx.Tx, out *Status) error {
	coverage := &out.ReleaseEvidence
	if err := tx.QueryRow(ctx, `SELECT count(*),
        count(*) FILTER (WHERE actual_released_at IS NOT NULL),
        count(*) FILTER (WHERE actual_released_at IS NULL AND scheduled_at IS NOT NULL)
	    FROM (SELECT DISTINCT ON (anime_id,episode_number,release_track) scheduled_at,actual_released_at
	      FROM airing_schedule ORDER BY anime_id,episode_number,release_track,revision DESC) latest`).
		Scan(&out.EpisodeSchedules, &out.ConfirmedEpisodes, &coverage.PredictionRows); err != nil {
		return err
	}
	// The catalog dashboard may overlay reviewed secondary dates. This
	// diagnostic counts selected primary observations only, the same basis
	// as existing metadata presence metrics. No approval or freshness follows.
	return tx.QueryRow(ctx, `WITH primary_facts AS (
	    SELECT COALESCE(b.payload,m.payload) AS payload
	    FROM catalog_metadata m LEFT JOIN catalog_base_metadata b ON b.anime_id=m.anime_id
	  ), fields AS (
	    SELECT CASE WHEN jsonb_typeof(payload->'confirmedEpisodeDates')='array'
	           THEN jsonb_array_length(payload->'confirmedEpisodeDates') ELSE 0 END AS days,
	           length(payload->'premierePlan'->>'period') AS precision
	    FROM primary_facts
	  ) SELECT count(*) FILTER (WHERE days>0), COALESCE(sum(days),0),
	           count(*) FILTER (WHERE precision=4), count(*) FILTER (WHERE precision=7), count(*) FILTER (WHERE precision=10)
	    FROM fields`).
		Scan(&coverage.PrimaryCalendarTitles, &coverage.PrimaryCalendarDates, &coverage.PrimaryYearPlans, &coverage.PrimaryMonthPlans, &coverage.PrimaryDayPlans)
}
