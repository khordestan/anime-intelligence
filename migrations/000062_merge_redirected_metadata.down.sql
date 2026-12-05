DO $rollback$
BEGIN
  LOCK TABLE anime IN ACCESS EXCLUSIVE MODE;
  LOCK TABLE anime_redirects IN ACCESS EXCLUSIVE MODE;
  IF EXISTS (SELECT 1 FROM anime_redirects WHERE redirect_metadata_included) THEN
    RAISE EXCEPTION 'refusing to drop recorded redirect and metadata reviews';
  END IF;
END
$rollback$;

DROP FUNCTION review_catalog_redirected_metadata_merge(uuid, uuid, uuid[], text, text, boolean);
DROP FUNCTION assert_redirected_metadata_dependencies(uuid);
ALTER TABLE anime_redirects DROP COLUMN redirect_metadata_included;
