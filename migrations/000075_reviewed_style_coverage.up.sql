-- Only aggregate counts can be selected. The diagnostic role never needs
-- direct SELECT on evidence rows or access to account data.
CREATE VIEW public.catalog_reviewed_style_coverage AS
WITH latest AS (
  SELECT DISTINCT ON (o.anime_id,o.feature_id) o.anime_id,o.feature_id,o.value
  FROM public.anime_feature_observations o JOIN public.anime_features f ON f.id=o.feature_id
  WHERE f.active AND NOT f.spoiler_sensitive AND o.source_kind='CURATED'
    AND o.scope='SERIES' AND o.spoiler_level='NONE' AND o.observed_at<=now() AND o.confidence>0
    AND jsonb_typeof(o.evidence->'reference')='string'
    AND length(btrim(o.evidence->>'reference')) BETWEEN 1 AND 2048
  ORDER BY o.anime_id,o.feature_id,o.observed_at DESC,o.id DESC
), reviewed AS (
  SELECT anime_id,bool_or(value>0) AS has_positive FROM latest GROUP BY anime_id
), counts AS (
  SELECT count(*) FILTER (WHERE has_positive) AS positives,
    count(*) FILTER (WHERE NOT has_positive) AS withdrawals,
    count(*) AS reviewed_titles
  FROM reviewed
)
SELECT transaction_timestamp() AS observed_at,total.titles,
  c.positives AS titles_with_positive,c.withdrawals AS titles_with_withdrawals_only,
  total.titles-c.reviewed_titles AS titles_without_eligible_review
FROM counts c CROSS JOIN (SELECT count(*) AS titles FROM public.anime) total;
REVOKE ALL ON public.catalog_reviewed_style_coverage FROM PUBLIC;
