-- A receipt describes a completed review, not the current redirect destination.
-- There are deliberately no foreign keys back to live, mutable catalog rows.
CREATE TABLE public.catalog_style_merge_receipts (
  retired_id uuid PRIMARY KEY,
  survivor_id uuid NOT NULL CHECK (survivor_id <> retired_id),
  mapping_ids uuid[] NOT NULL CHECK (cardinality(mapping_ids) <= 100),
  observation_ids uuid[] NOT NULL CHECK (cardinality(observation_ids) BETWEEN 1 AND 100),
  style_digest text NOT NULL CHECK (style_digest ~ '^style-history-v1:[0-9a-f]{64}$'),
  review_reference text NOT NULL CHECK (length(review_reference) BETWEEN 1 AND 512),
  reviewed_at timestamptz NOT NULL
);
REVOKE ALL ON public.catalog_style_merge_receipts FROM PUBLIC;

CREATE FUNCTION public.apply_catalog_curated_style_merge(
  retired uuid, survivor uuid, expected_mappings uuid[], expected_style_digest text, reference text
) RETURNS uuid[]
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog, public, pg_temp
SET row_security = off
SET lock_timeout = '3s'
AS $review$
DECLARE
  prior catalog_style_merge_receipts%ROWTYPE;
  mappings uuid[];
  observations uuid[];
  reviewed_at timestamptz;
  original_rows jsonb;
  moved_rows jsonb;
BEGIN
  IF NOT has_column_privilege(session_user, 'public.anime_redirects', 'review_reference', 'SELECT') THEN
    RAISE EXCEPTION 'catalog merge reviewer required' USING ERRCODE='42501';
  END IF;
  -- The function must take a fresh snapshot after waiting on catalog writers.
  IF current_setting('transaction_isolation') <> 'read committed'
     OR retired IS NULL OR survivor IS NULL OR retired = survivor
     OR expected_mappings IS NULL OR cardinality(expected_mappings) > 100
     OR array_position(expected_mappings,NULL) IS NOT NULL
     OR expected_style_digest IS NULL OR expected_style_digest !~ '^style-history-v1:[0-9a-f]{64}$'
     OR reference IS NULL OR length(btrim(reference)) NOT BETWEEN 1 AND 512 THEN
    RAISE EXCEPTION 'invalid curated style merge review';
  END IF;
  SELECT ARRAY(SELECT id FROM unnest(expected_mappings) id ORDER BY id) INTO mappings;
  PERFORM pg_advisory_xact_lock(742019684);
  SELECT r.* INTO prior FROM public.catalog_style_merge_receipts r WHERE r.retired_id=retired;
  IF FOUND THEN
    IF prior.survivor_id <> survivor OR prior.mapping_ids IS DISTINCT FROM mappings
       OR prior.style_digest <> expected_style_digest OR prior.review_reference <> btrim(reference) THEN
      RAISE EXCEPTION 'merge differs from recorded style review';
    END IF;
    RETURN prior.observation_ids;
  END IF;

  -- Fence normal and manual change to the fingerprint and new title FK rows.
  LOCK TABLE public.anime IN ACCESS EXCLUSIVE MODE;
  LOCK TABLE public.anime_external_ids,public.anime_feature_observations,public.anime_redirects IN SHARE ROW EXCLUSIVE MODE;
  LOCK TABLE public.anime_features,public.domain_events,public.data_sources,public.source_records,
    public.catalog_fetch_jobs,public.catalog_base_metadata IN SHARE MODE;
  IF NOT EXISTS (
    SELECT 1 FROM public.anime a JOIN public.anime b ON b.id=survivor WHERE a.id=retired
      AND (to_jsonb(a)-ARRAY['id','created_at','updated_at'])
          IS NOT DISTINCT FROM (to_jsonb(b)-ARRAY['id','created_at','updated_at'])
  ) OR EXISTS (SELECT 1 FROM public.anime_redirects WHERE retired_id IN(retired,survivor))
    OR EXISTS (SELECT 1 FROM pg_constraint WHERE contype='f'
      AND confrelid='public.anime_feature_observations'::regclass)
    OR EXISTS (SELECT 1 FROM pg_trigger WHERE NOT tgisinternal
      AND tgrelid='public.anime_feature_observations'::regclass) THEN
    RAISE EXCEPTION 'style merge requires two matching active titles and supported dependencies';
  END IF;

  reviewed_at := clock_timestamp();
  IF public.catalog_style_history_fingerprint(retired,survivor,reviewed_at) IS DISTINCT FROM expected_style_digest THEN
    RAISE EXCEPTION 'style histories changed since review';
  END IF;
  IF EXISTS (
    SELECT 1 FROM public.anime_feature_observations o JOIN public.anime_features f ON f.id=o.feature_id
    WHERE o.anime_id=retired AND (
      (f.active AND NOT f.spoiler_sensitive AND o.source_kind='CURATED' AND o.scope='SERIES' AND o.spoiler_level='NONE'
        AND o.source_id IS NULL AND o.model_version IS NULL AND isfinite(o.observed_at)
        AND o.observed_at<=reviewed_at AND o.confidence>0
        AND o.evidence=jsonb_build_object('reference',o.evidence->>'reference')
        AND jsonb_typeof(o.evidence->'reference')='string' AND length(o.evidence->>'reference')<=2048
        AND (o.evidence->>'reference') ~ '^https://[^/?#@[:space:]]+(/[^?#[:space:]]*)?$') IS NOT TRUE
      OR EXISTS (SELECT 1 FROM public.anime_feature_observations t WHERE t.anime_id=survivor AND t.feature_id=o.feature_id)
    )
  ) THEN
    RAISE EXCEPTION 'style merge requires compatible manual public evidence without overlapping target history';
  END IF;
  SELECT array_agg(o.id ORDER BY o.id),jsonb_agg(to_jsonb(o)-'anime_id' ORDER BY o.id)
    INTO observations,original_rows
    FROM (SELECT * FROM public.anime_feature_observations WHERE anime_id=retired ORDER BY id LIMIT 101) o;
  IF observations IS NULL OR cardinality(observations)>100 THEN
    RAISE EXCEPTION 'style merge requires between 1 and 100 observations';
  END IF;

  UPDATE public.anime_feature_observations o SET anime_id=survivor WHERE o.anime_id=retired AND o.id=ANY(observations);
  SELECT jsonb_agg(to_jsonb(o)-'anime_id' ORDER BY o.id) INTO moved_rows
    FROM public.anime_feature_observations o WHERE o.anime_id=survivor AND o.id=ANY(observations);
  IF moved_rows IS DISTINCT FROM original_rows THEN
    RAISE EXCEPTION 'style history did not move intact';
  END IF;

  -- The original operation checks every other known or unknown title
  -- dependency and validates the expected canonical mappings. If it rejects,
  -- PostgreSQL rolls back the style update and any receipt in this statement.
  PERFORM public.review_catalog_placeholder_merge(retired,survivor,mappings,reference,true);
  INSERT INTO public.catalog_style_merge_receipts VALUES
    (retired,survivor,mappings,observations,expected_style_digest,btrim(reference),reviewed_at);
  RETURN observations;
END
$review$;
REVOKE ALL ON FUNCTION public.apply_catalog_curated_style_merge(uuid,uuid,uuid[],text,text) FROM PUBLIC;
