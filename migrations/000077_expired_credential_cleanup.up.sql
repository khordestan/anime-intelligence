-- Dead bearer sessions and identity proofs can be removed after a fixed
-- retention. A session or proof is dead once it has expired, been revoked
-- or been consumed; none of these states can be reversed, so a deleted row
-- could never have authenticated again.
--
-- app.credential_cleanup is trusted application context, like app.user_id
-- and app.delivery_worker. Only the API's cleanup loop sets it. Even with it
-- set, these policies expose nothing that is still usable or was still usable
-- within the last seven days, and they allow no INSERT and no row change.
--
-- SELECT ... FOR UPDATE SKIP LOCKED checks UPDATE policies too, so each table
-- has a lock-only UPDATE policy: its USING clause lets the cleanup lock a
-- dead row, and WITH CHECK (false) makes any actual update through it fail.
CREATE POLICY auth_sessions_cleanup_select ON auth_sessions FOR SELECT
 USING (current_setting('app.credential_cleanup', true) = 'on'
   AND (expires_at < now() - interval '7 days' OR revoked_at < now() - interval '7 days'));
CREATE POLICY auth_sessions_cleanup_delete ON auth_sessions FOR DELETE
 USING (current_setting('app.credential_cleanup', true) = 'on'
   AND (expires_at < now() - interval '7 days' OR revoked_at < now() - interval '7 days'));
CREATE POLICY auth_sessions_cleanup_lock ON auth_sessions FOR UPDATE
 USING (current_setting('app.credential_cleanup', true) = 'on'
   AND (expires_at < now() - interval '7 days' OR revoked_at < now() - interval '7 days'))
 WITH CHECK (false);

CREATE POLICY auth_challenges_cleanup_select ON auth_challenges FOR SELECT
 USING (current_setting('app.credential_cleanup', true) = 'on'
   AND (expires_at < now() - interval '7 days' OR revoked_at < now() - interval '7 days'
     OR consumed_at < now() - interval '7 days'));
CREATE POLICY auth_challenges_cleanup_delete ON auth_challenges FOR DELETE
 USING (current_setting('app.credential_cleanup', true) = 'on'
   AND (expires_at < now() - interval '7 days' OR revoked_at < now() - interval '7 days'
     OR consumed_at < now() - interval '7 days'));
CREATE POLICY auth_challenges_cleanup_lock ON auth_challenges FOR UPDATE
 USING (current_setting('app.credential_cleanup', true) = 'on'
   AND (expires_at < now() - interval '7 days' OR revoked_at < now() - interval '7 days'
     OR consumed_at < now() - interval '7 days'))
 WITH CHECK (false);

-- Expired-row scans for challenges; sessions already index expires_at.
CREATE INDEX auth_challenges_expiry_idx ON auth_challenges(expires_at);
