package curation

// EligibleObservationSQL selects observations used by the public style readers.
// The query must alias anime_features as f and anime_feature_observations as o.
const EligibleObservationSQL = `f.active AND NOT f.spoiler_sensitive AND o.source_kind='CURATED'
	AND o.scope='SERIES' AND o.spoiler_level='NONE' AND o.observed_at<=now() AND o.confidence>0
	AND jsonb_typeof(o.evidence->'reference')='string' AND length(btrim(o.evidence->>'reference')) BETWEEN 1 AND 2048`
