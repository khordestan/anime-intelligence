package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/khordestan/anime-intelligence/internal/platform/password"
)

// AccountExport contains personal product data only. Credential hashes,
// session digests, lockout metadata, and other accounts are never included.
type AccountExport struct {
	SchemaVersion     int                        `json:"schemaVersion"`
	ExportedAt        time.Time                  `json:"exportedAt"`
	User              User                       `json:"user"`
	ReleasePushSince  *time.Time                 `json:"releasePushSince,omitempty"`
	ReleaseEmailSince *time.Time                 `json:"releaseEmailSince,omitempty"`
	Data              map[string]json.RawMessage `json:"data"`
	DataNotices       []DataNotice               `json:"dataNotices,omitempty"`
}

// DataNotice is the attribution and license notice that must travel with
// exported third-party data. Only fixed, reviewed text and links are used.
type DataNotice struct {
	Provider   string   `json:"provider"`
	AppliesTo  []string `json:"appliesTo"`
	Credit     string   `json:"credit"`
	SourceURL  string   `json:"sourceUrl"`
	License    string   `json:"license"`
	LicenseURL string   `json:"licenseUrl"`
	Notice     string   `json:"notice"`
}

// tvmazeNotice covers schedule notices whose dates were adapted from TVmaze.
var tvmazeNotice = DataNotice{
	Provider:   "tvmaze",
	AppliesTo:  []string{"notifications"},
	Credit:     "TVmaze",
	SourceURL:  "https://www.tvmaze.com/",
	License:    "CC BY-SA 4.0",
	LicenseURL: "https://creativecommons.org/licenses/by-sa/4.0/",
	Notice:     "Some exported notifications contain schedule data from TVmaze, adapted under CC BY-SA 4.0. Schedules are unconfirmed predictions. If you share this data, keep this credit and license link, say that it was adapted, and share adaptations under the same license.",
}

