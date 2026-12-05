DO $rollback$
BEGIN
  LOCK TABLE anime IN ACCESS EXCLUSIVE MODE;
  LOCK TABLE anime_redirects IN ACCESS EXCLUSIVE MODE;
  IF EXISTS (SELECT 1 FROM anime_redirects WHERE redirect_digest IS NOT NULL OR first_survivor_id IS NOT NULL) THEN
    RAISE EXCEPTION 'refusing to drop recorded redirect retargeting reviews';
  END IF;
END
$rollback$;

DROP FUNCTION review_catalog_redirected_placeholder_merge(uuid, uuid, uuid[], text, text, boolean);
DROP FUNCTION assert_redirected_placeholder_dependencies(uuid);
ALTER TABLE anime_redirects DROP COLUMN first_survivor_id,
  DROP COLUMN retargeted_redirect_ids, DROP COLUMN redirect_digest;
