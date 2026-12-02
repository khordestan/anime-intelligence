DO $rollback$
BEGIN
  LOCK TABLE anime IN ACCESS EXCLUSIVE MODE;
  LOCK TABLE anime_redirects IN ACCESS EXCLUSIVE MODE;
  IF EXISTS (SELECT 1 FROM anime_redirects WHERE transferred_reviewed_field IS NOT NULL) THEN
    RAISE EXCEPTION 'refusing to drop retained field review evidence';
  END IF;
END
$rollback$;

DROP FUNCTION review_catalog_field_choice_merge(uuid, uuid, uuid[], text, text, boolean);
DROP FUNCTION assert_catalog_merge_dependencies_retaining_choice(uuid);
ALTER TABLE anime_redirects DROP COLUMN transferred_reviewed_field;
