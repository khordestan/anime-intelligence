ALTER TABLE anime_redirects ADD COLUMN retired_duplicate_relation jsonb
  CHECK (retired_duplicate_relation IS NULL OR (jsonb_typeof(retired_duplicate_relation)='object' AND relation_digest IS NOT NULL));

CREATE OR REPLACE FUNCTION review_catalog_side_story_merge(
  retired uuid, survivor uuid, expected_mappings uuid[], expected_digest text, reference text, apply boolean
) RETURNS TABLE(mapping_ids uuid[], relation_id uuid, relation_digest text)
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog, public, pg_temp
SET lock_timeout = '3s'
AS $review$
DECLARE
  redirect anime_redirects%ROWTYPE;
  edge anime_relations%ROWTYPE;
  equivalent_edge anime_relations%ROWTYPE;
  duplicate_snapshot jsonb;
  digest_inputs jsonb;
  source_display jsonb;
  target_display jsonb;
  proposed_source uuid;
  proposed_target uuid;
  mapping_facts jsonb;
  provider_authority jsonb;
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
    LOCK TABLE anime_relations IN SHARE ROW EXCLUSIVE MODE;
    LOCK TABLE data_sources IN SHARE MODE;
  END IF;

  SELECT r.* INTO redirect FROM anime_redirects r WHERE r.retired_id=retired;
  IF FOUND THEN
    IF redirect.relation_digest IS NULL OR (apply AND redirect.relation_digest<>expected_digest) THEN
      RAISE EXCEPTION 'merge differs from recorded relation review';
    END IF;
    mapping_ids := review_catalog_placeholder_merge(retired,survivor,expected_mappings,reference,apply);
    relation_id := redirect.transferred_relation_id;
    relation_digest := redirect.relation_digest;
    RETURN NEXT;
    RETURN;
  END IF;

  SELECT to_jsonb(a)-ARRAY['id','created_at','updated_at'] INTO source_display FROM anime a WHERE id=retired;
  SELECT to_jsonb(a)-ARRAY['id','created_at','updated_at'] INTO target_display FROM anime a WHERE id=survivor;
  IF source_display IS NULL OR source_display IS DISTINCT FROM target_display THEN
    RAISE EXCEPTION 'side story merge requires matching public title fields';
  END IF;
  PERFORM assert_catalog_merge_dependencies(retired, false, true);

  BEGIN
    SELECT r.* INTO STRICT edge FROM anime_relations r
    WHERE r.source_anime_id=retired OR r.target_anime_id=retired;
  EXCEPTION WHEN no_data_found OR too_many_rows THEN
    RAISE EXCEPTION 'side story merge requires exactly one relation';
  END;
  SELECT jsonb_build_array(s.provider_key,s.policy_url) INTO provider_authority
  FROM data_sources s WHERE s.id=edge.source_id AND s.enabled AND btrim(COALESCE(s.policy_url,''))<>'';
  IF edge.relation_type<>'SIDE_STORY' OR provider_authority IS NULL OR EXISTS (SELECT 1 FROM catalog_continuity_additions c WHERE c.relation_id=edge.id) THEN
    RAISE EXCEPTION 'side story merge requires an approved provider relation';
  END IF;

  proposed_source := CASE WHEN edge.source_anime_id=retired THEN survivor ELSE edge.source_anime_id END;
  proposed_target := CASE WHEN edge.target_anime_id=retired THEN survivor ELSE edge.target_anime_id END;
  IF proposed_source=proposed_target THEN
    RAISE EXCEPTION 'side story relation would conflict after merge';
  END IF;
  SELECT r.* INTO equivalent_edge FROM anime_relations r
  WHERE r.relation_type='SIDE_STORY' AND r.source_anime_id=proposed_source AND r.target_anime_id=proposed_target;
  IF FOUND THEN
    IF to_jsonb(edge)-ARRAY['id','source_anime_id','target_anime_id']
       IS DISTINCT FROM to_jsonb(equivalent_edge)-ARRAY['id','source_anime_id','target_anime_id']
       OR EXISTS (SELECT 1 FROM catalog_continuity_additions c WHERE c.relation_id=equivalent_edge.id)
       OR EXISTS (SELECT 1 FROM pg_constraint WHERE contype='f' AND confrelid='public.anime_relations'::regclass) THEN
      RAISE EXCEPTION 'side story relation would conflict after merge';
    END IF;
    duplicate_snapshot := to_jsonb(edge);
  END IF;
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

  relation_id := COALESCE(equivalent_edge.id,edge.id);
  digest_inputs := jsonb_build_array(retired,survivor,source_display,to_jsonb(edge),provider_authority,mapping_facts);
  IF duplicate_snapshot IS NOT NULL THEN
    digest_inputs := digest_inputs || jsonb_build_array(to_jsonb(equivalent_edge));
  END IF;
  relation_digest := encode(sha256(convert_to(digest_inputs::text,'UTF8')),'hex');
  IF apply THEN
    IF relation_digest<>expected_digest THEN
      RAISE EXCEPTION 'relation changed since review';
    END IF;
    IF duplicate_snapshot IS NULL THEN
      UPDATE anime_relations SET source_anime_id=proposed_source,target_anime_id=proposed_target WHERE id=edge.id;
    ELSE
      DELETE FROM anime_relations WHERE id=edge.id;
    END IF;
    mapping_ids := review_catalog_placeholder_merge(retired,survivor,expected_mappings,reference,true);
    UPDATE anime_redirects SET transferred_relation_id=relation_id,relation_digest=expected_digest,
      retired_duplicate_relation=duplicate_snapshot WHERE retired_id=retired;
  END IF;
  RETURN NEXT;
END
$review$;
