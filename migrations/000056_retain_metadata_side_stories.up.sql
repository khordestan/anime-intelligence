ALTER TABLE anime_redirects ADD COLUMN includes_side_story_metadata boolean NOT NULL DEFAULT false
  CHECK (NOT includes_side_story_metadata OR side_stories_digest IS NOT NULL);

CREATE FUNCTION review_catalog_metadata_side_stories_merge(
  retired uuid, survivor uuid, expected_mappings uuid[], expected_digest text, reference text, apply boolean
) RETURNS TABLE(mapping_ids uuid[], relation_ids uuid[], relation_digest text)
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog, public, pg_temp
SET TimeZone = 'UTC'
SET lock_timeout = '3s'
AS $review$
DECLARE
  redirect anime_redirects%ROWTYPE;
  observation catalog_metadata%ROWTYPE;
  observation_provider text;
  provider_policy text;
  claims jsonb;
  claim_facts jsonb;
  edge anime_relations%ROWTYPE;
  source_display jsonb;
  target_display jsonb;
  mapping_facts jsonb;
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

  LOCK TABLE catalog_metadata, catalog_base_metadata IN SHARE ROW EXCLUSIVE MODE;

  SELECT r.* INTO redirect FROM anime_redirects r WHERE r.retired_id=retired;
  IF FOUND THEN
    IF NOT redirect.includes_side_story_metadata OR (apply AND redirect.side_stories_digest<>expected_digest) THEN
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
  PERFORM assert_catalog_merge_dependencies(retired, true, true);
  IF EXISTS (SELECT 1 FROM catalog_metadata WHERE anime_id=survivor)
     OR EXISTS (SELECT 1 FROM catalog_base_metadata WHERE anime_id=survivor)
     OR EXISTS (SELECT 1 FROM catalog_field_choices WHERE anime_id IN (retired,survivor))
     OR EXISTS (SELECT 1 FROM airing_schedule WHERE anime_id IN (retired,survivor)) THEN
    RAISE EXCEPTION 'metadata merge requires an unused target authority and no schedule or field decisions';
  END IF;

  SELECT m.* INTO observation FROM catalog_metadata m WHERE m.anime_id=retired;
  IF NOT FOUND OR NOT EXISTS (
    SELECT 1 FROM catalog_base_metadata b
    WHERE b.anime_id=retired AND (b.source_id,b.observed_at,b.payload)=
      (observation.source_id,observation.observed_at,observation.payload)
  ) OR COALESCE(observation.payload->'episodes','[]'::jsonb)<>'[]'::jsonb THEN
    RAISE EXCEPTION 'metadata merge requires one unprojected observation without episode claims';
  END IF;

  SELECT s.provider_key,s.policy_url INTO observation_provider,provider_policy FROM data_sources s
  JOIN anime_external_ids i ON i.provider=s.provider_key AND i.anime_id=retired
  WHERE s.id=observation.source_id AND s.enabled AND btrim(COALESCE(s.policy_url,''))<>''
    AND i.external_id=observation.payload->>'externalId';
  IF NOT FOUND THEN
    RAISE EXCEPTION 'metadata observation has no approved exact provider mapping';
  END IF;
  claims := observation.payload->'relations';
  IF claims IS NULL OR jsonb_typeof(claims)<>'array' THEN
    RAISE EXCEPTION 'metadata merge requires outgoing side story claims';
  END IF;

  SELECT array_agg(r.id ORDER BY r.id) INTO relation_ids
  FROM anime_relations r WHERE r.source_anime_id=retired OR r.target_anime_id=retired;
  IF relation_ids IS NULL OR cardinality(relation_ids)>100 THEN
    RAISE EXCEPTION 'side story merge requires between 1 and 100 relations';
  END IF;

  IF cardinality(relation_ids)<>jsonb_array_length(claims) THEN
    RAISE EXCEPTION 'metadata claims do not match the reviewed side story links';
  END IF;

  FOR edge IN SELECT r.* FROM anime_relations r WHERE r.id=ANY(relation_ids) ORDER BY r.id
  LOOP
    IF edge.relation_type<>'SIDE_STORY' OR edge.source_anime_id<>retired
       OR edge.source_id IS DISTINCT FROM observation.source_id
       OR EXISTS (SELECT 1 FROM catalog_continuity_additions c WHERE c.relation_id=edge.id) THEN
      RAISE EXCEPTION 'metadata merge requires outgoing side story links from its approved provider';
    END IF;
    IF survivor=edge.target_anime_id OR EXISTS (
      SELECT 1 FROM anime_relations r
      WHERE r.relation_type=edge.relation_type AND r.source_anime_id=survivor AND r.target_anime_id=edge.target_anime_id
    ) THEN
      RAISE EXCEPTION 'side story relation would conflict after merge';
    END IF;
    relation_facts := relation_facts || jsonb_build_array(to_jsonb(edge));
  END LOOP;
  -- Every claim must resolve to one of the preserved edges through the original provider.
  SELECT jsonb_agg(jsonb_build_array(c.claim,i.id,i.anime_id,r.id) ORDER BY c.ord)
    INTO claim_facts
    FROM jsonb_array_elements(claims) WITH ORDINALITY AS c(claim,ord)
    JOIN anime_external_ids i ON i.provider=observation_provider AND i.external_id=c.claim->>'externalId'
    JOIN anime_relations r ON r.target_anime_id=i.anime_id AND r.id=ANY(relation_ids)
    WHERE c.claim->>'type'='SIDE_STORY'
    HAVING count(*)=cardinality(relation_ids) AND count(DISTINCT r.id)=cardinality(relation_ids);
  IF claim_facts IS NULL THEN
    RAISE EXCEPTION 'metadata claims do not match the reviewed side story links';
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

  relation_digest := encode(sha256(convert_to(jsonb_build_array(
    retired,survivor,source_display,relation_facts,mapping_facts,to_jsonb(observation),observation_provider,provider_policy,claim_facts
  )::text,'UTF8')),'hex');
  IF apply THEN
    IF relation_digest<>expected_digest THEN
      RAISE EXCEPTION 'relation changed since review';
    END IF;
    UPDATE anime_relations r
    SET source_anime_id=survivor
    WHERE r.id=ANY(relation_ids);
    UPDATE catalog_base_metadata SET anime_id=survivor WHERE anime_id=retired;
    UPDATE catalog_metadata SET anime_id=survivor WHERE anime_id=retired;
    mapping_ids := review_catalog_placeholder_merge(retired,survivor,expected_mappings,reference,true);
    UPDATE anime_redirects SET side_stories_digest=expected_digest, includes_side_story_metadata=true, transferred_side_story_ids=relation_ids WHERE retired_id=retired;
  END IF;
  RETURN NEXT;
END
$review$;

REVOKE ALL ON FUNCTION review_catalog_metadata_side_stories_merge(uuid, uuid, uuid[], text, text, boolean) FROM PUBLIC;
