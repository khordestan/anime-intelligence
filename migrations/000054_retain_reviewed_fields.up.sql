ALTER TABLE anime_redirects ADD COLUMN transferred_reviewed_fields text[]
  CHECK (transferred_reviewed_fields IS NULL OR (metadata_digest IS NOT NULL AND cardinality(transferred_reviewed_fields)>0));

CREATE FUNCTION review_catalog_field_choices_merge(
  retired uuid, survivor uuid, expected_mappings uuid[], expected_digest text, reference text, apply boolean
) RETURNS TABLE(mapping_ids uuid[], observation_digest text, reviewed_fields text[])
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
  choice_facts jsonb;
  projected jsonb;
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
    IF redirect.metadata_digest IS NULL OR (redirect.transferred_reviewed_field IS NULL AND redirect.transferred_reviewed_fields IS NULL) OR (apply AND redirect.metadata_digest<>expected_digest) THEN
      RAISE EXCEPTION 'merge differs from recorded metadata review';
    END IF;
    mapping_ids := review_catalog_placeholder_merge(retired, survivor, expected_mappings, reference, apply);
    observation_digest := redirect.metadata_digest;
    reviewed_fields := COALESCE(redirect.transferred_reviewed_fields,ARRAY[redirect.transferred_reviewed_field]);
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
  IF source_observation.source_id IS NULL
     OR (source_observation.source_id,source_observation.observed_at) IS DISTINCT FROM
        (base_observation.source_id,base_observation.observed_at)
     OR COALESCE(base_observation.payload->'relations','[]'::jsonb)<>'[]'::jsonb
     OR COALESCE(base_observation.payload->'episodes','[]'::jsonb)<>'[]'::jsonb
     OR EXISTS (
       SELECT 1 FROM pg_constraint p WHERE p.contype='f'
         AND (p.confrelid='public.catalog_field_choice_audits'::regclass
           OR (p.confrelid='public.catalog_field_choices'::regclass AND NOT (p.conrelid='public.catalog_field_choice_audits'::regclass
             AND p.conname='catalog_field_choice_audits_anime_id_field_fkey')))
     ) THEN
    RAISE EXCEPTION 'metadata merge requires compatible primary observations';
  END IF;

  SELECT array_agg(c.field ORDER BY c.field),jsonb_agg(to_jsonb(c) ORDER BY c.field)
    INTO reviewed_fields,choice_facts FROM catalog_field_choices c WHERE c.anime_id=retired;
  IF reviewed_fields IS NULL THEN
    RAISE EXCEPTION 'metadata merge requires reviewed field choices';
  END IF;
  projected := base_observation.payload;
  FOR choice IN SELECT c.* FROM catalog_field_choices c WHERE c.anime_id=retired ORDER BY c.field
  LOOP
    IF choice.revision>100 OR NOT EXISTS (
      SELECT 1 FROM catalog_field_choice_audits a WHERE a.anime_id=retired AND a.field=choice.field
      GROUP BY a.anime_id,a.field
      HAVING count(*)=choice.revision AND min(a.revision)=1 AND max(a.revision)=choice.revision
    ) THEN
      RAISE EXCEPTION 'reviewed field audit history is incomplete or too large';
    END IF;
    IF choice.mode='BASE' THEN
      CONTINUE;
    END IF;
    IF NOT EXISTS (
      SELECT 1 FROM anime_external_ids i JOIN data_sources s ON s.provider_key=i.provider
      WHERE i.anime_id=retired AND s.id=choice.source_id AND i.external_id=choice.external_id
        AND s.enabled AND btrim(COALESCE(s.policy_url,''))<>''
    ) THEN
      RAISE EXCEPTION 'reviewed field has no approved source mapping';
    END IF;
    -- Match the neutral feed's omitted empty fields, while retaining known zero episode totals.
    IF choice.value='[]'::jsonb
       OR (choice.field IN ('season','nativeTitle','synopsis') AND choice.value='""'::jsonb)
       OR (choice.field='releaseYear' AND choice.value='0'::jsonb)
       OR (choice.field='episodeCount' AND choice.value='null'::jsonb) THEN
      projected := projected-choice.field;
    ELSE
      projected := projected||jsonb_build_object(choice.field,choice.value);
    END IF;
  END LOOP;
  IF source_observation.payload IS DISTINCT FROM projected THEN
    RAISE EXCEPTION 'metadata merge requires matching reviewed field projections';
  END IF;
  SELECT jsonb_agg(jsonb_build_array(a.field,a.revision,a.payload) ORDER BY a.field,a.revision) INTO audit_facts
    FROM catalog_field_choice_audits a WHERE a.anime_id=retired;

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
    retired,survivor,source_display,to_jsonb(source_observation),provider_key,mapping_facts,to_jsonb(base_observation),choice_facts,audit_facts
  )::text,'UTF8')),'hex');
  IF apply THEN
    IF observation_digest<>expected_digest THEN
      RAISE EXCEPTION 'metadata observation changed since review';
    END IF;
    INSERT INTO catalog_field_choices(anime_id,field,revision,mode,source_id,external_id,value,observed_at,reviewed_at,reference,decision_hash)
      SELECT survivor,c.field,c.revision,c.mode,c.source_id,c.external_id,c.value,c.observed_at,c.reviewed_at,c.reference,c.decision_hash
      FROM catalog_field_choices c WHERE c.anime_id=retired;
    UPDATE catalog_field_choice_audits SET anime_id=survivor WHERE anime_id=retired;
    DELETE FROM catalog_field_choices WHERE anime_id=retired;
    UPDATE catalog_base_metadata SET anime_id=survivor WHERE anime_id=retired;
    UPDATE catalog_metadata SET anime_id=survivor WHERE anime_id=retired;
    -- The original procedure checks all remaining dependencies and records the
    -- redirect. Any conflict rolls back the metadata transfer and the redirect.
    mapping_ids := review_catalog_placeholder_merge(retired, survivor, expected_mappings, reference, true);
    UPDATE anime_redirects SET metadata_digest=observation_digest,transferred_reviewed_fields=reviewed_fields WHERE retired_id=retired;
  END IF;
  RETURN NEXT;
END
$review$;

REVOKE ALL ON FUNCTION review_catalog_field_choices_merge(uuid, uuid, uuid[], text, text, boolean) FROM PUBLIC;
