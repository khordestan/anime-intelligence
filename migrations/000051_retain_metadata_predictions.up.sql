ALTER TABLE anime_redirects ADD COLUMN transferred_schedule_metadata boolean NOT NULL DEFAULT false
  CHECK (NOT transferred_schedule_metadata OR schedule_digest IS NOT NULL);

CREATE FUNCTION review_catalog_schedule_bundle_merge(
  retired uuid, survivor uuid, expected_mappings uuid[], expected_digest text, reference text, apply boolean, include_confirmed boolean, preserve_event boolean, include_metadata boolean
) RETURNS TABLE(mapping_ids uuid[], schedule_id uuid, schedule_digest text, schedule_ids uuid[], event_id uuid, event_ids uuid[])
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog, public, pg_temp
SET row_security = off
SET lock_timeout = '3s'
SET TimeZone = 'UTC'
SET app.catalog_metadata_projection = '1'
AS $review$
DECLARE
  prior anime_redirects%ROWTYPE;
  event_facts jsonb;
  prediction airing_schedule%ROWTYPE;
  source_display jsonb;
  target_display jsonb;
  provider_authority jsonb;
  revision_facts jsonb;
  observation catalog_schedule_observations%ROWTYPE;
  metadata catalog_metadata%ROWTYPE;
  mapping_facts jsonb;
