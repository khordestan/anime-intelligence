ALTER TABLE anime_redirects ADD COLUMN transferred_side_story_ids uuid[],
  ADD COLUMN side_stories_digest text,
  ADD CHECK ((transferred_side_story_ids IS NULL AND side_stories_digest IS NULL) OR
    (transferred_side_story_ids IS NOT NULL AND cardinality(transferred_side_story_ids) BETWEEN 1 AND 100
      AND side_stories_digest IS NOT NULL AND side_stories_digest ~ '^[0-9a-f]{64}$'));

CREATE FUNCTION review_catalog_side_stories_merge(
  retired uuid, survivor uuid, expected_mappings uuid[], expected_digest text, reference text, apply boolean
) RETURNS TABLE(mapping_ids uuid[], relation_ids uuid[], relation_digest text)
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog, public, pg_temp
SET lock_timeout = '3s'
AS $review$
DECLARE
  redirect anime_redirects%ROWTYPE;
  edge anime_relations%ROWTYPE;
  source_display jsonb;
  target_display jsonb;
  proposed_source uuid;
  proposed_target uuid;
  mapping_facts jsonb;
  provider_authority jsonb;
  relation_facts jsonb := '[]'::jsonb;
BEGIN
  IF NOT has_column_privilege(session_user, 'public.anime_redirects', 'review_reference', 'SELECT') THEN
    RAISE EXCEPTION 'catalog merge reviewer required' USING ERRCODE='42501';
  END IF;
  IF retired IS NULL OR survivor IS NULL OR retired=survivor OR apply IS NULL
     OR expected_mappings IS NULL OR cardinality(expected_mappings)>100
     OR reference IS NULL OR length(btrim(reference)) NOT BETWEEN 1 AND 512
     OR (apply AND (expected_digest IS NULL OR expected_digest !~ '^[0-9a-f]{64}$')) THEN
    RAISE EXCEPTION 'invalid reviewed side story merge';
  END IF;

  PERFORM pg_advisory_xact_lock(742019684);
  IF apply THEN
    LOCK TABLE anime IN ACCESS EXCLUSIVE MODE;
  ELSE
    LOCK TABLE anime IN SHARE MODE;
  END IF;
  LOCK TABLE anime_relations, catalog_continuity_additions IN SHARE ROW EXCLUSIVE MODE;
  LOCK TABLE data_sources, anime_external_ids IN SHARE MODE;

  SELECT r.* INTO redirect FROM anime_redirects r WHERE r.retired_id=retired;
  IF FOUND THEN
    IF redirect.transferred_side_story_ids IS NULL OR (apply AND redirect.side_stories_digest<>expected_digest) THEN
      RAISE EXCEPTION 'merge differs from recorded relation review';
    END IF;
    mapping_ids := review_catalog_placeholder_merge(retired,survivor,expected_mappings,reference,apply);
    relation_ids := redirect.transferred_side_story_ids;
    relation_digest := redirect.side_stories_digest;
    RETURN NEXT;
    RETURN;
  END IF;

  SELECT to_jsonb(a)-ARRAY['id','created_at','updated_at'] INTO source_display FROM anime a WHERE id=retired;
  SELECT to_jsonb(a)-ARRAY['id','created_at','updated_at'] INTO target_display FROM anime a WHERE id=survivor;
  IF source_display IS NULL OR source_display IS DISTINCT FROM target_display THEN
    RAISE EXCEPTION 'side story merge requires matching public title fields';
  END IF;
  PERFORM assert_catalog_merge_dependencies(retired, false, true);

  SELECT array_agg(r.id ORDER BY r.id) INTO relation_ids
  FROM anime_relations r WHERE r.source_anime_id=retired OR r.target_anime_id=retired;
  IF relation_ids IS NULL OR cardinality(relation_ids)>100 THEN
    RAISE EXCEPTION 'side story merge requires between 1 and 100 relations';
  END IF;

  FOR edge IN SELECT r.* FROM anime_relations r WHERE r.id=ANY(relation_ids) ORDER BY r.id
  LOOP
    SELECT jsonb_build_array(s.provider_key,s.policy_url) INTO provider_authority
    FROM data_sources s WHERE s.id=edge.source_id AND s.enabled AND btrim(COALESCE(s.policy_url,''))<>'';
    IF edge.relation_type<>'SIDE_STORY' OR provider_authority IS NULL
       OR EXISTS (SELECT 1 FROM catalog_continuity_additions c WHERE c.relation_id=edge.id) THEN
      RAISE EXCEPTION 'side story merge requires approved provider relations';
    END IF;
    proposed_source := CASE WHEN edge.source_anime_id=retired THEN survivor ELSE edge.source_anime_id END;
    proposed_target := CASE WHEN edge.target_anime_id=retired THEN survivor ELSE edge.target_anime_id END;
    IF proposed_source=proposed_target OR EXISTS (
      SELECT 1 FROM anime_relations r
      WHERE r.relation_type=edge.relation_type AND r.source_anime_id=proposed_source AND r.target_anime_id=proposed_target
    ) THEN
      RAISE EXCEPTION 'side story relation would conflict after merge';
    END IF;
    relation_facts := relation_facts || jsonb_build_array(jsonb_build_array(to_jsonb(edge),provider_authority));
  END LOOP;
  IF EXISTS (SELECT 1 FROM anime_external_ids a JOIN anime_external_ids b USING(provider)
    WHERE a.anime_id=retired AND b.anime_id=survivor) THEN
    RAISE EXCEPTION 'provider identity slots overlap';
  END IF;
  SELECT COALESCE(array_agg(i.id ORDER BY i.id),ARRAY[]::uuid[]),
         jsonb_agg(jsonb_build_array(i.id,i.provider,i.external_id) ORDER BY i.id)
    INTO mapping_ids,mapping_facts
    FROM anime_external_ids i WHERE i.anime_id=retired;
  IF cardinality(mapping_ids)>100 THEN
    RAISE EXCEPTION 'too many provider mappings for side story merge';
  END IF;

  relation_digest := encode(sha256(convert_to(jsonb_build_array(
    retired,survivor,source_display,relation_facts,mapping_facts
  )::text,'UTF8')),'hex');
  IF apply THEN
    IF relation_digest<>expected_digest THEN
      RAISE EXCEPTION 'relation changed since review';
    END IF;
    UPDATE anime_relations r
    SET source_anime_id=CASE WHEN r.source_anime_id=retired THEN survivor ELSE r.source_anime_id END,
        target_anime_id=CASE WHEN r.target_anime_id=retired THEN survivor ELSE r.target_anime_id END
    WHERE r.id=ANY(relation_ids);
    mapping_ids := review_catalog_placeholder_merge(retired,survivor,expected_mappings,reference,true);
    UPDATE anime_redirects SET side_stories_digest=expected_digest, transferred_side_story_ids=relation_ids WHERE retired_id=retired;
  END IF;
  RETURN NEXT;
END
$review$;

REVOKE ALL ON FUNCTION review_catalog_side_stories_merge(uuid, uuid, uuid[], text, text, boolean) FROM PUBLIC;
