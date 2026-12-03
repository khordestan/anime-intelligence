DO $rollback$
BEGIN
  LOCK TABLE anime IN ACCESS EXCLUSIVE MODE;
  LOCK TABLE anime_redirects IN ACCESS EXCLUSIVE MODE;
  IF EXISTS (SELECT 1 FROM anime_redirects WHERE includes_incoming_side_story_metadata) THEN
    RAISE EXCEPTION 'refusing to drop retained metadata and incoming side story reviews';
  END IF;
END
$rollback$;

DROP FUNCTION review_catalog_metadata_incoming_side_stories_merge(uuid, uuid, uuid[], text, text, boolean);
ALTER TABLE anime_redirects DROP COLUMN includes_incoming_side_story_metadata;
