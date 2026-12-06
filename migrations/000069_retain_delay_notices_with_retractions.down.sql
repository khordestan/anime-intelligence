DO $rollback$
BEGIN
  LOCK TABLE anime IN ACCESS EXCLUSIVE MODE;
  LOCK TABLE anime_redirects IN ACCESS EXCLUSIVE MODE;
  IF EXISTS (
    SELECT 1 FROM anime_redirects r JOIN domain_events e ON e.id=ANY(r.retained_release_event_ids)
    WHERE r.includes_release_retraction AND e.event_type='EPISODE_DELAY_REPORTED'
  ) THEN
    RAISE EXCEPTION 'refusing to discard recorded delay notices retained with release retractions';
  END IF;
END
$rollback$;

CREATE OR REPLACE FUNCTION review_catalog_retracted_release_merge(
  retired uuid, survivor uuid, expected_mappings uuid[], expected_digest text, reference text, apply boolean, include_metadata boolean
) RETURNS TABLE(mapping_ids uuid[], schedule_ids uuid[], event_ids uuid[], schedule_digest text)
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog, public, pg_temp
SET row_security = off
SET lock_timeout = '3s'
SET TimeZone = 'UTC'
SET app.catalog_metadata_projection = '1'
AS $review$
DECLARE
  prior anime_redirects%ROWTYPE;
  original domain_events%ROWTYPE;
  receipt domain_events%ROWTYPE;
  latest airing_schedule%ROWTYPE;
  observation catalog_schedule_observations%ROWTYPE;
  metadata catalog_metadata%ROWTYPE;
  source_display jsonb;
  history_facts jsonb;
  mapping_facts jsonb;
  authority jsonb;
  reviewed_provider_key text;
  reviewed_source_id uuid;
  event_facts jsonb;
  reviewed_events uuid[] := ARRAY[]::uuid[];
  retraction_count integer := 0;
  track_history record;
  past_confirmation timestamptz;
