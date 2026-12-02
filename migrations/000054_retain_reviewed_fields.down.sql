DO $rollback$
BEGIN
  LOCK TABLE anime IN ACCESS EXCLUSIVE MODE;
  LOCK TABLE anime_redirects IN ACCESS EXCLUSIVE MODE;
  IF EXISTS (SELECT 1 FROM anime_redirects WHERE transferred_reviewed_fields IS NOT NULL) THEN
    RAISE EXCEPTION 'refusing to drop retained field reviews evidence';
  END IF;
END
$rollback$;

DROP FUNCTION review_catalog_field_choices_merge(uuid, uuid, uuid[], text, text, boolean);
ALTER TABLE anime_redirects DROP COLUMN transferred_reviewed_fields;
