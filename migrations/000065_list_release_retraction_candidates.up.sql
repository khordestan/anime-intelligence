CREATE FUNCTION list_episode_release_retraction_candidates(title_id uuid, after_event uuid)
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
  WITH latest AS (
    SELECT DISTINCT ON (s.episode_number,s.release_track) s.*
    FROM airing_schedule s WHERE s.anime_id=title_id
    ORDER BY s.episode_number,s.release_track,s.revision DESC
  )
  SELECT e.id,s.id,s.episode_number,s.release_track,e.occurred_at,s.actual_released_at,d.provider_key,
    EXISTS (SELECT 1 FROM release_email_jobs q WHERE q.event_id=e.id)
      OR EXISTS (SELECT 1 FROM release_push_subscriptions q WHERE q.event_id=e.id)
  FROM domain_events e
  JOIN latest s ON e.payload->'number'=to_jsonb(s.episode_number) AND e.payload->>'track'=s.release_track
  JOIN data_sources d ON d.id=s.source_id AND d.enabled AND btrim(COALESCE(d.policy_url,''))<>''
  JOIN anime_external_ids i ON i.provider=d.provider_key AND i.anime_id=title_id
  WHERE e.aggregate_type='ANIME' AND e.aggregate_id=title_id AND e.event_type='EPISODE_RELEASED'
    AND (after_event IS NULL OR e.id>after_event)
    AND s.actual_released_at IS DISTINCT FROM e.occurred_at
    AND EXISTS (
      SELECT 1 FROM airing_schedule h WHERE (h.anime_id,h.episode_number,h.release_track)=
        (s.anime_id,s.episode_number,s.release_track)
        AND h.source_id=s.source_id AND h.actual_released_at=e.occurred_at AND h.revision<s.revision
    )
    AND NOT EXISTS (SELECT 1 FROM domain_events r WHERE r.event_key='episode-retracted:'||e.id)
    AND published_schedule_event_matches(e,title_id)
  ORDER BY e.id
  LIMIT 101;
END
$review$;

REVOKE ALL ON FUNCTION list_episode_release_retraction_candidates(uuid, uuid) FROM PUBLIC;
