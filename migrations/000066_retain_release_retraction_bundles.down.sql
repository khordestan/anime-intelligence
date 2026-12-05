DO $rollback$
BEGIN
  LOCK TABLE anime IN ACCESS EXCLUSIVE MODE;
  LOCK TABLE anime_redirects IN ACCESS EXCLUSIVE MODE;
  IF EXISTS (SELECT 1 FROM anime_redirects WHERE includes_release_retraction
    AND cardinality(retained_release_event_ids)>2) THEN
    RAISE EXCEPTION 'refusing to discard recorded release retraction bundles';
  END IF;
  ALTER TABLE anime_redirects DROP CONSTRAINT anime_redirects_retraction_bundle_check,
    ADD CONSTRAINT anime_redirects_check19 CHECK (NOT includes_release_retraction OR (
      transferred_confirmed_schedule AND cardinality(retained_release_event_ids)=2
      AND retained_release_event_ids IS NOT NULL
    ));
END
$rollback$;

CREATE OR REPLACE FUNCTION review_catalog_retracted_release_merge(
  retired uuid, survivor uuid, expected_mappings uuid[], expected_digest text, reference text, apply boolean
) RETURNS TABLE(mapping_ids uuid[], schedule_ids uuid[], event_ids uuid[], schedule_digest text)
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog, public, pg_temp
SET row_security = off
SET lock_timeout = '3s'
SET TimeZone = 'UTC'
AS $review$
DECLARE
  prior anime_redirects%ROWTYPE;
  original domain_events%ROWTYPE;
  receipt domain_events%ROWTYPE;
  latest airing_schedule%ROWTYPE;
  observation catalog_schedule_observations%ROWTYPE;
  source_display jsonb;
  history_facts jsonb;
  mapping_facts jsonb;
  authority jsonb;
  first_confirmation integer;
