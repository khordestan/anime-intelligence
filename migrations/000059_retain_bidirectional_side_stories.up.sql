ALTER TABLE anime_redirects ADD COLUMN includes_bidirectional_side_story_claims boolean NOT NULL DEFAULT false
  CHECK (NOT includes_bidirectional_side_story_claims OR side_stories_digest IS NOT NULL);

CREATE FUNCTION review_catalog_bidirectional_side_stories_merge(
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
  observation_policy text;
  outgoing_claims jsonb;
  outgoing_facts jsonb;
  incoming_count bigint;
  outgoing_count bigint;
  source_display jsonb;
  target_display jsonb;
  mapping_facts jsonb;
  claim_facts jsonb;
  claim_count bigint;
  covered_count bigint;
  matched_edge_count bigint;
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

  LOCK TABLE catalog_metadata, catalog_base_metadata, source_records, catalog_fetch_jobs IN SHARE MODE;

  SELECT r.* INTO redirect FROM anime_redirects r WHERE r.retired_id=retired;
  IF FOUND THEN
    IF NOT redirect.includes_bidirectional_side_story_claims OR (apply AND redirect.side_stories_digest<>expected_digest) THEN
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
  IF EXISTS (
    SELECT 1 FROM anime_external_ids i JOIN data_sources d ON d.provider_key=i.provider
    WHERE i.anime_id=retired AND (
      EXISTS (SELECT 1 FROM source_records r WHERE r.source_id=d.id AND r.external_id=i.external_id)
      OR EXISTS (SELECT 1 FROM catalog_fetch_jobs j WHERE j.source_id=d.id AND j.external_id=i.external_id)
    )
  ) THEN
    RAISE EXCEPTION 'retired title has indirect catalog dependencies';
  END IF;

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
    RAISE EXCEPTION 'metadata merge requires one matching observation without episode claims';
  END IF;
  SELECT d.provider_key,d.policy_url INTO observation_provider,observation_policy
  FROM data_sources d JOIN anime_external_ids i ON i.provider=d.provider_key
  WHERE d.id=observation.source_id AND i.anime_id=retired AND d.enabled
    AND btrim(COALESCE(d.policy_url,''))<>'' AND i.external_id=observation.payload->>'externalId';
  IF NOT FOUND THEN
    RAISE EXCEPTION 'metadata observation has no approved exact provider mapping';
  END IF;

  SELECT array_agg(r.id ORDER BY r.id),jsonb_agg(to_jsonb(r) ORDER BY r.id),
         count(*) FILTER (WHERE r.target_anime_id=retired),
         count(*) FILTER (WHERE r.source_anime_id=retired)
  INTO relation_ids,relation_facts,incoming_count,outgoing_count
  FROM anime_relations r WHERE r.source_anime_id=retired OR r.target_anime_id=retired;
  IF incoming_count=0 OR outgoing_count=0 OR cardinality(relation_ids)>100 THEN
    RAISE EXCEPTION 'bidirectional side story merge requires links in both directions and at most 100 relations';
  END IF;
  IF EXISTS (
    SELECT 1 FROM anime_relations r WHERE r.id=ANY(relation_ids) AND (
      r.relation_type<>'SIDE_STORY'
      OR (r.source_anime_id=retired AND r.source_id IS DISTINCT FROM observation.source_id)
      OR EXISTS (SELECT 1 FROM catalog_continuity_additions c WHERE c.relation_id=r.id)
      OR (r.source_anime_id IN (retired,survivor) AND r.target_anime_id IN (retired,survivor))
      OR EXISTS (
        SELECT 1 FROM anime_relations d WHERE d.relation_type=r.relation_type
          AND d.source_anime_id=CASE WHEN r.source_anime_id=retired THEN survivor ELSE r.source_anime_id END
          AND d.target_anime_id=CASE WHEN r.target_anime_id=retired THEN survivor ELSE r.target_anime_id END
      )
    )
  ) THEN
    RAISE EXCEPTION 'side story relation would conflict after merge or lacks approved provenance';
  END IF;

  outgoing_claims := observation.payload->'relations';
  IF jsonb_typeof(outgoing_claims) IS DISTINCT FROM 'array' THEN
    RAISE EXCEPTION 'metadata merge requires outgoing side story claims';
  END IF;
  SELECT jsonb_agg(jsonb_build_array(c.claim,i.id,i.anime_id,r.id) ORDER BY c.ord)
    INTO outgoing_facts
    FROM jsonb_array_elements(outgoing_claims) WITH ORDINALITY AS c(claim,ord)
    JOIN anime_external_ids i ON i.provider=observation_provider AND i.external_id=c.claim->>'externalId'
    JOIN anime_relations r ON r.source_anime_id=retired AND r.target_anime_id=i.anime_id AND r.id=ANY(relation_ids)
    WHERE c.claim->>'type'='SIDE_STORY'
    HAVING count(*)=outgoing_count AND count(DISTINCT r.id)=outgoing_count;
  IF outgoing_facts IS NULL OR jsonb_array_length(outgoing_claims)<>outgoing_count THEN
    RAISE EXCEPTION 'outgoing claims do not match the reviewed side story links';
  END IF;

  -- Resolve every matching retained claim in both copies of the provider metadata.
  WITH observations AS (
    SELECT 'base' AS copy, anime_id, source_id, observed_at, payload FROM catalog_base_metadata
    UNION ALL
    SELECT 'projection', anime_id, source_id, observed_at, payload FROM catalog_metadata
  ), claims AS (
    SELECT o.copy,o.anime_id,o.source_id,o.observed_at,relation.claim,i.id AS mapping_id,
      d.enabled,d.policy_url
    FROM anime_external_ids i
    JOIN data_sources d ON d.provider_key=i.provider
    JOIN observations o ON o.source_id=d.id
    CROSS JOIN LATERAL jsonb_array_elements(COALESCE(o.payload->'relations','[]'::jsonb)) AS relation(claim)
    WHERE i.anime_id=retired AND relation.claim->>'externalId'=i.external_id
  ), reviewed AS (
    SELECT c.anime_id,c.source_id,c.observed_at,c.claim,c.mapping_id,c.policy_url,
      (count(*)=2 AND count(DISTINCT c.copy)=2 AND bool_and(c.enabled AND btrim(COALESCE(c.policy_url,''))<>'')) AS covered,
      r.id AS edge_id
    FROM claims c
    LEFT JOIN anime_relations r ON r.id=ANY(relation_ids) AND r.target_anime_id=retired AND r.source_anime_id=c.anime_id
      AND r.source_id=c.source_id AND r.relation_type=c.claim->>'type'
    GROUP BY c.anime_id,c.source_id,c.observed_at,c.claim,c.mapping_id,c.policy_url,r.id
  )
  SELECT count(*),count(*) FILTER (WHERE covered AND edge_id IS NOT NULL),count(DISTINCT edge_id),
      jsonb_agg(to_jsonb(reviewed) ORDER BY edge_id)
    INTO claim_count,covered_count,matched_edge_count,claim_facts FROM reviewed;
  IF claim_count<>incoming_count OR covered_count<>claim_count OR matched_edge_count<>claim_count THEN
    RAISE EXCEPTION 'incoming claims do not match the reviewed side story links';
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
    retired,survivor,source_display,relation_facts,mapping_facts,claim_facts,
    to_jsonb(observation),observation_provider,observation_policy,outgoing_facts
  )::text,'UTF8')),'hex');
  IF apply THEN
    IF relation_digest<>expected_digest THEN
      RAISE EXCEPTION 'relation changed since review';
    END IF;
    IF mapping_ids IS DISTINCT FROM ARRAY(SELECT id FROM unnest(expected_mappings) AS id ORDER BY id) THEN
      RAISE EXCEPTION 'provider mappings changed since review';
    END IF;
    UPDATE anime_relations SET target_anime_id=survivor WHERE id=ANY(relation_ids) AND target_anime_id=retired;
    UPDATE anime_relations SET source_anime_id=survivor WHERE id=ANY(relation_ids) AND source_anime_id=retired;
    UPDATE catalog_base_metadata SET anime_id=survivor WHERE anime_id=retired;
    UPDATE catalog_metadata SET anime_id=survivor WHERE anime_id=retired;
    -- Moving the exact mappings keeps the incoming claims valid. The placeholder
    -- reviewer still checks every remaining foreign key and retired title event.
    UPDATE anime_external_ids SET anime_id=survivor WHERE anime_id=retired;
    PERFORM review_catalog_placeholder_merge(retired,survivor,ARRAY[]::uuid[],reference,true);
    UPDATE anime_redirects SET side_stories_digest=expected_digest, transferred_side_story_ids=relation_ids,
      transferred_mapping_ids=mapping_ids, includes_bidirectional_side_story_claims=true WHERE retired_id=retired;
  END IF;
  RETURN NEXT;
END
$review$;

REVOKE ALL ON FUNCTION review_catalog_bidirectional_side_stories_merge(uuid, uuid, uuid[], text, text, boolean) FROM PUBLIC;
