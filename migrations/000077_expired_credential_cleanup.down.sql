DROP INDEX IF EXISTS auth_challenges_expiry_idx;
DROP POLICY IF EXISTS auth_challenges_cleanup_lock ON auth_challenges;
DROP POLICY IF EXISTS auth_challenges_cleanup_delete ON auth_challenges;
DROP POLICY IF EXISTS auth_challenges_cleanup_select ON auth_challenges;
DROP POLICY IF EXISTS auth_sessions_cleanup_lock ON auth_sessions;
DROP POLICY IF EXISTS auth_sessions_cleanup_delete ON auth_sessions;
DROP POLICY IF EXISTS auth_sessions_cleanup_select ON auth_sessions;
