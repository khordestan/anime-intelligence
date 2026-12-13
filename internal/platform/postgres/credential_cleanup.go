package postgres

import "context"

// CredentialCleanupBatch bounds the rows removed from each table per call.
const CredentialCleanupBatch = 500

// CredentialCleanup reports how many dead credential rows one call removed.
type CredentialCleanup struct {
	Sessions   int64
	Challenges int64
}

// PurgeExpiredCredentials deletes bearer sessions and identity proofs that
// expired, were revoked or were consumed more than seven days ago. Forced RLS
// policies from migration 000077 enforce the same retention, so a caller
// cannot remove a usable or recently used credential. Each call removes at most
// CredentialCleanupBatch rows per table and skips rows that another
// transaction has locked, so it never waits behind account or session locks.
// Deleting a proof cascades to its completed delivery metadata.
func (d *DB) PurgeExpiredCredentials(ctx context.Context) (CredentialCleanup, error) {
	var result CredentialCleanup
	tx, err := d.begin(ctx)
	if err != nil {
		return result, err
	}
	defer rollback(tx)
	if _, err = tx.Exec(ctx, `SELECT set_config('app.credential_cleanup','on',true)`); err != nil {
		return result, err
	}
	tag, err := tx.Exec(ctx, `DELETE FROM auth_sessions WHERE id IN (
  SELECT id FROM auth_sessions
  WHERE expires_at < now() - interval '7 days' OR revoked_at < now() - interval '7 days'
  LIMIT $1 FOR UPDATE SKIP LOCKED)`, CredentialCleanupBatch)
	if err != nil {
		return result, err
	}
	result.Sessions = tag.RowsAffected()
	tag, err = tx.Exec(ctx, `DELETE FROM auth_challenges WHERE id IN (
  SELECT id FROM auth_challenges
  WHERE expires_at < now() - interval '7 days' OR revoked_at < now() - interval '7 days'
    OR consumed_at < now() - interval '7 days'
  LIMIT $1 FOR UPDATE SKIP LOCKED)`, CredentialCleanupBatch)
	if err != nil {
		return result, err
	}
	result.Challenges = tag.RowsAffected()
	if err = tx.Commit(ctx); err != nil {
		return CredentialCleanup{}, err
	}
	return result, nil
}
