CREATE FUNCTION retained_episode_release_matches(e domain_events, s airing_schedule, r anime_redirects)
RETURNS boolean LANGUAGE sql STABLE
SET search_path = pg_catalog, public, pg_temp
AS $match$
  SELECT COALESCE(
    r.retired_id=e.aggregate_id AND r.anime_id=s.anime_id
    AND e.id=ANY(COALESCE(r.retained_release_event_ids,ARRAY[r.retained_release_event_id]))
    AND e.event_key='episode:'||encode(sha256(convert_to(replace(
      jsonb_build_array('EPISODE_RELEASED',e.aggregate_id,s.episode_number,s.release_track)::text,', ',','),'UTF8')),'hex')
    AND (e.payload->>'releasedAt')::timestamptz=e.occurred_at
    AND EXISTS (
      SELECT 1 FROM airing_schedule h WHERE (h.anime_id,h.episode_number,h.release_track)=
        (s.anime_id,s.episode_number,s.release_track)
        AND h.id=ANY(COALESCE(r.transferred_schedule_history_ids,ARRAY[r.transferred_schedule_id]))
        AND h.source_id=s.source_id AND h.actual_released_at=e.occurred_at AND h.revision<s.revision
    ), false)
$match$;

REVOKE ALL ON FUNCTION retained_episode_release_matches(domain_events, airing_schedule, anime_redirects) FROM PUBLIC;

CREATE OR REPLACE FUNCTION review_episode_release_retraction(
  original_id uuid, revision_id uuid, reference text, expected_digest text, apply boolean
) RETURNS TABLE(review_digest text, retraction_id uuid)
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog, public, pg_temp
SET row_security = off
SET lock_timeout = '3s'
SET TimeZone = 'UTC'
AS $review$
DECLARE
  original domain_events%ROWTYPE;
  prior domain_events%ROWTYPE;
  revised airing_schedule%ROWTYPE;
  provider data_sources%ROWTYPE;
  redirect anime_redirects%ROWTYPE;
  title uuid;
  key text := 'episode-retracted:'||original_id;
BEGIN
  IF NOT has_column_privilege(session_user, 'public.anime_redirects', 'review_reference', 'SELECT') THEN
    RAISE EXCEPTION 'catalog merge reviewer required' USING ERRCODE='42501';
  END IF;
  IF original_id IS NULL OR revision_id IS NULL OR apply IS NULL OR reference IS NULL
     OR btrim(reference) !~ '^https://[^[:space:]?#]+[^[:space:]]*$' OR length(reference)>512
     OR (apply AND (expected_digest IS NULL OR expected_digest !~ '^[0-9a-f]{64}$')) THEN
    RAISE EXCEPTION 'invalid release retraction review';
  END IF;

  PERFORM pg_advisory_xact_lock(742019684);
  IF apply THEN
    LOCK TABLE release_email_jobs,release_push_subscriptions,notifications IN SHARE ROW EXCLUSIVE MODE;
  END IF;
  SELECT e.* INTO prior FROM domain_events e WHERE e.event_key=key;
  IF FOUND THEN
    IF prior.event_type<>'EPISODE_RELEASE_RETRACTED'
       OR prior.payload->>'revisionId' IS DISTINCT FROM revision_id::text
       OR prior.payload->>'reference' IS DISTINCT FROM btrim(reference)
       OR (apply AND prior.payload->>'reviewDigest' IS DISTINCT FROM expected_digest) THEN
      RAISE EXCEPTION 'request differs from recorded release retraction';
    END IF;
    review_digest := prior.payload->>'reviewDigest';
    retraction_id := prior.id;
    RETURN NEXT;
    RETURN;
  END IF;

  SELECT e.* INTO original FROM domain_events e
  WHERE e.id=original_id AND e.aggregate_type='ANIME' AND e.event_type='EPISODE_RELEASED';
  SELECT d.* INTO redirect FROM anime_redirects d WHERE d.retired_id=original.aggregate_id;
  title := COALESCE(redirect.anime_id,original.aggregate_id);
  IF NOT EXISTS (SELECT 1 FROM anime WHERE id=title) THEN
    RAISE EXCEPTION 'review requires a published episode on an active title';
  END IF;
  SELECT s.* INTO revised FROM airing_schedule s WHERE s.id=revision_id AND s.anime_id=title
    AND original.payload->'number'=to_jsonb(s.episode_number) AND original.payload->>'track'=s.release_track;
  IF NOT FOUND OR revised.actual_released_at IS NOT DISTINCT FROM original.occurred_at
     OR EXISTS (
       SELECT 1 FROM airing_schedule s WHERE (s.anime_id,s.episode_number,s.release_track)=
         (revised.anime_id,revised.episode_number,revised.release_track) AND s.revision>revised.revision
     )
     OR NOT EXISTS (
       SELECT 1 FROM airing_schedule s WHERE (s.anime_id,s.episode_number,s.release_track)=
         (revised.anime_id,revised.episode_number,revised.release_track)
         AND s.source_id=revised.source_id AND s.actual_released_at=original.occurred_at
         AND s.revision<revised.revision
     ) THEN
    RAISE EXCEPTION 'review requires the latest conflicting revision from the original provider';
  END IF;

  SELECT d.* INTO provider FROM data_sources d JOIN anime_external_ids i ON i.provider=d.provider_key
  WHERE d.id=revised.source_id AND d.enabled AND btrim(COALESCE(d.policy_url,''))<>''
    AND i.anime_id=revised.anime_id;
  IF NOT FOUND OR NOT (CASE WHEN redirect.retired_id IS NULL
       THEN published_schedule_event_matches(original,title)
       ELSE retained_episode_release_matches(original,revised,redirect)
     END) THEN
    RAISE EXCEPTION 'review requires approved provider attribution and a matching original release';
  END IF;
  IF EXISTS (SELECT 1 FROM release_email_jobs WHERE event_id=original_id)
     OR EXISTS (SELECT 1 FROM release_push_subscriptions WHERE event_id=original_id) THEN
    RAISE EXCEPTION 'release has pending delivery';
  END IF;
  review_digest := encode(sha256(convert_to((jsonb_build_array(
    to_jsonb(original),to_jsonb(revised),provider.provider_key,provider.policy_url,btrim(reference)
  ) || CASE WHEN redirect.retired_id IS NULL THEN '[]'::jsonb
            ELSE jsonb_build_array(to_jsonb(redirect)) END)::text,'UTF8')),'hex');
  IF apply THEN
    IF review_digest<>expected_digest THEN
      RAISE EXCEPTION 'release retraction changed since review';
    END IF;
    INSERT INTO domain_events(event_key,event_type,aggregate_type,aggregate_id,payload)
    VALUES(key,'EPISODE_RELEASE_RETRACTED','ANIME',original.aggregate_id,jsonb_build_object(
      'originalEventId',original_id,'revisionId',revision_id,'provider',provider.provider_key,
      'reference',btrim(reference),'reviewDigest',review_digest))
    RETURNING id INTO retraction_id;
  END IF;
  RETURN NEXT;
