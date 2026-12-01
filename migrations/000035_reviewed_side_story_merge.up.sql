CREATE FUNCTION assert_catalog_merge_dependencies(retired uuid, transfer_metadata boolean, transfer_relation boolean)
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
    IF transfer_relation AND checked_fk.schema_name='public'
       AND checked_fk.table_name='anime_relations'
       AND checked_fk.column_name IN ('source_anime_id','target_anime_id') THEN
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

REVOKE ALL ON FUNCTION assert_catalog_merge_dependencies(uuid, boolean, boolean) FROM PUBLIC;

CREATE OR REPLACE FUNCTION assert_catalog_merge_dependencies(retired uuid, transfer_metadata boolean)
RETURNS void LANGUAGE sql
SET search_path = pg_catalog, public, pg_temp
SET row_security = off
AS $guard$
  SELECT assert_catalog_merge_dependencies(retired, transfer_metadata, false)
$guard$;

ALTER TABLE anime_redirects ADD COLUMN transferred_relation_id uuid;
ALTER TABLE anime_redirects ADD COLUMN relation_digest text
  CHECK (relation_digest ~ '^[0-9a-f]{64}$');
ALTER TABLE anime_redirects ADD CHECK ((transferred_relation_id IS NULL) = (relation_digest IS NULL));

CREATE FUNCTION review_catalog_side_story_merge(
  retired uuid, survivor uuid, expected_mappings uuid[], expected_digest text, reference text, apply boolean
) RETURNS TABLE(mapping_ids uuid[], relation_id uuid, relation_digest text)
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
  IF proposed_source=proposed_target OR EXISTS (
    SELECT 1 FROM anime_relations r
    WHERE r.relation_type='SIDE_STORY' AND r.source_anime_id=proposed_source AND r.target_anime_id=proposed_target
  ) THEN
    RAISE EXCEPTION 'side story relation would conflict after merge';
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

  relation_id := edge.id;
  relation_digest := encode(sha256(convert_to(jsonb_build_array(
    retired,survivor,source_display,to_jsonb(edge),provider_authority,mapping_facts
  )::text,'UTF8')),'hex');
  IF apply THEN
    IF relation_digest<>expected_digest THEN
      RAISE EXCEPTION 'relation changed since review';
    END IF;
    UPDATE anime_relations SET source_anime_id=proposed_source,target_anime_id=proposed_target WHERE id=edge.id;
    mapping_ids := review_catalog_placeholder_merge(retired,survivor,expected_mappings,reference,true);
    UPDATE anime_redirects SET transferred_relation_id=edge.id,relation_digest=expected_digest WHERE retired_id=retired;
  END IF;
  RETURN NEXT;
END
$review$;

REVOKE ALL ON FUNCTION review_catalog_side_story_merge(uuid, uuid, uuid[], text, text, boolean) FROM PUBLIC;
