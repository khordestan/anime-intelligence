ALTER TABLE anime_redirects ADD COLUMN transferred_reviewed_field text
  CHECK (transferred_reviewed_field IS NULL OR metadata_digest IS NOT NULL);

CREATE FUNCTION assert_catalog_merge_dependencies_retaining_choice(retired uuid)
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
    IF checked_fk.schema_name='public'
       AND checked_fk.table_name IN ('catalog_metadata','catalog_base_metadata','catalog_field_choices')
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

REVOKE ALL ON FUNCTION assert_catalog_merge_dependencies_retaining_choice(uuid) FROM PUBLIC;

CREATE FUNCTION review_catalog_field_choice_merge(
  retired uuid, survivor uuid, expected_mappings uuid[], expected_digest text, reference text, apply boolean
) RETURNS TABLE(mapping_ids uuid[], observation_digest text, reviewed_field text)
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
  base_observation catalog_base_metadata%ROWTYPE;
  choice catalog_field_choices%ROWTYPE;
  audit_facts jsonb;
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
    LOCK TABLE catalog_field_choices,catalog_field_choice_audits IN SHARE ROW EXCLUSIVE MODE;
    LOCK TABLE data_sources IN SHARE MODE;
    PERFORM 1 FROM catalog_base_metadata WHERE anime_id IN (retired,survivor) FOR UPDATE;
    PERFORM 1 FROM catalog_metadata WHERE anime_id IN (retired,survivor) FOR UPDATE;
  END IF;

  SELECT r.* INTO redirect FROM anime_redirects r WHERE r.retired_id=retired;
  IF FOUND THEN
    IF redirect.metadata_digest IS NULL OR redirect.transferred_reviewed_field IS NULL OR (apply AND redirect.metadata_digest<>expected_digest) THEN
      RAISE EXCEPTION 'merge differs from recorded metadata review';
    END IF;
    mapping_ids := review_catalog_placeholder_merge(retired, survivor, expected_mappings, reference, apply);
    observation_digest := redirect.metadata_digest;
    reviewed_field := redirect.transferred_reviewed_field;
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
     OR EXISTS (SELECT 1 FROM catalog_field_choices WHERE anime_id=survivor)
     OR EXISTS (SELECT 1 FROM airing_schedule WHERE anime_id IN (retired,survivor)) THEN
    RAISE EXCEPTION 'metadata merge requires an unused target authority and no schedule or field decisions';
  END IF;

  SELECT m.* INTO source_observation FROM catalog_metadata m WHERE m.anime_id=retired;
  SELECT b.* INTO base_observation FROM catalog_base_metadata b WHERE b.anime_id=retired;
  BEGIN
    SELECT c.* INTO STRICT choice FROM catalog_field_choices c WHERE c.anime_id=retired;
  EXCEPTION WHEN no_data_found OR too_many_rows THEN
    RAISE EXCEPTION 'metadata merge requires exactly one reviewed field';
  END;
  IF choice.mode<>'SELECT' OR choice.field NOT IN ('genres','studios','synonyms','themes','demographics','tags')
     OR choice.revision>100 OR source_observation.source_id IS NULL
     OR (source_observation.source_id,source_observation.observed_at) IS DISTINCT FROM
        (base_observation.source_id,base_observation.observed_at)
     OR source_observation.payload IS DISTINCT FROM
        (CASE WHEN choice.value='[]'::jsonb THEN base_observation.payload-choice.field
              ELSE base_observation.payload||jsonb_build_object(choice.field,choice.value) END)
     OR COALESCE(base_observation.payload->'relations','[]'::jsonb)<>'[]'::jsonb
     OR COALESCE(base_observation.payload->'episodes','[]'::jsonb)<>'[]'::jsonb
     OR NOT EXISTS (
       SELECT 1 FROM anime_external_ids i JOIN data_sources s ON s.provider_key=i.provider
       WHERE i.anime_id=retired AND s.id=choice.source_id AND i.external_id=choice.external_id
         AND s.enabled AND btrim(COALESCE(s.policy_url,''))<>''
     )
     OR EXISTS (
       SELECT 1 FROM pg_constraint p WHERE p.contype='f'
         AND (p.confrelid='public.catalog_field_choice_audits'::regclass
           OR (p.confrelid='public.catalog_field_choices'::regclass AND NOT (p.conrelid='public.catalog_field_choice_audits'::regclass
             AND p.conname='catalog_field_choice_audits_anime_id_field_fkey')))
     ) THEN
    RAISE EXCEPTION 'metadata merge requires a matching reviewed label and approved source';
  END IF;
  SELECT jsonb_agg(a.payload ORDER BY a.revision) INTO audit_facts
  FROM catalog_field_choice_audits a WHERE a.anime_id=retired AND a.field=choice.field;
  IF jsonb_array_length(audit_facts) IS DISTINCT FROM choice.revision
     OR EXISTS (SELECT 1 FROM catalog_field_choice_audits a WHERE a.anime_id=retired AND a.field=choice.field
       AND a.revision NOT BETWEEN 1 AND choice.revision) THEN
    RAISE EXCEPTION 'reviewed field audit history is incomplete';
  END IF;
  reviewed_field := choice.field;
  PERFORM assert_catalog_merge_dependencies_retaining_choice(retired);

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
    retired,survivor,source_display,to_jsonb(source_observation),provider_key,mapping_facts,to_jsonb(base_observation),to_jsonb(choice),audit_facts
  )::text,'UTF8')),'hex');
  IF apply THEN
    IF observation_digest<>expected_digest THEN
      RAISE EXCEPTION 'metadata observation changed since review';
    END IF;
    INSERT INTO catalog_field_choices(anime_id,field,revision,mode,source_id,external_id,value,observed_at,reviewed_at,reference,decision_hash)
      VALUES(survivor,choice.field,choice.revision,choice.mode,choice.source_id,choice.external_id,choice.value,
        choice.observed_at,choice.reviewed_at,choice.reference,choice.decision_hash);
    UPDATE catalog_field_choice_audits SET anime_id=survivor WHERE anime_id=retired AND field=choice.field;
    DELETE FROM catalog_field_choices WHERE anime_id=retired AND field=choice.field;
    UPDATE catalog_base_metadata SET anime_id=survivor WHERE anime_id=retired;
    UPDATE catalog_metadata SET anime_id=survivor WHERE anime_id=retired;
    -- The original procedure checks all remaining dependencies and records the
    -- redirect. Any conflict rolls back the metadata transfer and the redirect.
    mapping_ids := review_catalog_placeholder_merge(retired, survivor, expected_mappings, reference, true);
    UPDATE anime_redirects SET metadata_digest=observation_digest,transferred_reviewed_field=choice.field WHERE retired_id=retired;
  END IF;
  RETURN NEXT;
END
$review$;

REVOKE ALL ON FUNCTION review_catalog_field_choice_merge(uuid, uuid, uuid[], text, text, boolean) FROM PUBLIC;
