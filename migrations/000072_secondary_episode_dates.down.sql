DO $$ BEGIN
  IF EXISTS (SELECT 1 FROM secondary_episode_date_reviews) THEN
    RAISE EXCEPTION 'Archive and explicitly retire date reviews before downgrade';
  END IF;
END $$;
DROP TRIGGER guard_secondary_episode_date_decision ON secondary_episode_date_reviews;
DROP FUNCTION guard_secondary_episode_date_decision();
DROP VIEW served_secondary_episode_dates;
DROP VIEW eligible_secondary_episode_dates;
DROP TABLE secondary_episode_date_reviews;
DROP TRIGGER renew_episode_date_binding ON anime_external_ids;
DROP TRIGGER renew_source_date_binding ON data_sources;
ALTER TABLE data_sources DROP COLUMN date_binding;
DROP FUNCTION renew_episode_date_binding();
ALTER TABLE anime_external_ids DROP COLUMN date_binding;
