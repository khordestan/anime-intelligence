CREATE FUNCTION review_catalog_side_story_merge_plan(
  retired uuid, survivor uuid, expected_mappings uuid[], expected_digest text, reference text, apply boolean
) RETURNS TABLE(mapping_ids uuid[], relation_id uuid, relation_digest text, archived_relation_id uuid)
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog, public, pg_temp
SET lock_timeout = '3s'
AS $review$
DECLARE
  reviewed_source_id uuid;
BEGIN
  IF NOT has_column_privilege(session_user, 'public.anime_redirects', 'review_reference', 'SELECT') THEN
    RAISE EXCEPTION 'catalog merge reviewer required' USING ERRCODE='42501';
  END IF;

  -- Hold the same advisory lock as apply and catalog imports. During preview,
  -- fence direct relation writes so the extra ID corresponds to the digest.
  PERFORM pg_advisory_xact_lock(742019684);
  IF apply IS FALSE THEN
    LOCK TABLE anime_relations IN SHARE MODE;
  END IF;

  SELECT m.mapping_ids,m.relation_id,m.relation_digest
    INTO STRICT mapping_ids,relation_id,relation_digest
    FROM review_catalog_side_story_merge(retired,survivor,expected_mappings,expected_digest,reference,apply) m;

  SELECT (r.retired_duplicate_relation->>'id')::uuid INTO archived_relation_id
  FROM anime_redirects r WHERE r.retired_id=retired;
  IF NOT FOUND THEN
    SELECT r.id INTO STRICT reviewed_source_id FROM anime_relations r
    WHERE r.source_anime_id=retired OR r.target_anime_id=retired;
    IF reviewed_source_id<>relation_id THEN
      archived_relation_id := reviewed_source_id;
    END IF;
  END IF;
  RETURN NEXT;
END
$review$;

REVOKE ALL ON FUNCTION review_catalog_side_story_merge_plan(uuid, uuid, uuid[], text, text, boolean) FROM PUBLIC;