BEGIN
  IF NOT has_column_privilege(session_user, 'public.anime_redirects', 'review_reference', 'SELECT') THEN
    RAISE EXCEPTION 'catalog merge reviewer required' USING ERRCODE='42501';
  END IF;
  IF retired IS NULL OR survivor IS NULL OR retired=survivor OR apply IS NULL OR include_metadata IS NULL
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
    IF include_metadata THEN
      LOCK TABLE catalog_metadata,catalog_base_metadata,catalog_field_choices IN SHARE ROW EXCLUSIVE MODE;
    END IF;
  END IF;

  SELECT r.* INTO prior FROM anime_redirects r WHERE r.retired_id=retired;
  IF FOUND THEN
    IF NOT prior.includes_release_retraction OR prior.transferred_schedule_metadata<>include_metadata OR (apply AND prior.schedule_digest<>expected_digest) THEN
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
  SELECT d.provider_key,d.id,jsonb_build_array(d.provider_key,d.policy_url) INTO reviewed_provider_key,reviewed_source_id,authority FROM data_sources d
  JOIN anime_external_ids i ON i.provider=d.provider_key AND i.anime_id=retired
  WHERE d.id=latest.source_id AND d.enabled AND btrim(COALESCE(d.policy_url,''))<>'';

  SELECT array_agg(s.id ORDER BY s.revision,s.id),jsonb_agg(to_jsonb(s) ORDER BY s.revision,s.id)
    INTO schedule_ids,history_facts
    FROM (SELECT * FROM airing_schedule WHERE anime_id=retired ORDER BY revision,id LIMIT 101) s;
  IF authority IS NULL OR cardinality(schedule_ids) NOT BETWEEN 2 AND 100
     OR EXISTS (SELECT 1 FROM airing_schedule WHERE anime_id=survivor)
     OR EXISTS (SELECT 1 FROM pg_constraint WHERE contype='f' AND confrelid='public.airing_schedule'::regclass) THEN
    RAISE EXCEPTION 'release merge requires compatible provider schedule histories';
  END IF;

  SELECT array_agg(e.id ORDER BY e.event_type<>'EPISODE_RELEASED',e.id),
         jsonb_agg(to_jsonb(e) ORDER BY e.event_type<>'EPISODE_RELEASED',e.id)
    INTO event_ids,event_facts
    FROM (SELECT * FROM domain_events WHERE aggregate_type='ANIME' AND aggregate_id=retired ORDER BY id LIMIT 101) e;
  IF event_ids IS NULL OR cardinality(event_ids) NOT BETWEEN 2 AND 100
     OR EXISTS (SELECT 1 FROM release_email_jobs WHERE event_id=ANY(event_ids))
     OR EXISTS (SELECT 1 FROM release_push_subscriptions WHERE event_id=ANY(event_ids))
     OR EXISTS (SELECT 1 FROM domain_events WHERE aggregate_type='ANIME' AND aggregate_id=survivor) THEN
    RAISE EXCEPTION 'retired title has indirect catalog dependencies';
  END IF;

  -- Each track has an independent revision chain and must reconcile its own
  -- published event before a corrected confirmation is carried over.
  FOR track_history IN
    SELECT episode_number,release_track,min(revision) AS first_revision,max(revision) AS last_revision,
      count(*) AS revision_count,
      min(revision) FILTER (WHERE actual_released_at IS NOT NULL) AS first_confirmation
    FROM airing_schedule WHERE id=ANY(schedule_ids) GROUP BY episode_number,release_track
  LOOP
    SELECT s.* INTO latest FROM airing_schedule s WHERE s.anime_id=retired
      AND (s.episode_number,s.release_track,s.revision)=
          (track_history.episode_number,track_history.release_track,track_history.last_revision);
    SELECT e.* INTO original FROM domain_events e WHERE e.id=ANY(event_ids)
      AND e.event_type='EPISODE_RELEASED' AND e.payload->'number'=to_jsonb(latest.episode_number)
      AND e.payload->>'track'=latest.release_track ORDER BY e.id LIMIT 1;
    past_confirmation := latest.actual_released_at;
    IF original.id IS NOT NULL THEN
      IF NOT published_schedule_event_matches(original,retired) THEN
        RAISE EXCEPTION 'release merge requires a matching original release';
      END IF;
      reviewed_events := array_append(reviewed_events,original.id);
      SELECT e.* INTO receipt FROM domain_events e WHERE e.id=ANY(event_ids)
        AND e.event_key='episode-retracted:'||original.id AND e.event_type='EPISODE_RELEASE_RETRACTED'
        AND e.payload->>'originalEventId'=original.id::text AND e.payload->>'revisionId'=latest.id::text
        AND e.payload->>'reviewDigest' ~ '^[0-9a-f]{64}$' AND e.occurred_at>=original.occurred_at
        AND e.payload->>'provider'=reviewed_provider_key;
      IF latest.actual_released_at IS DISTINCT FROM original.occurred_at THEN
        IF receipt.id IS NULL OR latest.actual_released_at IS NULL THEN
          RAISE EXCEPTION 'release merge requires a reviewed retraction and its latest revised confirmation';
        END IF;
        past_confirmation := original.occurred_at;
        reviewed_events := array_append(reviewed_events,receipt.id);
        retraction_count := retraction_count+1;
      END IF;
    END IF;
    IF track_history.first_revision<>1 OR track_history.last_revision<>track_history.revision_count
       OR EXISTS (
         SELECT 1 FROM airing_schedule s WHERE s.id=ANY(schedule_ids)
           AND (s.episode_number,s.release_track)=(latest.episode_number,latest.release_track) AND (
             s.source_id IS DISTINCT FROM reviewed_source_id
             OR (track_history.first_confirmation IS NULL OR s.revision<track_history.first_confirmation) AND (
               s.actual_released_at IS NOT NULL OR s.scheduled_at IS NULL OR s.schedule_status<>'SCHEDULED'
             )
             OR s.revision>=track_history.first_confirmation AND (
               s.schedule_status<>'RELEASED' OR s.actual_released_at IS DISTINCT FROM
                 CASE WHEN s.id=latest.id THEN latest.actual_released_at ELSE past_confirmation END
             )
           )
       ) THEN
      RAISE EXCEPTION 'release merge requires compatible provider schedule histories';
    END IF;
  END LOOP;
  -- Carry prior schedule notices only when their original event matches the reviewed history.
  SELECT reviewed_events || COALESCE(array_agg(e.id),ARRAY[]::uuid[]) INTO reviewed_events
  FROM domain_events e WHERE e.id=ANY(event_ids)
    AND e.event_type='SCHEDULE_CHANGED'
    AND published_schedule_event_matches(e,retired);

  SELECT s.* INTO latest FROM airing_schedule s WHERE s.id=schedule_ids[cardinality(schedule_ids)];
  IF retraction_count=0 OR NOT (event_ids <@ reviewed_events) THEN
    RAISE EXCEPTION 'release merge requires reviewed retractions and no unrelated published events';
  END IF;
  PERFORM assert_catalog_merge_dependencies_retaining_events(retired,include_metadata,false,true,event_ids);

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

  IF include_metadata THEN
    SELECT m.* INTO metadata FROM catalog_metadata m WHERE m.anime_id=retired;
    IF metadata.source_id IS DISTINCT FROM reviewed_source_id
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
         WHERE NOT (claim ? 'scheduledAt' OR claim ? 'releasedAt') OR NOT EXISTS (
           SELECT 1 FROM airing_schedule a
           WHERE a.id=ANY(schedule_ids) AND claim->'number'=to_jsonb(a.episode_number)
             AND claim->>'track'=a.release_track
             AND (NOT (claim ? 'scheduledAt') OR (claim->>'scheduledAt')::timestamptz=a.scheduled_at)
             AND (NOT (claim ? 'releasedAt') OR (claim->>'releasedAt')::timestamptz=a.actual_released_at)
         )
       ) THEN
      RAISE EXCEPTION 'prediction merge requires matching unprojected metadata from the schedule provider';
    END IF;
  END IF;

  schedule_digest := encode(sha256(convert_to((jsonb_build_array(
    retired,survivor,source_display,history_facts,authority,mapping_facts,
    event_facts,to_jsonb(observation)
  ) || CASE WHEN include_metadata THEN jsonb_build_array(to_jsonb(metadata)) ELSE '[]'::jsonb END)::text,'UTF8')),'hex');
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
    UPDATE anime_redirects SET transferred_schedule_id=latest.id,schedule_digest=expected_digest,
      transferred_schedule_history_ids=schedule_ids,transferred_confirmed_schedule=true,
      retained_release_event_id=event_ids[1],retained_release_event_ids=event_ids,includes_release_retraction=true,transferred_schedule_metadata=include_metadata
    WHERE retired_id=retired;
  END IF;
  RETURN NEXT;
END
$review$;
