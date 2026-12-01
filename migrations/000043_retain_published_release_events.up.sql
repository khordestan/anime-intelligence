ALTER TABLE anime_redirects ADD COLUMN retained_release_event_ids uuid[]
  CHECK (retained_release_event_ids IS NULL OR (
    retained_release_event_id IS NOT NULL AND cardinality(retained_release_event_ids) BETWEEN 2 AND 100
    AND retained_release_event_ids[1]=retained_release_event_id
  ));

CREATE FUNCTION assert_catalog_merge_dependencies_retaining_events(retired uuid, transfer_metadata boolean, transfer_relation boolean, transfer_schedule boolean, retained_events uuid[])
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
    IF transfer_schedule AND checked_fk.schema_name='public'
       AND checked_fk.table_name='airing_schedule' AND checked_fk.column_name='anime_id' THEN
      CONTINUE;
    END IF;
    EXECUTE format('SELECT EXISTS (SELECT 1 FROM %I.%I WHERE %I=$1)',
      checked_fk.schema_name,checked_fk.table_name,checked_fk.column_name)
    INTO dependency_exists USING retired;
    IF dependency_exists THEN
      RAISE EXCEPTION 'retired title has dependent records';
    END IF;
  END LOOP;

  IF EXISTS (SELECT 1 FROM domain_events WHERE aggregate_type='ANIME' AND aggregate_id=retired
    AND NOT (id=ANY(COALESCE(retained_events,ARRAY[]::uuid[]))))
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

REVOKE ALL ON FUNCTION assert_catalog_merge_dependencies_retaining_events(uuid, boolean, boolean, boolean, uuid[]) FROM PUBLIC;

CREATE FUNCTION review_catalog_retire_title_retaining_events(
  retired uuid, survivor uuid, expected_mappings uuid[], reference text, apply boolean, retained_events uuid[]
) RETURNS uuid[] LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog, public, pg_temp
SET row_security = off
AS $review$
DECLARE
  existing anime_redirects%ROWTYPE;
  mappings uuid[];
  expected uuid[];
BEGIN
  IF NOT has_column_privilege(session_user, 'public.anime_redirects', 'review_reference', 'SELECT') THEN
    RAISE EXCEPTION 'catalog merge reviewer required' USING ERRCODE='42501';
  END IF;
  IF retired IS NULL OR survivor IS NULL OR retired=survivor OR apply IS NULL
     OR expected_mappings IS NULL OR cardinality(expected_mappings)>100
     OR reference IS NULL OR length(btrim(reference)) NOT BETWEEN 1 AND 512 THEN
    RAISE EXCEPTION 'invalid catalog merge review';
  END IF;
  SELECT ARRAY(SELECT id FROM unnest(expected_mappings) AS id ORDER BY id) INTO expected;
  PERFORM pg_advisory_xact_lock(742019684);
  IF apply THEN
    -- Fence new foreign-key references to either title while checking and moving.
    LOCK TABLE anime IN ACCESS EXCLUSIVE MODE;
  END IF;

  SELECT * INTO existing FROM anime_redirects WHERE retired_id=retired;
  IF FOUND THEN
    IF existing.anime_id<>survivor OR existing.review_reference<>btrim(reference)
       OR (apply AND existing.transferred_mapping_ids IS DISTINCT FROM expected) THEN
      RAISE EXCEPTION 'merge differs from recorded review';
    END IF;
    RETURN existing.transferred_mapping_ids;
  END IF;

  IF (SELECT count(*) FROM anime WHERE id IN (retired,survivor))<>2 THEN
    RAISE EXCEPTION 'merge requires two active canonical titles';
  END IF;

  PERFORM assert_catalog_merge_dependencies_retaining_events(retired, false, false, false, retained_events);

  IF EXISTS (SELECT 1 FROM anime_external_ids a JOIN anime_external_ids b USING(provider)
    WHERE a.anime_id=retired AND b.anime_id=survivor) THEN
    RAISE EXCEPTION 'provider identity slots overlap';
  END IF;
  SELECT COALESCE(array_agg(id ORDER BY id),ARRAY[]::uuid[]) INTO mappings
    FROM anime_external_ids WHERE anime_id=retired;
  IF cardinality(mappings)>100 THEN
    RAISE EXCEPTION 'too many provider mappings for placeholder merge';
  END IF;
  IF NOT apply THEN
    RETURN mappings;
  END IF;
  IF mappings IS DISTINCT FROM expected THEN
    RAISE EXCEPTION 'provider mappings changed since review';
  END IF;
  UPDATE anime_external_ids SET anime_id=survivor WHERE anime_id=retired;
  DELETE FROM anime WHERE id=retired;
  INSERT INTO anime_redirects(retired_id,anime_id,transferred_mapping_ids,review_reference)
    VALUES(retired,survivor,mappings,btrim(reference));
  RETURN mappings;
END
$review$;

