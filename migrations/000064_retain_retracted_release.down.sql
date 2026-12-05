DO $rollback$
BEGIN
  LOCK TABLE anime IN ACCESS EXCLUSIVE MODE;
  LOCK TABLE anime_redirects IN ACCESS EXCLUSIVE MODE;
  IF EXISTS (SELECT 1 FROM anime_redirects WHERE includes_release_retraction) THEN
    RAISE EXCEPTION 'refusing to drop retained release retraction reviews';
  END IF;
END
$rollback$;

DROP FUNCTION review_catalog_retracted_release_merge(uuid, uuid, uuid[], text, text, boolean);
ALTER TABLE anime_redirects DROP COLUMN includes_release_retraction;
