DO $rollback$
BEGIN
  LOCK TABLE anime IN ACCESS EXCLUSIVE MODE;
  LOCK TABLE anime_redirects IN ACCESS EXCLUSIVE MODE;
  IF EXISTS (
    SELECT 1 FROM anime_redirects WHERE retained_cancellation_event_id IS NOT NULL
      AND retained_cancellation_correction_id IS NULL
  ) THEN
    RAISE EXCEPTION 'refusing to drop retained active cancellation evidence';
  END IF;
  ALTER TABLE anime_redirects DROP CONSTRAINT anime_redirects_retained_correction_requires_cancellation,
    ADD CONSTRAINT anime_redirects_retained_cancellation_pair
      CHECK ((retained_cancellation_event_id IS NULL) = (retained_cancellation_correction_id IS NULL));
END
$rollback$;

DROP FUNCTION review_catalog_active_cancellation_merge(uuid, uuid, uuid[], text, text, boolean);