END
$review$;

REVOKE ALL ON FUNCTION review_episode_release_retraction(uuid, uuid, text, text, boolean) FROM PUBLIC;

CREATE OR REPLACE FUNCTION list_episode_release_retraction_candidates(title_id uuid, after_event uuid)
RETURNS TABLE(event_id uuid, revision_id uuid, episode_number integer, release_track text,
  published_at timestamptz, revised_release_at timestamptz, provider text, pending_delivery boolean)
LANGUAGE plpgsql STABLE SECURITY DEFINER
SET search_path = pg_catalog, public, pg_temp
SET row_security = off
AS $review$
BEGIN
  IF NOT has_column_privilege(session_user, 'public.anime_redirects', 'review_reference', 'SELECT') THEN
    RAISE EXCEPTION 'catalog merge reviewer required' USING ERRCODE='42501';
  END IF;
  IF title_id IS NULL OR NOT EXISTS (SELECT 1 FROM anime WHERE id=title_id) THEN
    RAISE EXCEPTION 'retraction candidates require an active title';
  END IF;

  RETURN QUERY
  WITH event_titles AS (
    SELECT title_id AS id
    UNION ALL
    SELECT d.retired_id FROM anime_redirects d WHERE d.anime_id=title_id
      AND d.retained_release_event_id IS NOT NULL
  ), latest AS (
    SELECT DISTINCT ON (s.episode_number,s.release_track) s.*
    FROM airing_schedule s WHERE s.anime_id=title_id
    ORDER BY s.episode_number,s.release_track,s.revision DESC
  )
  SELECT e.id,s.id,s.episode_number,s.release_track,e.occurred_at,s.actual_released_at,d.provider_key,
    EXISTS (SELECT 1 FROM release_email_jobs q WHERE q.event_id=e.id)
      OR EXISTS (SELECT 1 FROM release_push_subscriptions q WHERE q.event_id=e.id)
  FROM event_titles t JOIN domain_events e ON e.aggregate_id=t.id
  LEFT JOIN anime_redirects r ON r.retired_id=e.aggregate_id AND r.anime_id=title_id
  JOIN latest s ON e.payload->'number'=to_jsonb(s.episode_number) AND e.payload->>'track'=s.release_track
  JOIN data_sources d ON d.id=s.source_id AND d.enabled AND btrim(COALESCE(d.policy_url,''))<>''
  JOIN anime_external_ids i ON i.provider=d.provider_key AND i.anime_id=title_id
  WHERE e.aggregate_type='ANIME' AND e.event_type='EPISODE_RELEASED'
    AND (after_event IS NULL OR e.id>after_event)
    AND s.actual_released_at IS DISTINCT FROM e.occurred_at
    AND EXISTS (
      SELECT 1 FROM airing_schedule h WHERE (h.anime_id,h.episode_number,h.release_track)=
        (s.anime_id,s.episode_number,s.release_track)
        AND h.source_id=s.source_id AND h.actual_released_at=e.occurred_at AND h.revision<s.revision
    )
    AND NOT EXISTS (SELECT 1 FROM domain_events r WHERE r.event_key='episode-retracted:'||e.id)
    AND CASE WHEN e.aggregate_id=title_id THEN published_schedule_event_matches(e,title_id)
             ELSE retained_episode_release_matches(e,s,r) END
  ORDER BY e.id
  LIMIT 101;
END
$review$;

REVOKE ALL ON FUNCTION list_episode_release_retraction_candidates(uuid, uuid) FROM PUBLIC;
