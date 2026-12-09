-- DESTRUCTIVE, OFFLINE RECOVERY ONLY. Run against an isolated restored database
-- as its recovery administrator, with all API/worker instances stopped.
-- This blocks password login until a fresh reset, revokes sessions/proofs and
-- discards ALL restored identity requests/mail. No queue keys are needed.
-- Reconcile post-backup deletions/account changes before permitting recovery.
-- Set app.recovery_expected_database in this connection to the separately
-- recorded name of the isolated target. See docs/BACKUP_RECOVERY.md.
-- This is deliberately not a migration.
BEGIN;
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '30s';
SET LOCAL search_path = pg_catalog, public;
DO $guard$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles
                 WHERE rolname = current_user AND (rolsuper OR rolbypassrls)) THEN
    RAISE EXCEPTION 'offline recovery requires an RLS-bypassing administrator';
  END IF;
  -- Never infer confirmation from the connection itself. A wrong service
  -- selection must fail before touching even one product/account row.
  IF nullif(pg_catalog.current_setting('app.recovery_expected_database', true), '')
       IS DISTINCT FROM pg_catalog.current_database()::text THEN
    RAISE EXCEPTION 'offline recovery requires an explicit matching target database name'
      USING ERRCODE = '55000';
  END IF;
  -- Require a new explicit confirmation for another successful execution
  -- on this same connection. Failures still roll back the whole transaction.
  PERFORM pg_catalog.set_config('app.recovery_expected_database', '', false);
END $guard$;

LOCK TABLE public.users, public.auth_sessions, public.auth_challenges,
  public.identity_requests, public.identity_outbox, public.release_email_jobs, public.release_push_subscriptions IN ACCESS EXCLUSIVE MODE;

-- Password reset clears locked_until; disabled accounts remain disabled.
UPDATE public.users SET locked_until = CASE WHEN disabled_at IS NULL THEN 'infinity' ELSE locked_until END,
     updated_at = CASE WHEN disabled_at IS NULL THEN now() ELSE updated_at END,
     release_email_since = NULL;
UPDATE public.auth_sessions SET revoked_at = now() WHERE revoked_at IS NULL;
UPDATE public.auth_challenges SET revoked_at = now()
 WHERE consumed_at IS NULL AND revoked_at IS NULL;
DELETE FROM public.identity_requests;
DELETE FROM public.identity_outbox;
DELETE FROM public.release_email_jobs;
DELETE FROM public.release_push_subscriptions;
COMMIT;
