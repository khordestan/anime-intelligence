DO $rollback$
BEGIN
  LOCK TABLE anime IN ACCESS EXCLUSIVE MODE;
  LOCK TABLE anime_redirects IN ACCESS EXCLUSIVE MODE;
  IF EXISTS (SELECT 1 FROM anime_redirects WHERE retained_announcement_event_id IS NOT NULL) THEN
    RAISE EXCEPTION 'refusing to drop retained season announcement evidence';
  END IF;
END
$rollback$;

DROP TRIGGER suppress_retained_season_announcement ON domain_events;
DROP FUNCTION suppress_retained_season_announcement();
DROP FUNCTION review_catalog_announcement_merge(uuid, uuid, uuid[], text, text, boolean);
ALTER TABLE anime_redirects DROP COLUMN retained_announcement_event_id;
