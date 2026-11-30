CREATE FUNCTION assert_catalog_merge_dependencies(retired uuid, transfer_metadata boolean)
RETURNS void LANGUAGE plpgsql
SET search_path = pg_catalog, public, pg_temp
SET row_security = off
AS $dependencies$
DECLARE
  checked_fk record;
  dependency_exists boolean;
BEGIN
  -- Discover new foreign keys so unknown dependencies fail closed.
  FOR checked_fk IN
    SELECT n.nspname AS schema_name,c.relname AS table_name,a.attname AS column_name,
           p.conkey=ARRAY[a.attnum] AND p.confkey=ARRAY[id.attnum] AS single_id
    FROM pg_constraint p
    JOIN pg_class c ON c.oid=p.conrelid
    JOIN pg_namespace n ON n.oid=c.relnamespace
    JOIN pg_attribute a ON a.attrelid=c.oid AND a.attnum=p.conkey[1]
    JOIN pg_attribute id ON id.attrelid=p.confrelid AND id.attname='id'
    WHERE p.contype='f' AND p.confrelid='public.anime'::regclass AND p.conparentid=0
  LOOP
    IF NOT checked_fk.single_id THEN
      RAISE EXCEPTION 'unsupported canonical dependency';
    END IF;
    IF checked_fk.schema_name='public' AND checked_fk.table_name='anime_external_ids'
       AND checked_fk.column_name='anime_id' THEN
      CONTINUE;
    END IF;
    IF transfer_metadata AND checked_fk.schema_name='public'
       AND checked_fk.table_name IN ('catalog_metadata','catalog_base_metadata')
       AND checked_fk.column_name='anime_id' THEN
      CONTINUE;
    END IF;
    EXECUTE format('SELECT EXISTS (SELECT 1 FROM %I.%I WHERE %I=$1)',
      checked_fk.schema_name,checked_fk.table_name,checked_fk.column_name)
    INTO dependency_exists USING retired;
    IF dependency_exists THEN
      RAISE EXCEPTION 'retired title has dependent records';
    END IF;
  END LOOP;

  IF EXISTS (SELECT 1 FROM domain_events WHERE aggregate_type='ANIME' AND aggregate_id=retired)
     OR EXISTS (
       SELECT 1 FROM anime_external_ids i JOIN data_sources s ON s.provider_key=i.provider
       WHERE i.anime_id=retired AND (
         EXISTS (SELECT 1 FROM source_records r WHERE r.source_id=s.id AND r.external_id=i.external_id)
         OR EXISTS (SELECT 1 FROM catalog_fetch_jobs j WHERE j.source_id=s.id AND j.external_id=i.external_id)
         OR EXISTS (
           SELECT 1 FROM catalog_base_metadata b
           CROSS JOIN LATERAL jsonb_array_elements(COALESCE(b.payload->'relations','[]'::jsonb)) AS relation
           WHERE b.source_id=s.id AND relation->>'externalId'=i.external_id
         )
       )
     ) THEN
    RAISE EXCEPTION 'retired title has indirect catalog dependencies';
  END IF;

END
$dependencies$;

REVOKE ALL ON FUNCTION assert_catalog_merge_dependencies(uuid, boolean) FROM PUBLIC;

CREATE OR REPLACE FUNCTION review_catalog_placeholder_merge(
  retired uuid, survivor uuid, expected_mappings uuid[], reference text, apply boolean
) RETURNS uuid[] LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog, public, pg_temp
SET row_security = off
AS $review$
DECLARE
  existing anime_redirects%ROWTYPE;
  mappings uuid[];
  expected uuid[];
