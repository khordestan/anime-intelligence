package postgres

import (
	"context"
	"errors"
	"strings"
)

var ErrFollowRelinkConflict = errors.New("follow or destination changed")

// RelinkFollow replaces an explicitly reviewed follow and starts notification
// eligibility at correction time, or keeps a reviewed destination.
func (r *Repository) RelinkFollow(ctx context.Context, source, target string, expected Follow, destination *Follow, reviewSelectedScopes bool) (bool, error) {
	if strings.EqualFold(source, target) {
		return false, ErrFollowRelinkConflict
	}
	if expected.Scope != "ANIME" && expected.Scope != "FRANCHISE" {
		return false, ErrFollowScope
	}
	switch expected.Track {
	case "RAW", "SUB", "DUB", "UNKNOWN", "ALL":
	default:
		return false, ErrReleaseTrack
	}
	// Default values are unused when the destination must be empty.
	var retained Follow
	if destination != nil {
		retained = *destination
	}
	tx, owner, err := r.db.productTx(ctx, r.token)
	if err != nil {
		return false, err
	}
	defer rollback(tx)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,742019685))`, owner.ID); err != nil {
		return false, err
	}

	var destinationExists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM anime WHERE id=$1)`, target).Scan(&destinationExists); err != nil {
		return false, err
	}
	if !destinationExists {
		return false, nil
	}

	// A single owner lock serializes follow creation, updates and removals.
	// The default checks the whole title. Scoped review only removes the selected source row.
	tag, err := tx.Exec(ctx, `DELETE FROM user_follows f
		WHERE f.user_id=$1 AND f.anime_id=$2 AND f.follow_scope=$3 AND f.release_track=$4
		  AND f.created_at=$5 AND (f.schedule_notices_since IS NOT NULL)=$6
		  AND ($13::boolean OR (SELECT count(*) FROM user_follows WHERE user_id=$1 AND anime_id=$2)=1)
		  AND (SELECT CASE WHEN NOT $8::boolean THEN count(*)=0
			ELSE count(*)=1 AND bool_and(d.created_at=$9 AND d.follow_scope=$10 AND d.release_track=$11
				AND (d.schedule_notices_since IS NOT NULL)=$12)
			END FROM user_follows d WHERE d.user_id=$1 AND d.anime_id=$7
			AND (NOT $13 OR NOT $8 OR d.follow_scope=$10))`,
		owner.ID, source, expected.Scope, expected.Track, expected.CreatedAt, expected.ScheduleNotices, target, destination != nil, retained.CreatedAt, retained.Scope, retained.Track, retained.ScheduleNotices, reviewSelectedScopes)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() != 1 {
		return false, ErrFollowRelinkConflict
	}

	if destination != nil {
		return true, tx.Commit(ctx)
	}

	_, err = tx.Exec(ctx, `INSERT INTO user_follows (user_id,anime_id,follow_scope,release_track,created_at,schedule_notices_since)
		VALUES($1,$2,$3,$4,statement_timestamp(),CASE WHEN $5 THEN statement_timestamp() END)`,
		owner.ID, target, expected.Scope, expected.Track, expected.ScheduleNotices)
	if err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}
