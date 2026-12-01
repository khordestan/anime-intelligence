DO $rollback$
BEGIN
  LOCK TABLE anime IN ACCESS EXCLUSIVE MODE;
  LOCK TABLE anime_redirects IN ACCESS EXCLUSIVE MODE;
  IF EXISTS (SELECT 1 FROM anime_redirects WHERE schedule_digest IS NOT NULL) THEN
    RAISE EXCEPTION 'refusing to drop reviewed prediction merge evidence';
  END IF;
END
$rollback$;

DROP FUNCTION review_catalog_prediction_merge(uuid, uuid, uuid[], text, text, boolean);
ALTER TABLE anime_redirects DROP COLUMN transferred_schedule_id,DROP COLUMN schedule_digest;

CREATE OR REPLACE FUNCTION assert_catalog_merge_dependencies(retired uuid, transfer_metadata boolean, transfer_relation boolean)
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

DROP FUNCTION assert_catalog_merge_dependencies(uuid, boolean, boolean, boolean);