BEGIN
  IF NOT has_column_privilege(session_user, 'public.anime_redirects', 'review_reference', 'SELECT') THEN
    RAISE EXCEPTION 'catalog merge reviewer required' USING ERRCODE='42501';
  END IF;
  IF retired IS NULL OR survivor IS NULL OR retired=survivor OR apply IS NULL
     OR expected_mappings IS NULL OR cardinality(expected_mappings)>100
     OR reference IS NULL OR length(btrim(reference)) NOT BETWEEN 1 AND 512 THEN
    RAISE EXCEPTION 'invalid catalog merge review';
  END IF;
  SELECT ARRAY(SELECT id FROM unnest(expected_mappings) AS id ORDER BY id) INTO expected;
  PERFORM pg_advisory_xact_lock(742019684);
  IF apply THEN
    -- Fence new foreign-key references to either title while checking and moving.
    LOCK TABLE anime IN ACCESS EXCLUSIVE MODE;
  END IF;

  SELECT * INTO existing FROM anime_redirects WHERE retired_id=retired;
  IF FOUND THEN
    IF existing.anime_id<>survivor OR existing.review_reference<>btrim(reference)
       OR (apply AND existing.transferred_mapping_ids IS DISTINCT FROM expected) THEN
      RAISE EXCEPTION 'merge differs from recorded review';
    END IF;
    RETURN existing.transferred_mapping_ids;
  END IF;

  IF (SELECT count(*) FROM anime WHERE id IN (retired,survivor))<>2 THEN
    RAISE EXCEPTION 'merge requires two active canonical titles';
  END IF;

  PERFORM assert_catalog_merge_dependencies(retired, false);

  IF EXISTS (SELECT 1 FROM anime_external_ids a JOIN anime_external_ids b USING(provider)
    WHERE a.anime_id=retired AND b.anime_id=survivor) THEN
    RAISE EXCEPTION 'provider identity slots overlap';
  END IF;
  SELECT COALESCE(array_agg(id ORDER BY id),ARRAY[]::uuid[]) INTO mappings
    FROM anime_external_ids WHERE anime_id=retired;
  IF cardinality(mappings)>100 THEN
    RAISE EXCEPTION 'too many provider mappings for placeholder merge';
  END IF;
  IF NOT apply THEN
    RETURN mappings;
  END IF;
  IF mappings IS DISTINCT FROM expected THEN
    RAISE EXCEPTION 'provider mappings changed since review';
  END IF;
  UPDATE anime_external_ids SET anime_id=survivor WHERE anime_id=retired;
  DELETE FROM anime WHERE id=retired;
  INSERT INTO anime_redirects(retired_id,anime_id,transferred_mapping_ids,review_reference)
    VALUES(retired,survivor,mappings,btrim(reference));
  RETURN mappings;
END
$review$;

CREATE OR REPLACE FUNCTION review_catalog_metadata_merge(
  retired uuid, survivor uuid, expected_mappings uuid[], expected_digest text, reference text, apply boolean
) RETURNS TABLE(mapping_ids uuid[], observation_digest text)
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog, public, pg_temp
SET TimeZone = 'UTC'
SET lock_timeout = '3s'
SET app.catalog_metadata_projection = '1'
AS $review$
DECLARE
  redirect anime_redirects%ROWTYPE;
  source_observation catalog_metadata%ROWTYPE;
  source_display jsonb;
  target_display jsonb;
  provider_key text;
  mapping_facts jsonb;
