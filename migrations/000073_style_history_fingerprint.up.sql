-- Private calculation only. Future write reviews must choose their cutoff
-- after acquiring catalog locks; this function acquires no locks itself.
CREATE FUNCTION public.catalog_style_history_fingerprint(uuid, uuid, timestamptz)
RETURNS text
LANGUAGE plpgsql STABLE STRICT SECURITY INVOKER
SET search_path = pg_catalog, public, pg_temp
SET row_security = off
AS $fingerprint$
DECLARE
  input_bytes bytea;
  leaf_count integer;
  title_count integer;
BEGIN
  IF $1 = $2 OR NOT isfinite($3) THEN
    RAISE EXCEPTION 'invalid style history review scope';
  END IF;

  WITH leaves(kind,id,payload) AS (
    SELECT 1,a.id,jsonb_build_array('title',a.id,a.canonical_title,a.native_title,a.media_type,a.release_year,
      a.season_name,a.status,a.episode_count,a.synopsis,a.cover_image_url)
    FROM public.anime a WHERE a.id IN ($1,$2)
    UNION ALL
    SELECT 2,x.id,jsonb_build_array('mapping',x.id,x.anime_id,x.provider,x.external_id,x.external_url,x.date_binding)
    FROM public.anime_external_ids x WHERE x.anime_id IN ($1,$2)
    UNION ALL
    SELECT 3,f.id,jsonb_build_array('feature',f.id,f.feature_key,f.display_name,f.category,f.description,f.active,f.spoiler_sensitive)
    FROM public.anime_features f WHERE EXISTS (
      SELECT 1 FROM public.anime_feature_observations o WHERE o.feature_id=f.id AND o.anime_id IN ($1,$2)
    )
    UNION ALL
    SELECT 4,o.id,jsonb_build_array('observation',o.id,o.anime_id,o.feature_id,o.value,o.confidence,o.source_kind,
      o.source_id,o.evidence,o.scope,o.spoiler_level,encode(timestamptz_send(o.observed_at),'hex'),o.model_version,
      (f.active AND NOT f.spoiler_sensitive AND o.source_kind='CURATED'
        AND o.scope='SERIES' AND o.spoiler_level='NONE' AND o.observed_at<=$3 AND o.confidence>0
        AND jsonb_typeof(o.evidence->'reference')='string'
        AND length(btrim(o.evidence->>'reference')) BETWEEN 1 AND 2048) IS TRUE)
    FROM public.anime_feature_observations o JOIN public.anime_features f ON f.id=o.feature_id
    WHERE o.anime_id IN ($1,$2)
  ), bounded AS (
    SELECT * FROM leaves ORDER BY kind,id LIMIT 513
  )
  SELECT count(*)::integer,count(*) FILTER (WHERE kind=1)::integer,
    string_agg(sha256(convert_to(payload::text,'UTF8')),decode('','hex') ORDER BY kind,id)
  INTO leaf_count,title_count,input_bytes FROM bounded;

  IF title_count <> 2 OR leaf_count > 512 THEN
    RAISE EXCEPTION 'unsupported style history review scope';
  END IF;

  RETURN 'style-history-v1:' || encode(sha256(convert_to('style-history-v1','UTF8') ||
    uuid_send($1) || uuid_send($2) || input_bytes),'hex');
END
$fingerprint$;

REVOKE ALL ON FUNCTION public.catalog_style_history_fingerprint(uuid,uuid,timestamptz) FROM PUBLIC;
