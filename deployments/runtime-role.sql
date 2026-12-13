-- Run as the migration administrator after cmd/migrate. Provision the login
-- password out of band (for example, psql's interactive \password command).
-- Never put a real password or connection URL in this public repository.
DO $role$ BEGIN
CREATE ROLE anime_runtime LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE
  NOINHERIT NOREPLICATION NOBYPASSRLS;
EXCEPTION WHEN duplicate_object THEN NULL;
END $role$;
GRANT USAGE ON SCHEMA public TO anime_runtime;
GRANT SELECT ON anime TO anime_runtime;
GRANT SELECT, INSERT, UPDATE ON users, auth_sessions, user_anime,
  watch_progress, user_ratings TO anime_runtime;

-- Export reads the remaining personal-data resources. Account deletion is
-- scoped by forced RLS; dependent records are removed by foreign-key cascades.
GRANT SELECT ON user_preferences, recommendations, recommendation_feedback,
  user_follows, notifications TO anime_runtime;
GRANT DELETE ON users TO anime_runtime;

GRANT SELECT, INSERT, UPDATE ON auth_challenges TO anime_runtime;

-- The API's cleanup loop removes credentials that expired, were revoked or
-- were consumed more than seven days ago. Migration 000077's forced RLS
-- policies limit these deletes to such rows in the trusted cleanup context.
GRANT DELETE ON auth_sessions, auth_challenges TO anime_runtime;

GRANT SELECT, INSERT, UPDATE, DELETE ON identity_outbox TO anime_runtime;

GRANT SELECT, INSERT, UPDATE, DELETE ON identity_requests TO anime_runtime;

-- Removing an owned library entry also clears its progress and ratings.
GRANT DELETE ON user_anime, watch_progress, user_ratings TO anime_runtime;

-- Reviewed public catalog facts only; ingestion remains administrator-only.
GRANT SELECT ON catalog_metadata, anime_relations, airing_schedule TO anime_runtime;
GRANT SELECT (id, provider_key) ON data_sources TO anime_runtime;

-- Owner-scoped release subscriptions and in-app materialization use forced RLS.
GRANT INSERT,UPDATE,DELETE ON user_follows TO anime_runtime;
GRANT INSERT,UPDATE ON notifications TO anime_runtime;
GRANT SELECT ON domain_events TO anime_runtime;

-- Evidence-backed recommendations and owned declared preferences.
GRANT SELECT ON anime_features,anime_feature_observations TO anime_runtime;
GRANT INSERT,UPDATE,DELETE ON user_preferences TO anime_runtime;

-- Completed-pass snapshots are append-only through the API; parent deletion cascades.
GRANT SELECT,INSERT ON watch_cycles TO anime_runtime;

-- Exact public title identities only; external_url and audit payloads stay unreadable.
GRANT SELECT(anime_id,provider,external_id) ON anime_external_ids TO anime_runtime;

-- Public field provenance only; values, review references, hashes/audits and
-- unprojected primary payloads stay unreadable through these operator tables.
GRANT SELECT(anime_id,field,revision,mode,source_id,observed_at) ON catalog_field_choices TO anime_runtime;

GRANT SELECT,INSERT,DELETE ON personal_match_dismissals TO anime_runtime;

-- Shared analyst limits store only bounded counters and a time window.
GRANT SELECT,INSERT,UPDATE ON catalog_analysis_owner_budget TO anime_runtime;
GRANT SELECT,UPDATE ON catalog_analysis_global_budget TO anime_runtime;

GRANT SELECT,INSERT,UPDATE,DELETE ON release_email_jobs TO anime_runtime;
GRANT SELECT,INSERT,UPDATE,DELETE ON release_push_subscriptions TO anime_runtime;

-- Reapply after logical restores that omitted function ACLs.
REVOKE ALL ON FUNCTION review_continuity_retraction(uuid, uuid, uuid[], text, boolean) FROM PUBLIC;

-- Discovery title feedback is private and subject to forced owner RLS.
GRANT SELECT,INSERT,UPDATE,DELETE ON discovery_title_feedback TO anime_runtime;

REVOKE ALL ON FUNCTION review_continuity_addition(uuid, uuid, text, text, boolean) FROM PUBLIC;

GRANT SELECT(retired_id,anime_id) ON anime_redirects TO anime_runtime;
REVOKE ALL ON FUNCTION review_catalog_placeholder_merge(uuid, uuid, uuid[], text, boolean) FROM PUBLIC;
REVOKE ALL ON FUNCTION guard_retired_anime_identity() FROM PUBLIC;

GRANT SELECT ON served_secondary_episode_dates TO anime_runtime;