BEGIN
  IF NOT has_column_privilege(session_user, 'public.anime_redirects', 'review_reference', 'SELECT') THEN
    RAISE EXCEPTION 'catalog merge reviewer required' USING ERRCODE='42501';
  END IF;
  IF retired IS NULL OR survivor IS NULL OR retired=survivor OR apply IS NULL
     OR expected_mappings IS NULL OR cardinality(expected_mappings)>100
     OR reference IS NULL OR length(btrim(reference)) NOT BETWEEN 1 AND 512
     OR (apply AND (expected_digest IS NULL OR expected_digest !~ '^[0-9a-f]{64}$')) THEN
    RAISE EXCEPTION 'invalid reviewed metadata merge';
  END IF;

  PERFORM pg_advisory_xact_lock(742019684);
  IF apply THEN
    LOCK TABLE anime IN ACCESS EXCLUSIVE MODE;
    PERFORM 1 FROM catalog_base_metadata WHERE anime_id IN (retired,survivor) FOR UPDATE;
    PERFORM 1 FROM catalog_metadata WHERE anime_id IN (retired,survivor) FOR UPDATE;
  END IF;

  SELECT r.* INTO redirect FROM anime_redirects r WHERE r.retired_id=retired;
  IF FOUND THEN
    IF redirect.metadata_digest IS NULL OR (apply AND redirect.metadata_digest<>expected_digest) THEN
      RAISE EXCEPTION 'merge differs from recorded metadata review';
    END IF;
    mapping_ids := review_catalog_placeholder_merge(retired, survivor, expected_mappings, reference, apply);
    observation_digest := redirect.metadata_digest;
    RETURN NEXT;
    RETURN;
  END IF;

  SELECT to_jsonb(a)-ARRAY['id','created_at','updated_at'] INTO source_display FROM anime a WHERE id=retired;
  SELECT to_jsonb(a)-ARRAY['id','created_at','updated_at'] INTO target_display FROM anime a WHERE id=survivor;
  IF source_display IS NULL OR source_display IS DISTINCT FROM target_display THEN
    RAISE EXCEPTION 'metadata merge requires matching public title fields';
  END IF;
  IF EXISTS (SELECT 1 FROM catalog_metadata WHERE anime_id=survivor)
     OR EXISTS (SELECT 1 FROM catalog_base_metadata WHERE anime_id=survivor)
     OR EXISTS (SELECT 1 FROM catalog_field_choices WHERE anime_id IN (retired,survivor))
     OR EXISTS (SELECT 1 FROM airing_schedule WHERE anime_id IN (retired,survivor)) THEN
    RAISE EXCEPTION 'metadata merge requires an unused target authority and no schedule or field decisions';
  END IF;

  SELECT m.* INTO source_observation FROM catalog_metadata m WHERE m.anime_id=retired;
  IF NOT FOUND OR NOT EXISTS (
    SELECT 1 FROM catalog_base_metadata b
    WHERE b.anime_id=retired AND (b.source_id,b.observed_at,b.payload)=
      (source_observation.source_id,source_observation.observed_at,source_observation.payload)
  ) OR COALESCE(source_observation.payload->'relations','[]'::jsonb)<>'[]'::jsonb
    OR COALESCE(source_observation.payload->'episodes','[]'::jsonb)<>'[]'::jsonb THEN
    RAISE EXCEPTION 'metadata merge requires one unprojected observation without relation or episode claims';
  END IF;
  SELECT s.provider_key INTO provider_key FROM data_sources s
  JOIN anime_external_ids i ON i.provider=s.provider_key AND i.anime_id=retired
  WHERE s.id=source_observation.source_id AND s.enabled AND btrim(COALESCE(s.policy_url,''))<>''
    AND i.external_id=source_observation.payload->>'externalId';
  IF NOT FOUND THEN
    RAISE EXCEPTION 'metadata observation has no approved exact provider mapping';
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
    RAISE EXCEPTION 'too many provider mappings for metadata merge';
  END IF;
  observation_digest := encode(sha256(convert_to(jsonb_build_array(
    retired,survivor,source_display,to_jsonb(source_observation),provider_key,mapping_facts
  )::text,'UTF8')),'hex');
  IF NOT apply THEN
    PERFORM assert_catalog_merge_dependencies(retired, true);
  END IF;
  IF apply THEN
    IF observation_digest<>expected_digest THEN
      RAISE EXCEPTION 'metadata observation changed since review';
    END IF;
    UPDATE catalog_base_metadata SET anime_id=survivor WHERE anime_id=retired;
    UPDATE catalog_metadata SET anime_id=survivor WHERE anime_id=retired;
    -- The original procedure checks all remaining dependencies and records the
    -- redirect. Any conflict rolls back the metadata transfer and the redirect.
    mapping_ids := review_catalog_placeholder_merge(retired, survivor, expected_mappings, reference, true);
    UPDATE anime_redirects SET metadata_digest=observation_digest WHERE retired_id=retired;
  END IF;
  RETURN NEXT;
END
$review$;
