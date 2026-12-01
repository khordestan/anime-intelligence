ALTER TABLE anime_redirects ADD COLUMN transferred_schedule_history_ids uuid[]
  CHECK (transferred_schedule_history_ids IS NULL OR (
    transferred_schedule_id IS NOT NULL AND cardinality(transferred_schedule_history_ids) BETWEEN 2 AND 100
    AND transferred_schedule_history_ids[cardinality(transferred_schedule_history_ids)]=transferred_schedule_id
  ));

CREATE FUNCTION review_catalog_prediction_history_merge(
  retired uuid, survivor uuid, expected_mappings uuid[], expected_digest text, reference text, apply boolean
) RETURNS TABLE(mapping_ids uuid[], schedule_id uuid, schedule_digest text, schedule_ids uuid[])
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog, public, pg_temp
SET row_security = off
SET lock_timeout = '3s'
SET TimeZone = 'UTC'
AS $review$
DECLARE
  prior anime_redirects%ROWTYPE;
  prediction airing_schedule%ROWTYPE;
  source_display jsonb;
  target_display jsonb;
  provider_authority jsonb;
  revision_facts jsonb;
  mapping_facts jsonb;
BEGIN
  IF NOT has_column_privilege(session_user, 'public.anime_redirects', 'review_reference', 'SELECT') THEN
    RAISE EXCEPTION 'catalog merge reviewer required' USING ERRCODE='42501';
  END IF;
  IF retired IS NULL OR survivor IS NULL OR retired=survivor OR apply IS NULL
     OR expected_mappings IS NULL OR cardinality(expected_mappings)>100
     OR reference IS NULL OR length(btrim(reference)) NOT BETWEEN 1 AND 512
     OR (apply AND (expected_digest IS NULL OR expected_digest !~ '^[0-9a-f]{64}$')) THEN
    RAISE EXCEPTION 'invalid reviewed prediction merge';
  END IF;

  PERFORM pg_advisory_xact_lock(742019684);
  IF apply THEN
    LOCK TABLE anime IN ACCESS EXCLUSIVE MODE;
    LOCK TABLE airing_schedule IN SHARE ROW EXCLUSIVE MODE;
    LOCK TABLE domain_events,data_sources IN SHARE MODE;
  END IF;

  SELECT r.* INTO prior FROM anime_redirects r WHERE r.retired_id=retired;
  IF FOUND THEN
    IF prior.schedule_digest IS NULL OR (apply AND prior.schedule_digest<>expected_digest) THEN
      RAISE EXCEPTION 'merge differs from recorded prediction review';
    END IF;
    mapping_ids := review_catalog_placeholder_merge(retired,survivor,expected_mappings,reference,apply);
    schedule_id := prior.transferred_schedule_id;
    schedule_digest := prior.schedule_digest;
    schedule_ids := COALESCE(prior.transferred_schedule_history_ids,ARRAY[prior.transferred_schedule_id]);
    RETURN NEXT;
    RETURN;
  END IF;

  SELECT to_jsonb(a)-ARRAY['id','created_at','updated_at'] INTO source_display FROM anime a WHERE id=retired;
  SELECT to_jsonb(a)-ARRAY['id','created_at','updated_at'] INTO target_display FROM anime a WHERE id=survivor;
  IF source_display IS NULL OR source_display IS DISTINCT FROM target_display THEN
    RAISE EXCEPTION 'prediction merge requires matching public title fields';
  END IF;
  PERFORM assert_catalog_merge_dependencies(retired, false, false, true);

  SELECT p.* INTO prediction FROM airing_schedule p WHERE p.anime_id=retired ORDER BY p.revision DESC,p.id LIMIT 1;
  SELECT array_agg(p.id ORDER BY p.revision,p.id),jsonb_agg(to_jsonb(p) ORDER BY p.revision,p.id)
    INTO schedule_ids,revision_facts
    FROM (
      SELECT * FROM airing_schedule WHERE anime_id=retired ORDER BY revision,id LIMIT 101
    ) p;
  SELECT jsonb_build_array(s.provider_key,s.policy_url) INTO provider_authority
  FROM data_sources s JOIN anime_external_ids i ON i.provider=s.provider_key AND i.anime_id=retired
  WHERE s.id=prediction.source_id AND s.enabled AND btrim(COALESCE(s.policy_url,''))<>'';
  IF schedule_ids IS NULL OR cardinality(schedule_ids)>100 OR cardinality(schedule_ids)<>prediction.revision
     OR provider_authority IS NULL OR EXISTS (
       SELECT 1 FROM airing_schedule p WHERE p.anime_id=retired AND (
         p.actual_released_at IS NOT NULL OR p.scheduled_at IS NULL OR p.schedule_status<>'SCHEDULED'
         OR p.revision<1 OR p.episode_number<>prediction.episode_number OR p.release_track<>prediction.release_track
         OR p.source_id IS DISTINCT FROM prediction.source_id
       )
     )
     OR EXISTS (SELECT 1 FROM airing_schedule WHERE anime_id=survivor)
     OR EXISTS (SELECT 1 FROM domain_events WHERE aggregate_type='ANIME' AND aggregate_id=survivor)
     OR EXISTS (SELECT 1 FROM pg_constraint WHERE contype='f' AND confrelid='public.airing_schedule'::regclass) THEN
    RAISE EXCEPTION 'prediction merge requires one approved prediction history with no published history';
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
    RAISE EXCEPTION 'too many provider mappings for prediction merge';
  END IF;

  schedule_id := prediction.id;
  schedule_digest := encode(sha256(convert_to(jsonb_build_array(
    retired,survivor,source_display,CASE WHEN cardinality(schedule_ids)=1 THEN to_jsonb(prediction) ELSE revision_facts END,provider_authority,mapping_facts)::text,'UTF8')),'hex');
  IF apply THEN
    IF schedule_digest<>expected_digest THEN
      RAISE EXCEPTION 'prediction changed since review';
    END IF;
    UPDATE airing_schedule SET anime_id=survivor WHERE id=ANY(schedule_ids);
    mapping_ids := review_catalog_placeholder_merge(retired,survivor,expected_mappings,reference,true);
    UPDATE anime_redirects SET transferred_schedule_id=schedule_id,schedule_digest=expected_digest,
      transferred_schedule_history_ids=CASE WHEN cardinality(schedule_ids)>1 THEN schedule_ids END
      WHERE retired_id=retired;
  END IF;
  RETURN NEXT;
END
$review$;

REVOKE ALL ON FUNCTION review_catalog_prediction_history_merge(uuid, uuid, uuid[], text, text, boolean) FROM PUBLIC;

CREATE OR REPLACE FUNCTION review_catalog_prediction_merge(
  retired uuid, survivor uuid, expected_mappings uuid[], expected_digest text, reference text, apply boolean
) RETURNS TABLE(mapping_ids uuid[], schedule_id uuid, schedule_digest text)
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog, public, pg_temp
AS $review$
DECLARE
  history_ids uuid[];
BEGIN
  SELECT m.mapping_ids,m.schedule_id,m.schedule_digest,m.schedule_ids
  INTO STRICT mapping_ids,schedule_id,schedule_digest,history_ids
  FROM review_catalog_prediction_history_merge(retired,survivor,expected_mappings,expected_digest,reference,apply) m;
  IF cardinality(history_ids)<>1 THEN
    RAISE EXCEPTION 'prediction history requires a history-aware reviewer';
  END IF;
  RETURN NEXT;
END
$review$;
