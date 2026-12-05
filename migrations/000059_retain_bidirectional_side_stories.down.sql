DO $rollback$
BEGIN
  LOCK TABLE anime IN ACCESS EXCLUSIVE MODE;
  LOCK TABLE anime_redirects IN ACCESS EXCLUSIVE MODE;
  IF EXISTS (SELECT 1 FROM anime_redirects WHERE includes_bidirectional_side_story_claims) THEN
    RAISE EXCEPTION 'refusing to drop retained bidirectional side story reviews';
  END IF;
END
$rollback$;

DROP FUNCTION review_catalog_bidirectional_side_stories_merge(uuid, uuid, uuid[], text, text, boolean);
ALTER TABLE anime_redirects DROP COLUMN includes_bidirectional_side_story_claims;
