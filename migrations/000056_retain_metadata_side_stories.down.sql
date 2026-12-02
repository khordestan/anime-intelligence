DO $rollback$
BEGIN
  LOCK TABLE anime IN ACCESS EXCLUSIVE MODE;
  LOCK TABLE anime_redirects IN ACCESS EXCLUSIVE MODE;
  IF EXISTS (SELECT 1 FROM anime_redirects WHERE includes_side_story_metadata) THEN
    RAISE EXCEPTION 'refusing to drop retained metadata and side story reviews';
  END IF;
END
$rollback$;

DROP FUNCTION review_catalog_metadata_side_stories_merge(uuid, uuid, uuid[], text, text, boolean);
ALTER TABLE anime_redirects DROP COLUMN includes_side_story_metadata;
