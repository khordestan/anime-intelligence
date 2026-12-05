CREATE FUNCTION review_episode_release_retraction(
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

  SELECT e.* INTO original FROM domain_events e JOIN anime a ON a.id=e.aggregate_id
  WHERE e.id=original_id AND e.aggregate_type='ANIME' AND e.event_type='EPISODE_RELEASED';
  IF NOT FOUND THEN
    RAISE EXCEPTION 'review requires a published episode on an active title';
  END IF;
  SELECT s.* INTO revised FROM airing_schedule s WHERE s.id=revision_id AND s.anime_id=original.aggregate_id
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
  IF NOT FOUND OR NOT published_schedule_event_matches(original,original.aggregate_id) THEN
    RAISE EXCEPTION 'review requires approved provider attribution and a matching original release';
  END IF;
  IF EXISTS (SELECT 1 FROM release_email_jobs WHERE event_id=original_id)
     OR EXISTS (SELECT 1 FROM release_push_subscriptions WHERE event_id=original_id) THEN
    RAISE EXCEPTION 'release has pending delivery';
  END IF;
  review_digest := encode(sha256(convert_to(jsonb_build_array(
    to_jsonb(original),to_jsonb(revised),provider.provider_key,provider.policy_url,btrim(reference)
  )::text,'UTF8')),'hex');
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

-- Fence older workers that still consider the original event eligible.
CREATE FUNCTION suppress_retracted_episode_delivery() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog, public, pg_temp
AS $guard$
BEGIN
  IF NEW.event_id IS NOT NULL AND EXISTS (
    SELECT 1 FROM domain_events e WHERE e.event_key='episode-retracted:'||NEW.event_id
      AND e.event_type='EPISODE_RELEASE_RETRACTED'
  ) THEN
    RETURN NULL;
  END IF;
  RETURN NEW;
END
$guard$;
REVOKE ALL ON FUNCTION suppress_retracted_episode_delivery() FROM PUBLIC;

CREATE TRIGGER suppress_retracted_episode_notification
  BEFORE INSERT ON notifications FOR EACH ROW EXECUTE FUNCTION suppress_retracted_episode_delivery();
CREATE TRIGGER suppress_retracted_episode_email
  BEFORE INSERT OR UPDATE OF event_id ON release_email_jobs FOR EACH ROW EXECUTE FUNCTION suppress_retracted_episode_delivery();
CREATE TRIGGER suppress_retracted_episode_push
  BEFORE INSERT OR UPDATE OF event_id ON release_push_subscriptions FOR EACH ROW EXECUTE FUNCTION suppress_retracted_episode_delivery();
