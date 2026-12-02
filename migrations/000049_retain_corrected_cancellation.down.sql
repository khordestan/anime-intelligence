DO $rollback$
BEGIN
  LOCK TABLE anime IN ACCESS EXCLUSIVE MODE;
  LOCK TABLE anime_redirects IN ACCESS EXCLUSIVE MODE;
  IF EXISTS (SELECT 1 FROM anime_redirects WHERE retained_cancellation_event_id IS NOT NULL) THEN
    RAISE EXCEPTION 'refusing to drop retained cancellation and correction evidence';
  END IF;
END
$rollback$;

DROP TRIGGER suppress_retained_title_cancellation ON domain_events;
DROP FUNCTION suppress_retained_title_cancellation();
DROP FUNCTION review_catalog_corrected_cancellation_merge(uuid, uuid, uuid[], text, text, boolean);
ALTER TABLE anime_redirects DROP COLUMN retained_cancellation_event_id,DROP COLUMN retained_cancellation_correction_id;