BEGIN
  IF NOT has_column_privilege(session_user, 'public.anime_redirects', 'review_reference', 'SELECT') THEN
    RAISE EXCEPTION 'catalog merge reviewer required' USING ERRCODE='42501';
  END IF;
  IF retired IS NULL OR survivor IS NULL OR retired=survivor OR apply IS NULL OR include_confirmed IS NULL OR preserve_event IS NULL OR include_metadata IS NULL
     OR (include_metadata AND (include_confirmed OR preserve_event))
     OR expected_mappings IS NULL OR cardinality(expected_mappings)>100
     OR reference IS NULL OR length(btrim(reference)) NOT BETWEEN 1 AND 512
     OR (apply AND (expected_digest IS NULL OR expected_digest !~ '^[0-9a-f]{64}$')) THEN
    RAISE EXCEPTION 'invalid reviewed prediction merge';
  END IF;

  PERFORM pg_advisory_xact_lock(742019684);
  IF apply THEN
    LOCK TABLE anime IN ACCESS EXCLUSIVE MODE;
    LOCK TABLE airing_schedule,catalog_schedule_observations IN SHARE ROW EXCLUSIVE MODE;
    LOCK TABLE domain_events,data_sources IN SHARE MODE;
    IF include_metadata THEN
      LOCK TABLE catalog_metadata,catalog_base_metadata IN SHARE ROW EXCLUSIVE MODE;
    END IF;
    IF preserve_event THEN
      LOCK TABLE release_email_jobs,release_push_subscriptions IN EXCLUSIVE MODE;
    END IF;
  END IF;

  SELECT r.* INTO prior FROM anime_redirects r WHERE r.retired_id=retired;
  IF FOUND THEN
    IF prior.schedule_digest IS NULL OR prior.transferred_schedule_metadata<>include_metadata OR prior.transferred_confirmed_schedule<>include_confirmed
       OR (prior.retained_release_event_id IS NOT NULL)<>preserve_event OR (apply AND prior.schedule_digest<>expected_digest) THEN
      RAISE EXCEPTION 'merge differs from recorded prediction review';
    END IF;
    mapping_ids := review_catalog_placeholder_merge(retired,survivor,expected_mappings,reference,apply);
    schedule_id := prior.transferred_schedule_id;
    schedule_digest := prior.schedule_digest;
    schedule_ids := COALESCE(prior.transferred_schedule_history_ids,ARRAY[prior.transferred_schedule_id]);
    event_id := prior.retained_release_event_id;
    IF event_id IS NOT NULL THEN
      event_ids := COALESCE(prior.retained_release_event_ids,ARRAY[event_id]);
    END IF;
    RETURN NEXT;
    RETURN;
  END IF;

  SELECT to_jsonb(a)-ARRAY['id','created_at','updated_at'] INTO source_display FROM anime a WHERE id=retired;
  SELECT to_jsonb(a)-ARRAY['id','created_at','updated_at'] INTO target_display FROM anime a WHERE id=survivor;
  IF source_display IS NULL OR source_display IS DISTINCT FROM target_display THEN
    RAISE EXCEPTION 'prediction merge requires matching public title fields';
  END IF;
  IF preserve_event THEN
    SELECT array_agg(e.id ORDER BY e.id),jsonb_agg(to_jsonb(e) ORDER BY e.id)
    INTO event_ids,event_facts
    FROM (
      SELECT * FROM domain_events WHERE aggregate_type='ANIME' AND aggregate_id=retired ORDER BY id LIMIT 101
    ) e;
    IF event_ids IS NULL OR cardinality(event_ids)>100
       OR EXISTS (SELECT 1 FROM release_email_jobs q WHERE q.event_id=ANY(event_ids))
       OR EXISTS (SELECT 1 FROM release_push_subscriptions q WHERE q.event_id=ANY(event_ids))
       OR EXISTS (
         SELECT 1 FROM domain_events e WHERE e.id=ANY(event_ids) AND (
           NOT published_schedule_event_matches(e,retired)
         )
       ) THEN
      RAISE EXCEPTION 'published events must match their schedules and have no queued delivery';
    END IF;
    event_id := event_ids[1];
    IF cardinality(event_ids)=1 THEN
      event_facts := event_facts->0;
    END IF;
  END IF;
  PERFORM assert_catalog_merge_dependencies_retaining_events(retired, include_metadata, false, true, event_ids);

  SELECT p.* INTO prediction FROM airing_schedule p WHERE p.anime_id=retired ORDER BY p.revision DESC,p.id DESC LIMIT 1;
  SELECT array_agg(p.id ORDER BY p.revision,p.id),jsonb_agg(to_jsonb(p) ORDER BY p.revision,p.id)
    INTO schedule_ids,revision_facts
    FROM (
      SELECT * FROM airing_schedule WHERE anime_id=retired ORDER BY revision,id LIMIT 101
    ) p;
  SELECT jsonb_build_array(s.provider_key,s.policy_url) INTO provider_authority
  FROM data_sources s JOIN anime_external_ids i ON i.provider=s.provider_key AND i.anime_id=retired
  WHERE s.id=prediction.source_id AND s.enabled AND btrim(COALESCE(s.policy_url,''))<>'';
  IF schedule_ids IS NULL OR cardinality(schedule_ids)>100
     OR provider_authority IS NULL OR EXISTS (
       SELECT 1 FROM airing_schedule p WHERE p.anime_id=retired AND (
         NOT (
           (p.actual_released_at IS NULL AND p.scheduled_at IS NOT NULL AND p.schedule_status='SCHEDULED')
           OR (include_confirmed AND p.actual_released_at IS NOT NULL AND p.schedule_status='RELEASED')
         )
         OR p.source_id IS DISTINCT FROM prediction.source_id
       )
     )
     OR EXISTS (
       SELECT 1 FROM airing_schedule p WHERE p.id=ANY(schedule_ids)
       GROUP BY p.episode_number,p.release_track
       HAVING min(p.revision)<>1 OR max(p.revision)<>count(*)
     )
     OR (include_confirmed AND NOT EXISTS (
       SELECT 1 FROM airing_schedule p WHERE p.id=ANY(schedule_ids) AND p.actual_released_at IS NOT NULL
     ))
     OR (include_confirmed AND EXISTS (
       SELECT 1 FROM airing_schedule p WHERE p.id=ANY(schedule_ids)
       GROUP BY p.episode_number,p.release_track
       HAVING count(DISTINCT p.actual_released_at)>1
          OR min(p.revision) FILTER (WHERE p.actual_released_at IS NOT NULL)
             < max(p.revision) FILTER (WHERE p.actual_released_at IS NULL)
     ))
     OR EXISTS (SELECT 1 FROM airing_schedule WHERE anime_id=survivor)
     OR EXISTS (SELECT 1 FROM domain_events WHERE aggregate_type='ANIME' AND aggregate_id=survivor)
     OR EXISTS (SELECT 1 FROM pg_constraint WHERE contype='f' AND confrelid='public.airing_schedule'::regclass) THEN
    RAISE EXCEPTION 'prediction merge requires approved prediction histories with no published history';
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

  IF EXISTS (SELECT 1 FROM catalog_schedule_observations WHERE anime_id=survivor)
     OR EXISTS (SELECT 1 FROM catalog_schedule_observations o WHERE o.anime_id=retired AND o.source_id<>prediction.source_id)
     OR EXISTS (SELECT 1 FROM pg_constraint WHERE contype='f' AND confrelid='public.catalog_schedule_observations'::regclass) THEN
    RAISE EXCEPTION 'prediction merge requires compatible schedule observations';
  END IF;
  SELECT o.* INTO observation FROM catalog_schedule_observations o
  WHERE o.anime_id=retired AND o.source_id=prediction.source_id;

  IF include_metadata THEN
    SELECT m.* INTO metadata FROM catalog_metadata m WHERE m.anime_id=retired;
    IF metadata.source_id IS DISTINCT FROM prediction.source_id
       OR NOT EXISTS (
         SELECT 1 FROM catalog_base_metadata b
         WHERE b.anime_id=retired AND (b.source_id,b.observed_at,b.payload)=(metadata.source_id,metadata.observed_at,metadata.payload)
       )
       OR NOT EXISTS (
         SELECT 1 FROM anime_external_ids i JOIN data_sources s ON s.provider_key=i.provider
         WHERE i.anime_id=retired AND s.id=metadata.source_id AND i.external_id=metadata.payload->>'externalId'
       )
       OR COALESCE(metadata.payload->'relations','[]'::jsonb)<>'[]'::jsonb
       OR EXISTS (SELECT 1 FROM catalog_metadata WHERE anime_id=survivor)
       OR EXISTS (SELECT 1 FROM catalog_base_metadata WHERE anime_id=survivor)
       OR EXISTS (SELECT 1 FROM catalog_field_choices WHERE anime_id IN (retired,survivor))
       OR EXISTS (
         SELECT 1 FROM jsonb_array_elements(COALESCE(metadata.payload->'episodes','[]'::jsonb)) claim
         WHERE claim ? 'releasedAt' OR NOT EXISTS (
           SELECT 1 FROM airing_schedule a
           WHERE a.id=ANY(schedule_ids) AND claim->'number'=to_jsonb(a.episode_number)
             AND claim->>'track'=a.release_track AND (claim->>'scheduledAt')::timestamptz=a.scheduled_at
         )
       ) THEN
      RAISE EXCEPTION 'prediction merge requires matching unprojected metadata from the schedule provider';
    END IF;
  END IF;

  schedule_id := prediction.id;
  schedule_digest := encode(sha256(convert_to((jsonb_build_array(
    retired,survivor,source_display,CASE WHEN cardinality(schedule_ids)=1 THEN to_jsonb(prediction) ELSE revision_facts END,provider_authority,mapping_facts)
    || CASE WHEN preserve_event THEN jsonb_build_array(event_facts) ELSE '[]'::jsonb END
    || CASE WHEN observation.source_id IS NOT NULL THEN jsonb_build_array(to_jsonb(observation)) ELSE '[]'::jsonb END
    || CASE WHEN include_metadata THEN jsonb_build_array(to_jsonb(metadata)) ELSE '[]'::jsonb END)::text,'UTF8')),'hex');
  IF apply THEN
    IF schedule_digest<>expected_digest THEN
      RAISE EXCEPTION 'prediction changed since review';
    END IF;
    UPDATE airing_schedule SET anime_id=survivor WHERE id=ANY(schedule_ids);
    UPDATE catalog_schedule_observations SET anime_id=survivor WHERE anime_id=retired AND source_id=observation.source_id;
    IF include_metadata THEN
      UPDATE catalog_metadata SET anime_id=survivor WHERE anime_id=retired;
      UPDATE catalog_base_metadata SET anime_id=survivor WHERE anime_id=retired;
    END IF;
    mapping_ids := review_catalog_retire_title_retaining_events(retired,survivor,expected_mappings,reference,true,event_ids);
    UPDATE anime_redirects SET transferred_schedule_id=schedule_id,schedule_digest=expected_digest,
      transferred_schedule_history_ids=CASE WHEN cardinality(schedule_ids)>1 THEN schedule_ids END,
      transferred_confirmed_schedule=include_confirmed,retained_release_event_id=event_id,
      retained_release_event_ids=CASE WHEN cardinality(event_ids)>1 THEN event_ids END,transferred_schedule_metadata=include_metadata
      WHERE retired_id=retired;
  END IF;
  RETURN NEXT;
