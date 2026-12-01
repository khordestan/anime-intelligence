CREATE OR REPLACE FUNCTION published_schedule_event_matches(e domain_events, retired uuid)
RETURNS boolean LANGUAGE sql STABLE
SET search_path = pg_catalog, public, pg_temp
AS $match$
  SELECT CASE e.event_type
    WHEN 'EPISODE_RELEASED' THEN EXISTS (
      SELECT 1 FROM airing_schedule a
      WHERE a.anime_id=retired AND a.actual_released_at=e.occurred_at
        AND e.payload->'number'=to_jsonb(a.episode_number)
        AND e.payload->>'track'=a.release_track
        AND (e.payload->>'releasedAt')::timestamptz=a.actual_released_at
        AND e.event_key='episode:'||encode(sha256(convert_to(replace(
          jsonb_build_array('EPISODE_RELEASED',retired,a.episode_number,a.release_track)::text,', ',','),'UTF8')),'hex')
    )
    WHEN 'SCHEDULE_CHANGED' THEN EXISTS (
      SELECT 1 FROM airing_schedule a
      JOIN airing_schedule previous
        ON previous.anime_id=a.anime_id AND previous.episode_number=a.episode_number
        AND previous.release_track=a.release_track AND previous.revision=a.revision-1
      JOIN data_sources s ON s.id=a.source_id AND s.id=previous.source_id
      WHERE a.anime_id=retired AND a.actual_released_at IS NULL AND previous.actual_released_at IS NULL
        AND a.schedule_status='SCHEDULED' AND previous.schedule_status='SCHEDULED'
        AND a.scheduled_at<>previous.scheduled_at
        AND e.payload->'number'=to_jsonb(a.episode_number)
        AND e.payload->>'track'=a.release_track
        AND e.payload->'revision'=to_jsonb(a.revision)
        AND e.payload->>'provider'=s.provider_key
        AND (e.payload->>'previousSchedule')::timestamptz=previous.scheduled_at
        AND (e.payload->>'currentSchedule')::timestamptz=a.scheduled_at
        AND e.payload->>'direction'=CASE WHEN a.scheduled_at<previous.scheduled_at THEN 'EARLIER' ELSE 'LATER' END
        AND e.event_key=format('schedule:%s:%s:%s:%s',retired,a.episode_number,a.release_track,a.revision)
    )
    WHEN 'EPISODE_DELAY_REPORTED' THEN EXISTS (
      SELECT 1 FROM airing_schedule a
      JOIN data_sources s ON s.id=a.source_id
      JOIN airing_schedule confirmed
        ON confirmed.anime_id=a.anime_id AND confirmed.episode_number=a.episode_number
        AND confirmed.release_track=a.release_track AND confirmed.source_id=a.source_id
        AND confirmed.revision>a.revision AND confirmed.actual_released_at>=e.occurred_at
      CROSS JOIN LATERAL (
        SELECT format('[%s,%s,%s,%s,%s]',to_json(retired),to_json(s.provider_key),
          a.episode_number,to_json(a.release_track),to_json(e.payload->>'reference')) AS identity
      ) key_input
      WHERE a.anime_id=retired AND a.actual_released_at IS NULL AND a.schedule_status='SCHEDULED'
        AND e.payload->'number'=to_jsonb(a.episode_number)
        AND e.payload->>'track'=a.release_track AND e.payload->'revision'=to_jsonb(a.revision)
        AND e.payload->>'provider'=s.provider_key
        AND e.payload->>'reference' LIKE 'https://%'
        -- Go's JSON encoder escapes HTML and the two Unicode line separators.
        AND e.event_key='episode-delay:'||encode(sha256(convert_to(
          replace(replace(replace(replace(replace(key_input.identity,
            '&',chr(92)||'u0026'),'<',chr(92)||'u003c'),'>',chr(92)||'u003e'),
            chr(8232),chr(92)||'u2028'),chr(8233),chr(92)||'u2029'),'UTF8')),'hex')
    )
    ELSE false
  END
$match$;
