ALTER TABLE anime_redirects ADD COLUMN includes_incoming_side_story_metadata boolean NOT NULL DEFAULT false
  CHECK (NOT includes_incoming_side_story_metadata OR includes_incoming_side_story_claims);

CREATE FUNCTION review_catalog_metadata_incoming_side_stories_merge(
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
  inner_digest text;
  combined_digest text;
  expected uuid[];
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
  SELECT ARRAY(SELECT id FROM unnest(expected_mappings) AS id ORDER BY id) INTO expected;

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
    IF NOT redirect.includes_incoming_side_story_metadata
       OR (apply AND redirect.side_stories_digest<>expected_digest) THEN
      RAISE EXCEPTION 'merge differs from recorded relation review';
    END IF;
    mapping_ids := review_catalog_placeholder_merge(retired,survivor,expected_mappings,reference,apply);
    relation_ids := redirect.transferred_side_story_ids;
    relation_digest := redirect.side_stories_digest;
    RETURN NEXT;
    RETURN;
  END IF;

  IF NOT EXISTS (
    SELECT 1 FROM anime a JOIN anime b ON b.id=survivor
    WHERE a.id=retired
      AND (to_jsonb(a)-ARRAY['id','created_at','updated_at'])
          IS NOT DISTINCT FROM (to_jsonb(b)-ARRAY['id','created_at','updated_at'])
  ) THEN
    RAISE EXCEPTION 'side story merge requires matching public title fields';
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
  ) OR COALESCE(observation.payload->'episodes','[]'::jsonb)<>'[]'::jsonb
    OR COALESCE(observation.payload->'relations','[]'::jsonb)<>'[]'::jsonb THEN
    RAISE EXCEPTION 'metadata merge requires one matching observation without episode or relation claims';
  END IF;

  SELECT s.provider_key,s.policy_url INTO observation_provider,provider_policy
  FROM data_sources s JOIN anime_external_ids i ON i.provider=s.provider_key
  WHERE s.id=observation.source_id AND i.anime_id=retired
    AND s.enabled AND btrim(COALESCE(s.policy_url,''))<>''
    AND i.external_id=observation.payload->>'externalId';
  IF NOT FOUND THEN
    RAISE EXCEPTION 'metadata observation has no approved exact provider mapping';
  END IF;

  SELECT reviewed.mapping_ids,reviewed.relation_ids,reviewed.relation_digest
    INTO mapping_ids,relation_ids,inner_digest
  FROM review_catalog_incoming_side_stories_merge(
    retired,survivor,expected_mappings,NULL,reference,false
  ) AS reviewed;
  combined_digest := encode(sha256(convert_to(jsonb_build_array(
    inner_digest,to_jsonb(observation),observation_provider,provider_policy
  )::text,'UTF8')),'hex');
  relation_digest := combined_digest;

  IF apply THEN
    IF combined_digest<>expected_digest THEN
      RAISE EXCEPTION 'metadata or relation changed since review';
    END IF;
    IF mapping_ids IS DISTINCT FROM expected THEN
      RAISE EXCEPTION 'provider mappings changed since review';
    END IF;
    UPDATE catalog_base_metadata SET anime_id=survivor WHERE anime_id=retired;
    UPDATE catalog_metadata SET anime_id=survivor WHERE anime_id=retired;
    SELECT reviewed.mapping_ids,reviewed.relation_ids
      INTO mapping_ids,relation_ids
    FROM review_catalog_incoming_side_stories_merge(
      retired,survivor,expected_mappings,inner_digest,reference,true
    ) AS reviewed;
    UPDATE anime_redirects
      SET side_stories_digest=combined_digest, includes_incoming_side_story_metadata=true
      WHERE retired_id=retired;
  END IF;
  RETURN NEXT;
END
$review$;

REVOKE ALL ON FUNCTION review_catalog_metadata_incoming_side_stories_merge(uuid, uuid, uuid[], text, text, boolean) FROM PUBLIC;