BEGIN
  IF NOT has_column_privilege(session_user, 'public.anime_redirects', 'review_reference', 'SELECT') THEN
    RAISE EXCEPTION 'catalog merge reviewer required' USING ERRCODE='42501';
  END IF;
  IF retired IS NULL OR survivor IS NULL OR retired=survivor OR apply IS NULL
     OR expected_mappings IS NULL OR cardinality(expected_mappings)>100
     OR reference IS NULL OR length(btrim(reference)) NOT BETWEEN 1 AND 512
     OR (apply AND (expected_digest IS NULL OR expected_digest !~ '^[0-9a-f]{64}$')) THEN
    RAISE EXCEPTION 'invalid reviewed release merge';
  END IF;
  PERFORM pg_advisory_xact_lock(742019684);
  IF apply THEN
    LOCK TABLE anime IN ACCESS EXCLUSIVE MODE;
    LOCK TABLE airing_schedule,catalog_schedule_observations IN SHARE ROW EXCLUSIVE MODE;
    LOCK TABLE domain_events,data_sources IN SHARE MODE;
    LOCK TABLE release_email_jobs,release_push_subscriptions IN EXCLUSIVE MODE;
  END IF;

  SELECT r.* INTO prior FROM anime_redirects r WHERE r.retired_id=retired;
  IF FOUND THEN
    IF NOT prior.includes_release_retraction OR (apply AND prior.schedule_digest<>expected_digest) THEN
      RAISE EXCEPTION 'merge differs from recorded prediction review';
    END IF;
    mapping_ids := review_catalog_placeholder_merge(retired,survivor,expected_mappings,reference,apply);
    schedule_ids := prior.transferred_schedule_history_ids;
    event_ids := prior.retained_release_event_ids;
    schedule_digest := prior.schedule_digest;
    RETURN NEXT;
    RETURN;
  END IF;

  SELECT to_jsonb(a)-ARRAY['id','created_at','updated_at'] INTO source_display FROM anime a
  JOIN anime b ON b.id=survivor WHERE a.id=retired
    AND (to_jsonb(a)-ARRAY['id','created_at','updated_at'])=(to_jsonb(b)-ARRAY['id','created_at','updated_at']);
  IF source_display IS NULL THEN
    RAISE EXCEPTION 'prediction merge requires matching public title fields';
  END IF;

  SELECT s.* INTO latest FROM airing_schedule s WHERE s.anime_id=retired ORDER BY s.revision DESC,s.id LIMIT 1;
  SELECT e.* INTO original FROM domain_events e WHERE e.aggregate_type='ANIME' AND e.aggregate_id=retired
    AND e.event_type='EPISODE_RELEASED' AND e.payload->'number'=to_jsonb(latest.episode_number)
    AND e.payload->>'track'=latest.release_track ORDER BY e.id LIMIT 1;
  SELECT e.* INTO receipt FROM domain_events e WHERE e.event_key='episode-retracted:'||original.id
    AND e.event_type='EPISODE_RELEASE_RETRACTED' AND e.aggregate_type='ANIME' AND e.aggregate_id=retired
    AND e.payload->>'originalEventId'=original.id::text AND e.payload->>'revisionId'=latest.id::text
    AND e.payload->>'reviewDigest' ~ '^[0-9a-f]{64}$' AND e.occurred_at>=original.occurred_at;
  IF receipt.id IS NULL OR latest.actual_released_at IS NULL OR latest.actual_released_at=original.occurred_at
     OR NOT published_schedule_event_matches(original,retired) THEN
    RAISE EXCEPTION 'release merge requires a reviewed retraction and its latest revised confirmation';
  END IF;
  event_ids := ARRAY[original.id,receipt.id];
  IF EXISTS (SELECT 1 FROM release_email_jobs WHERE event_id=ANY(event_ids))
     OR EXISTS (SELECT 1 FROM release_push_subscriptions WHERE event_id=ANY(event_ids))
     OR EXISTS (SELECT 1 FROM domain_events WHERE aggregate_type='ANIME' AND aggregate_id=survivor) THEN
    RAISE EXCEPTION 'retired title has indirect catalog dependencies';
  END IF;
  PERFORM assert_catalog_merge_dependencies_retaining_events(retired,false,false,true,event_ids);

  SELECT jsonb_build_array(d.provider_key,d.policy_url) INTO authority FROM data_sources d
  JOIN anime_external_ids i ON i.provider=d.provider_key AND i.anime_id=retired
  WHERE d.id=latest.source_id AND d.enabled AND btrim(COALESCE(d.policy_url,''))<>''
    AND d.provider_key=receipt.payload->>'provider';

  SELECT array_agg(s.id ORDER BY s.revision,s.id),jsonb_agg(to_jsonb(s) ORDER BY s.revision,s.id),
         min(s.revision) FILTER (WHERE s.actual_released_at IS NOT NULL)
    INTO schedule_ids,history_facts,first_confirmation
    FROM (SELECT * FROM airing_schedule WHERE anime_id=retired ORDER BY revision,id LIMIT 101) s;
  IF authority IS NULL OR cardinality(schedule_ids) NOT BETWEEN 2 AND 100
     OR latest.revision<>cardinality(schedule_ids)
     OR EXISTS (
       SELECT 1 FROM airing_schedule s WHERE s.id=ANY(schedule_ids) AND (
         s.revision<1 OR s.source_id IS DISTINCT FROM latest.source_id
         OR (s.episode_number,s.release_track)<>(latest.episode_number,latest.release_track)
         OR (s.revision<first_confirmation AND (
           s.actual_released_at IS NOT NULL OR s.scheduled_at IS NULL OR s.schedule_status<>'SCHEDULED'
         ))
         OR (s.revision>=first_confirmation AND (
           s.actual_released_at IS NULL OR s.schedule_status<>'RELEASED'
           OR s.actual_released_at<>CASE WHEN s.revision=latest.revision THEN latest.actual_released_at ELSE original.occurred_at END
         ))
       )
     )
     OR EXISTS (SELECT 1 FROM airing_schedule WHERE anime_id=survivor)
     OR EXISTS (SELECT 1 FROM pg_constraint WHERE contype='f' AND confrelid='public.airing_schedule'::regclass) THEN
    RAISE EXCEPTION 'release merge requires one compatible provider schedule history';
  END IF;

  IF EXISTS (SELECT 1 FROM catalog_schedule_observations WHERE anime_id=survivor)
     OR EXISTS (SELECT 1 FROM catalog_schedule_observations o WHERE o.anime_id=retired AND o.source_id<>latest.source_id)
     OR EXISTS (SELECT 1 FROM pg_constraint WHERE contype='f' AND confrelid='public.catalog_schedule_observations'::regclass) THEN
    RAISE EXCEPTION 'prediction merge requires compatible schedule observations';
  END IF;
  SELECT * INTO observation FROM catalog_schedule_observations WHERE anime_id=retired AND source_id=latest.source_id;

  IF EXISTS (SELECT 1 FROM anime_external_ids a JOIN anime_external_ids b USING(provider)
    WHERE a.anime_id=retired AND b.anime_id=survivor) THEN
    RAISE EXCEPTION 'provider identity slots overlap';
  END IF;
  SELECT COALESCE(array_agg(i.id ORDER BY i.id),ARRAY[]::uuid[]),
         jsonb_agg(jsonb_build_array(i.id,i.provider,i.external_id) ORDER BY i.id)
    INTO mapping_ids,mapping_facts
    FROM (SELECT * FROM anime_external_ids WHERE anime_id=retired ORDER BY id LIMIT 101) i;
  IF cardinality(mapping_ids)>100 THEN
    RAISE EXCEPTION 'too many provider mappings for prediction merge';
  END IF;

  schedule_digest := encode(sha256(convert_to(jsonb_build_array(
    retired,survivor,source_display,history_facts,authority,mapping_facts,
    to_jsonb(original),to_jsonb(receipt),to_jsonb(observation)
  )::text,'UTF8')),'hex');
  IF apply THEN
    IF schedule_digest<>expected_digest THEN
      RAISE EXCEPTION 'prediction changed since review';
    END IF;
    UPDATE airing_schedule SET anime_id=survivor WHERE id=ANY(schedule_ids);
    UPDATE catalog_schedule_observations SET anime_id=survivor WHERE anime_id=retired AND source_id=observation.source_id;
    mapping_ids := review_catalog_retire_title_retaining_events(retired,survivor,expected_mappings,reference,true,event_ids);
    UPDATE anime_redirects SET transferred_schedule_id=latest.id,schedule_digest=expected_digest,
      transferred_schedule_history_ids=schedule_ids,transferred_confirmed_schedule=true,
      retained_release_event_id=original.id,retained_release_event_ids=event_ids,includes_release_retraction=true
    WHERE retired_id=retired;
  END IF;
  RETURN NEXT;
END
$review$;
