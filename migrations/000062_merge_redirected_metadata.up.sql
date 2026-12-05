ALTER TABLE anime_redirects ADD COLUMN redirect_metadata_included boolean NOT NULL DEFAULT false
  CHECK (NOT redirect_metadata_included OR redirect_digest IS NOT NULL);

CREATE FUNCTION assert_redirected_metadata_dependencies(retired uuid)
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
    IF checked_fk.schema_name='public' AND checked_fk.table_name='anime_redirects'
       AND checked_fk.column_name='anime_id' THEN
      CONTINUE;
    END IF;
    IF checked_fk.schema_name='public' AND checked_fk.table_name IN ('catalog_metadata','catalog_base_metadata')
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

REVOKE ALL ON FUNCTION assert_redirected_metadata_dependencies(uuid) FROM PUBLIC;
CREATE FUNCTION review_catalog_redirected_metadata_merge(
  retired uuid, survivor uuid, expected_mappings uuid[], expected_digest text, reference text, apply boolean
) RETURNS TABLE(mapping_ids uuid[], redirect_ids uuid[], redirect_digest text)
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog, public, pg_temp
SET row_security = off
SET lock_timeout = '3s'
SET TimeZone = 'UTC'
SET app.catalog_metadata_projection = '1'
AS $review$
DECLARE
  prior anime_redirects%ROWTYPE;
  mapping_facts jsonb;
  redirect_facts jsonb;
  expected uuid[];
  observation catalog_metadata%ROWTYPE;
  provider_key text;
  provider_policy text;
