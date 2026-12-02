DO $rollback$
BEGIN
  LOCK TABLE anime IN ACCESS EXCLUSIVE MODE;
  LOCK TABLE anime_redirects IN ACCESS EXCLUSIVE MODE;
  IF EXISTS (SELECT 1 FROM anime_redirects WHERE transferred_side_story_ids IS NOT NULL) THEN
    RAISE EXCEPTION 'refusing to drop retained side story reviews';
  END IF;
END
$rollback$;

DROP FUNCTION review_catalog_side_stories_merge(uuid, uuid, uuid[], text, text, boolean);
ALTER TABLE anime_redirects DROP COLUMN transferred_side_story_ids, DROP COLUMN side_stories_digest;
