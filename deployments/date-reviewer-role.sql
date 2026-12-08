-- Optional offline reviewer. Provision credentials out of band.
DO $$ BEGIN
  CREATE ROLE anime_date_reviewer LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;
GRANT USAGE ON SCHEMA public TO anime_date_reviewer;
GRANT SELECT ON anime,anime_external_ids,catalog_metadata,data_sources,secondary_episode_date_reviews TO anime_date_reviewer;
GRANT INSERT (anime_id,mapping_id,binding,external_id,source_id,source_binding,provider,policy_url,primary_source_id,
              primary_observed_at,episode,day,reference,observed_at), UPDATE(state)
ON secondary_episode_date_reviews TO anime_date_reviewer;
GRANT SELECT ON eligible_secondary_episode_dates TO anime_date_reviewer;