BEGIN
  IF NOT has_column_privilege(session_user, 'public.anime_redirects', 'review_reference', 'SELECT') THEN
    RAISE EXCEPTION 'catalog merge reviewer required' USING ERRCODE='42501';
  END IF;
  IF retired IS NULL OR survivor IS NULL OR retired=survivor OR apply IS NULL
     OR expected_mappings IS NULL OR cardinality(expected_mappings)>100
     OR reference IS NULL OR length(btrim(reference)) NOT BETWEEN 1 AND 512
     OR (apply AND (expected_digest IS NULL OR expected_digest !~ '^[0-9a-f]{64}$')) THEN
    RAISE EXCEPTION 'invalid catalog merge review';
  END IF;
  SELECT ARRAY(SELECT id FROM unnest(expected_mappings) AS id ORDER BY id) INTO expected;
  PERFORM pg_advisory_xact_lock(742019684);
  IF apply THEN
    LOCK TABLE anime IN ACCESS EXCLUSIVE MODE;
  ELSE
    LOCK TABLE anime IN SHARE MODE;
  END IF;
  LOCK TABLE anime_redirects IN SHARE ROW EXCLUSIVE MODE;
  LOCK TABLE anime_external_ids IN SHARE ROW EXCLUSIVE MODE;
  LOCK TABLE data_sources, catalog_metadata, catalog_base_metadata IN SHARE MODE;

  SELECT r.* INTO prior FROM anime_redirects r WHERE r.retired_id=retired;
  IF FOUND THEN
    IF NOT prior.redirect_metadata_included OR COALESCE(prior.first_survivor_id,prior.anime_id)<>survivor
       OR prior.review_reference<>btrim(reference)
       OR (apply AND (prior.redirect_digest<>expected_digest OR prior.transferred_mapping_ids IS DISTINCT FROM expected)) THEN
      RAISE EXCEPTION 'merge differs from recorded review';
    END IF;
    mapping_ids := prior.transferred_mapping_ids;
    redirect_ids := prior.retargeted_redirect_ids;
    redirect_digest := prior.redirect_digest;
    RETURN NEXT;
    RETURN;
  END IF;

  IF NOT EXISTS (
    SELECT 1 FROM anime a JOIN anime b ON b.id=survivor
    WHERE a.id=retired AND (to_jsonb(a)-ARRAY['id','created_at','updated_at'])
      IS NOT DISTINCT FROM (to_jsonb(b)-ARRAY['id','created_at','updated_at'])
  ) THEN
    RAISE EXCEPTION 'redirected placeholder merge requires matching public title fields';
  END IF;
  PERFORM assert_redirected_metadata_dependencies(retired);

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
  ) OR COALESCE(observation.payload->'relations','[]'::jsonb)<>'[]'::jsonb
    OR COALESCE(observation.payload->'episodes','[]'::jsonb)<>'[]'::jsonb THEN
    RAISE EXCEPTION 'metadata merge requires one unprojected observation without relation or episode claims';
  END IF;
  SELECT s.provider_key,s.policy_url INTO provider_key,provider_policy FROM data_sources s
  JOIN anime_external_ids i ON i.provider=s.provider_key AND i.anime_id=retired
  WHERE s.id=observation.source_id AND s.enabled AND btrim(COALESCE(s.policy_url,''))<>''
    AND i.external_id=observation.payload->>'externalId';
  IF NOT FOUND THEN
    RAISE EXCEPTION 'metadata observation has no approved exact provider mapping';
  END IF;

  IF EXISTS (
    SELECT 1 FROM anime_redirects r
    WHERE r.anime_id=retired AND (
      r.schedule_digest IS NOT NULL OR r.relation_digest IS NOT NULL
      OR r.transferred_reviewed_field IS NOT NULL OR r.transferred_reviewed_fields IS NOT NULL
      OR r.retained_announcement_event_id IS NOT NULL OR r.retained_cancellation_event_id IS NOT NULL
      OR r.side_stories_digest IS NOT NULL
      OR EXISTS (SELECT 1 FROM domain_events e WHERE e.aggregate_type='ANIME' AND e.aggregate_id=r.retired_id)
    )
  ) THEN
    RAISE EXCEPTION 'retired title has dependent records';
  END IF;

  SELECT array_agg(r.retired_id ORDER BY r.retired_id),jsonb_agg(to_jsonb(r) ORDER BY r.retired_id)
    INTO redirect_ids,redirect_facts
    FROM (SELECT * FROM anime_redirects WHERE anime_id=retired ORDER BY retired_id LIMIT 101) r;
  IF redirect_ids IS NULL OR cardinality(redirect_ids)>100 THEN
    RAISE EXCEPTION 'redirected placeholder merge requires between 1 and 100 prior redirects';
  END IF;
  IF EXISTS (SELECT 1 FROM anime_external_ids a JOIN anime_external_ids b USING(provider)
    WHERE a.anime_id=retired AND b.anime_id=survivor) THEN
    RAISE EXCEPTION 'provider identity slots overlap';
  END IF;
  SELECT COALESCE(array_agg(i.id ORDER BY i.id),ARRAY[]::uuid[]),
         jsonb_agg(to_jsonb(i) ORDER BY i.id)
    INTO mapping_ids,mapping_facts
    FROM (SELECT * FROM anime_external_ids WHERE anime_id=retired ORDER BY id LIMIT 101) i;
  IF cardinality(mapping_ids)>100 THEN
    RAISE EXCEPTION 'too many provider mappings for placeholder merge';
  END IF;

  redirect_digest := encode(sha256(convert_to(jsonb_build_array(
    retired,survivor,redirect_facts,mapping_facts,to_jsonb(observation),provider_key,provider_policy,
    (SELECT to_jsonb(a)-ARRAY['id','created_at','updated_at'] FROM anime a WHERE a.id=retired)
  )::text,'UTF8')),'hex');
  IF apply THEN
    IF redirect_digest<>expected_digest THEN
      RAISE EXCEPTION 'redirects changed since review';
    END IF;
    IF mapping_ids IS DISTINCT FROM expected THEN
      RAISE EXCEPTION 'provider mappings changed since review';
    END IF;
    UPDATE anime_redirects r SET anime_id=survivor,first_survivor_id=COALESCE(r.first_survivor_id,retired)
      WHERE r.retired_id=ANY(redirect_ids);
    UPDATE catalog_base_metadata SET anime_id=survivor WHERE anime_id=retired;
    UPDATE catalog_metadata SET anime_id=survivor WHERE anime_id=retired;
    PERFORM review_catalog_placeholder_merge(retired,survivor,expected_mappings,reference,true);
    UPDATE anime_redirects r
      SET retargeted_redirect_ids=redirect_ids, redirect_digest=expected_digest, redirect_metadata_included=true
      WHERE r.retired_id=retired;
  END IF;
  RETURN NEXT;
END
$review$;

REVOKE ALL ON FUNCTION review_catalog_redirected_metadata_merge(uuid, uuid, uuid[], text, text, boolean) FROM PUBLIC;