func (d *DB) ExportAccount(ctx context.Context, token string) (AccountExport, error) {
	var out AccountExport
	var err error
	for range 3 {
		out, err = d.exportAccountSnapshot(ctx, token)
		var conflict *pgconn.PgError
		if !errors.As(err, &conflict) || (conflict.Code != "40001" && conflict.Code != "40P01") || ctx.Err() != nil {
			return out, err
		}
	}
	return out, err
}
func (d *DB) exportAccountSnapshot(ctx context.Context, token string) (AccountExport, error) {
	// One repeatable-read snapshot keeps tracker/progress/rating data consistent
	// even when another session updates the account while export is running.
	tx, u, err := d.sessionTxOptions(ctx, token, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return AccountExport{}, err
	}
	defer rollback(tx)
	out := AccountExport{SchemaVersion: 1, User: u, Data: map[string]json.RawMessage{}}
	if err = tx.QueryRow(ctx, `SELECT transaction_timestamp(), release_email_since, (SELECT created_at FROM release_push_subscriptions WHERE user_id=$1) FROM users WHERE id=$1`, u.ID).Scan(&out.ExportedAt, &out.ReleaseEmailSince, &out.ReleasePushSince); err != nil {
		return AccountExport{}, err
	}
	for _, table := range []struct{ key, name string }{
		{"tracker", "user_anime"}, {"watchCycles", "watch_cycles"}, {"ratings", "user_ratings"}, {"progress", "watch_progress"},
		{"preferences", "user_preferences"}, {"recommendations", "recommendations"},
		{"analysisUsage", "catalog_analysis_owner_budget"}, {"feedback", "recommendation_feedback"}, {"personalMatchDismissals", "personal_match_dismissals"}, {"discoveryTitleFeedback", "discovery_title_feedback"}, {"follows", "user_follows"}, {"notifications", "notifications"},
	} {
		var data []byte
		// The identifiers come only from this fixed server-owned allowlist.
		orderKey := "id"
		switch table.name {
		case "personal_match_dismissals", "discovery_title_feedback":
			orderKey = "anime_id"
		case "catalog_analysis_owner_budget":
			orderKey = "user_id"
		}
		err = tx.QueryRow(ctx, `SELECT COALESCE(jsonb_agg(to_jsonb(item) ORDER BY item.`+pgx.Identifier{orderKey}.Sanitize()+`),'[]'::jsonb) FROM (SELECT * FROM `+pgx.Identifier{table.name}.Sanitize()+` WHERE user_id=$1) item`, u.ID).Scan(&data)
		if err != nil {
			return AccountExport{}, err
		}
		out.Data[table.key] = data
	}
	// Schedule-change notices quote provider dates. Release confirmations never
	// come from TVmaze, so the linked event's provider is the deciding fact.
	var tvmaze bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM notifications n JOIN domain_events e ON e.id=n.event_id
		WHERE n.user_id=$1 AND e.payload->>'provider'='tvmaze')`, u.ID).Scan(&tvmaze); err != nil {
		return AccountExport{}, err
	}
	if tvmaze {
		out.DataNotices = []DataNotice{tvmazeNotice}
	}
	return out, tx.Commit(ctx)
}

// DeleteAccount requires both a current authenticated session and the current
// password. The database's foreign keys cascade all user-owned records.
func (d *DB) DeleteAccount(ctx context.Context, token, value string) error {
	if len(value) > password.MaxBytes {
		return ErrReauthentication
	}
	tx, u, err := d.sessionTxWithUserLock(ctx, token, pgx.TxOptions{}, true)
	if err != nil {
		return err
	}
	defer rollback(tx)
	var encoded *string
	err = tx.QueryRow(ctx, `SELECT password_hash FROM users WHERE id=$1`, u.ID).Scan(&encoded)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrUnauthorized
	}
	if err != nil {
		return err
	}
	hash := d.dummyHash
	if encoded != nil {
		hash = *encoded
	}
	if !password.Verify(hash, value) || encoded == nil {
		return denyReauthentication(ctx, tx, u.ID)
	}
	tag, err := tx.Exec(ctx, `DELETE FROM users WHERE id=$1 AND password_hash=$2`, u.ID, hash)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrUnauthorized
	}
	return tx.Commit(ctx)
}

var ErrReauthentication = errors.New("current password is incorrect")

// ChangePassword requires reauthentication and atomically invalidates every
// credential issued before the password change, including the caller's.
func (d *DB) ChangePassword(ctx context.Context, token, current, next string) error {
	if len(current) > password.MaxBytes {
		return ErrReauthentication
	}
	tx, u, err := d.sessionTxWithUserLock(ctx, token, pgx.TxOptions{}, true)
	if err != nil {
		return err
	}
	defer rollback(tx)
	var encoded *string
	if err = tx.QueryRow(ctx, `SELECT password_hash FROM users WHERE id=$1`, u.ID).Scan(&encoded); err != nil {
		return err
	}
	hash := d.dummyHash
	if encoded != nil {
		hash = *encoded
	}
	if !password.Verify(hash, current) || encoded == nil {
		return denyReauthentication(ctx, tx, u.ID)
	}
	replacement, err := password.Hash(next)
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE users SET password_hash=$2,updated_at=now(),failed_login_count=0,login_failure_started_at=NULL,locked_until=NULL WHERE id=$1`, u.ID, replacement); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE auth_sessions SET revoked_at=now() WHERE user_id=$1 AND revoked_at IS NULL`, u.ID); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE auth_challenges SET revoked_at=now() WHERE user_id=$1 AND consumed_at IS NULL AND revoked_at IS NULL`, u.ID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// The operation already holds the exclusive account lock. Persist shared
// failure state before returning; a rollback must never erase a charged guess.
func denyReauthentication(ctx context.Context, tx pgx.Tx, userID string) error {
	if err := recordPasswordFailure(ctx, tx, userID); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return ErrReauthentication
}