REVOKE ALL ON FUNCTION review_catalog_retire_title_retaining_events(uuid, uuid, uuid[], text, boolean, uuid[]) FROM PUBLIC;

CREATE FUNCTION review_catalog_schedule_events_merge(
  retired uuid, survivor uuid, expected_mappings uuid[], expected_digest text, reference text, apply boolean, include_confirmed boolean, preserve_event boolean
) RETURNS TABLE(mapping_ids uuid[], schedule_id uuid, schedule_digest text, schedule_ids uuid[], event_id uuid, event_ids uuid[])
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog, public, pg_temp
SET row_security = off
SET lock_timeout = '3s'
SET TimeZone = 'UTC'
AS $review$
DECLARE
  prior anime_redirects%ROWTYPE;
  event_facts jsonb;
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
  IF retired IS NULL OR survivor IS NULL OR retired=survivor OR apply IS NULL OR include_confirmed IS NULL OR preserve_event IS NULL OR (preserve_event AND NOT include_confirmed)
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
    IF preserve_event THEN
      LOCK TABLE release_email_jobs,release_push_subscriptions IN EXCLUSIVE MODE;
    END IF;
  END IF;

  SELECT r.* INTO prior FROM anime_redirects r WHERE r.retired_id=retired;
  IF FOUND THEN
    IF prior.schedule_digest IS NULL OR prior.transferred_confirmed_schedule<>include_confirmed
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
           e.event_type<>'EPISODE_RELEASED' OR NOT EXISTS (
             SELECT 1 FROM airing_schedule a
             WHERE a.anime_id=retired AND a.actual_released_at=e.occurred_at
               AND e.payload->'number'=to_jsonb(a.episode_number)
               AND e.payload->>'track'=a.release_track
               AND (e.payload->>'releasedAt')::timestamptz=a.actual_released_at
               AND e.event_key='episode:'||encode(sha256(convert_to(replace(
                 jsonb_build_array('EPISODE_RELEASED',retired,a.episode_number,a.release_track)::text,', ',','),'UTF8')),'hex')
           )
         )
       ) THEN
      RAISE EXCEPTION 'published events must match their schedules and have no queued delivery';
    END IF;
    event_id := event_ids[1];
    IF cardinality(event_ids)=1 THEN
      event_facts := event_facts->0;
    END IF;
  END IF;
  PERFORM assert_catalog_merge_dependencies_retaining_events(retired, false, false, true, event_ids);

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

  schedule_id := prediction.id;
  schedule_digest := encode(sha256(convert_to((jsonb_build_array(
    retired,survivor,source_display,CASE WHEN cardinality(schedule_ids)=1 THEN to_jsonb(prediction) ELSE revision_facts END,provider_authority,mapping_facts)
    || CASE WHEN preserve_event THEN jsonb_build_array(event_facts) ELSE '[]'::jsonb END)::text,'UTF8')),'hex');
  IF apply THEN
    IF schedule_digest<>expected_digest THEN
      RAISE EXCEPTION 'prediction changed since review';
    END IF;
    UPDATE airing_schedule SET anime_id=survivor WHERE id=ANY(schedule_ids);
    mapping_ids := review_catalog_retire_title_retaining_events(retired,survivor,expected_mappings,reference,true,event_ids);
    UPDATE anime_redirects SET transferred_schedule_id=schedule_id,schedule_digest=expected_digest,
      transferred_schedule_history_ids=CASE WHEN cardinality(schedule_ids)>1 THEN schedule_ids END,
      transferred_confirmed_schedule=include_confirmed,retained_release_event_id=event_id,
      retained_release_event_ids=CASE WHEN cardinality(event_ids)>1 THEN event_ids END
      WHERE retired_id=retired;
  END IF;
  RETURN NEXT;
END
$review$;

REVOKE ALL ON FUNCTION review_catalog_schedule_events_merge(uuid, uuid, uuid[], text, text, boolean, boolean, boolean) FROM PUBLIC;

CREATE OR REPLACE FUNCTION review_catalog_schedule_event_merge(
  retired uuid, survivor uuid, expected_mappings uuid[], expected_digest text, reference text, apply boolean,
  include_confirmed boolean, preserve_event boolean
) RETURNS TABLE(mapping_ids uuid[], schedule_id uuid, schedule_digest text, schedule_ids uuid[], event_id uuid)
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog, public, pg_temp
AS $review$
DECLARE
  history_event_ids uuid[];
BEGIN
  SELECT m.mapping_ids,m.schedule_id,m.schedule_digest,m.schedule_ids,m.event_id,m.event_ids
    INTO STRICT mapping_ids,schedule_id,schedule_digest,schedule_ids,event_id,history_event_ids
  FROM review_catalog_schedule_events_merge(retired,survivor,expected_mappings,expected_digest,reference,apply,include_confirmed,preserve_event) m;
  IF cardinality(history_event_ids)>1 THEN
    RAISE EXCEPTION 'multiple events require a history-aware reviewer';
  END IF;
  RETURN NEXT;
END
$review$;
