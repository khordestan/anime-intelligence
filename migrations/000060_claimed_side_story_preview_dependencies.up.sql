CREATE FUNCTION review_catalog_claimed_side_story_merge(
  retired uuid, survivor uuid, expected_mappings uuid[], expected_digest text, reference text, apply boolean, mode text
) RETURNS TABLE(mapping_ids uuid[], relation_ids uuid[], relation_digest text)
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog, public, pg_temp
SET row_security = off
SET lock_timeout = '3s'
AS $review$
DECLARE
  checked_fk record;
  dependency_exists boolean;
BEGIN
  IF NOT has_column_privilege(session_user, 'public.anime_redirects', 'review_reference', 'SELECT') THEN
    RAISE EXCEPTION 'catalog merge reviewer required' USING ERRCODE='42501';
  END IF;
  IF retired IS NULL OR survivor IS NULL OR retired=survivor OR apply IS NULL
     OR mode IS NULL OR mode NOT IN ('incoming','metadata-incoming','bidirectional') THEN
    RAISE EXCEPTION 'invalid reviewed side story merge';
  END IF;

  -- Hold the same catalog lock as the delegated review so its digest and
  -- dependency checks describe one review. Apply already rechecks dependencies.
  IF NOT apply THEN
    PERFORM pg_advisory_xact_lock(742019684);
    LOCK TABLE anime IN SHARE MODE;
    IF NOT EXISTS (SELECT 1 FROM anime_redirects WHERE retired_id=retired) THEN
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
        IF mode<>'incoming' AND checked_fk.schema_name='public'
           AND checked_fk.table_name IN ('catalog_metadata','catalog_base_metadata')
           AND checked_fk.column_name='anime_id' THEN
          CONTINUE;
        END IF;
        IF checked_fk.schema_name='public'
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

      IF EXISTS (SELECT 1 FROM domain_events WHERE aggregate_type='ANIME' AND aggregate_id=retired) THEN
        RAISE EXCEPTION 'retired title has indirect catalog dependencies';
      END IF;
    END IF;
  END IF;

  CASE mode
    WHEN 'incoming' THEN
      RETURN QUERY SELECT * FROM review_catalog_incoming_side_stories_merge(
        retired,survivor,expected_mappings,expected_digest,reference,apply);
    WHEN 'metadata-incoming' THEN
      RETURN QUERY SELECT * FROM review_catalog_metadata_incoming_side_stories_merge(
        retired,survivor,expected_mappings,expected_digest,reference,apply);
    WHEN 'bidirectional' THEN
      RETURN QUERY SELECT * FROM review_catalog_bidirectional_side_stories_merge(
        retired,survivor,expected_mappings,expected_digest,reference,apply);
  END CASE;
END
$review$;

REVOKE ALL ON FUNCTION review_catalog_claimed_side_story_merge(uuid, uuid, uuid[], text, text, boolean, text) FROM PUBLIC;