END
$review$;

REVOKE ALL ON FUNCTION review_catalog_schedule_bundle_merge(uuid, uuid, uuid[], text, text, boolean, boolean, boolean, boolean) FROM PUBLIC;

CREATE OR REPLACE FUNCTION review_catalog_schedule_events_merge(
  retired uuid, survivor uuid, expected_mappings uuid[], expected_digest text, reference text, apply boolean,
  include_confirmed boolean, preserve_event boolean
) RETURNS TABLE(mapping_ids uuid[], schedule_id uuid, schedule_digest text, schedule_ids uuid[], event_id uuid, event_ids uuid[])
LANGUAGE sql SECURITY DEFINER
SET search_path = pg_catalog, public, pg_temp
AS $review$
  SELECT m.* FROM review_catalog_schedule_bundle_merge(
    retired,survivor,expected_mappings,expected_digest,reference,apply,include_confirmed,preserve_event,false) m
$review$;

CREATE FUNCTION review_catalog_metadata_prediction_merge(
  retired uuid, survivor uuid, expected_mappings uuid[], expected_digest text, reference text, apply boolean
) RETURNS TABLE(mapping_ids uuid[], schedule_id uuid, schedule_digest text, schedule_ids uuid[])
LANGUAGE sql SECURITY DEFINER
SET search_path = pg_catalog, public, pg_temp
AS $review$
  SELECT m.mapping_ids,m.schedule_id,m.schedule_digest,m.schedule_ids
  FROM review_catalog_schedule_bundle_merge(
    retired,survivor,expected_mappings,expected_digest,reference,apply,false,false,true) m
$review$;
REVOKE ALL ON FUNCTION review_catalog_metadata_prediction_merge(uuid, uuid, uuid[], text, text, boolean) FROM PUBLIC;
