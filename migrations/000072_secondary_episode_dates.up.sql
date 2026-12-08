-- Merges can move a mapping in place. Invalidate approvals even if a mapping
-- subsequently moves back; ordinary URL corrections preserve the binding.
ALTER TABLE anime_external_ids ADD COLUMN date_binding uuid NOT NULL DEFAULT gen_random_uuid();
CREATE FUNCTION renew_episode_date_binding() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  NEW.date_binding := gen_random_uuid();
  RETURN NEW;
END $$;
CREATE TRIGGER renew_episode_date_binding BEFORE UPDATE ON anime_external_ids
FOR EACH ROW WHEN ((OLD.id,OLD.anime_id,OLD.provider,OLD.external_id) IS DISTINCT FROM
                   (NEW.id,NEW.anime_id,NEW.provider,NEW.external_id))
EXECUTE FUNCTION renew_episode_date_binding();

-- A source enabled again after withdrawal requires fresh approval, even if
-- its policy URL returns to the same value.
ALTER TABLE data_sources ADD COLUMN date_binding uuid NOT NULL DEFAULT gen_random_uuid();
CREATE TRIGGER renew_source_date_binding BEFORE UPDATE ON data_sources
FOR EACH ROW WHEN ((OLD.id,OLD.provider_key,OLD.enabled,OLD.policy_url) IS DISTINCT FROM
                   (NEW.id,NEW.provider_key,NEW.enabled,NEW.policy_url))
EXECUTE FUNCTION renew_episode_date_binding();

-- Historical review records must survive mapping retirement without moving to
-- a different title or preventing a reviewed merge.
CREATE TABLE secondary_episode_date_reviews (
  receipt uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  anime_id uuid NOT NULL, mapping_id uuid NOT NULL, binding uuid NOT NULL,
  external_id text NOT NULL, source_id uuid NOT NULL, source_binding uuid NOT NULL, provider text NOT NULL, policy_url text NOT NULL,
  primary_source_id uuid NOT NULL, primary_observed_at timestamptz NOT NULL,
  episode integer NOT NULL CHECK (episode BETWEEN 1 AND 100000), day date NOT NULL,
  reference text NOT NULL, observed_at timestamptz NOT NULL,
  CHECK (provider <> 'shoboi'),
  CHECK (day >= DATE '1900-01-01' AND day <= (observed_at AT TIME ZONE 'UTC')::date),
  state text NOT NULL DEFAULT 'pending' CHECK (state IN ('pending','accepted','withdrawn'))
);
CREATE UNIQUE INDEX secondary_episode_date_open ON secondary_episode_date_reviews(binding,episode)
  WHERE state <> 'withdrawn';
CREATE INDEX secondary_episode_date_title ON secondary_episode_date_reviews(anime_id,episode) WHERE state='accepted';

CREATE VIEW eligible_secondary_episode_dates AS
SELECT r.anime_id,r.episode,r.day,r.reference,r.provider,r.receipt,r.state
FROM secondary_episode_date_reviews r
JOIN anime_external_ids x ON (x.id,x.date_binding,x.anime_id,x.provider,x.external_id)=
                            (r.mapping_id,r.binding,r.anime_id,r.provider,r.external_id)
JOIN data_sources s ON s.id=r.source_id AND s.date_binding=r.source_binding AND s.provider_key=r.provider AND s.enabled AND s.policy_url=r.policy_url
JOIN catalog_metadata m ON m.anime_id=r.anime_id AND m.source_id=r.primary_source_id
                       AND m.observed_at=r.primary_observed_at
JOIN anime a ON a.id=r.anime_id
WHERE r.state IN ('pending','accepted') AND r.source_id<>m.source_id
  AND (a.episode_count IS NULL OR r.episode<=a.episode_count)
  AND NOT EXISTS (SELECT 1 FROM jsonb_array_elements(m.payload->'confirmedEpisodeDates') d
                   WHERE (d->>'number')::int=r.episode);

-- Multiple eligible accepted sources are withheld, including when their dates
-- coincide, so a display never silently selects one citation as authoritative.
CREATE VIEW served_secondary_episode_dates AS
SELECT anime_id,episode,min(day) AS day,min(reference) AS reference,min(provider) AS provider
FROM eligible_secondary_episode_dates WHERE state='accepted'
GROUP BY anime_id,episode HAVING count(*)=1;

-- Enforce the decision lifecycle even when the offline reviewer updates state
-- directly. The reviewer can neither change a proposal nor revive a withdrawal.
CREATE FUNCTION guard_secondary_episode_date_decision() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public AS $$
BEGIN
  IF (OLD.state = 'withdrawn' AND NEW.state <> 'withdrawn')
     OR (OLD.state = 'accepted' AND NEW.state = 'pending') THEN
    RAISE EXCEPTION 'Invalid secondary episode date decision transition' USING ERRCODE = '23514';
  END IF;
  IF NEW.state = 'accepted' AND NOT EXISTS (
    SELECT 1 FROM public.eligible_secondary_episode_dates e WHERE e.receipt = OLD.receipt
  ) THEN
    RAISE EXCEPTION 'Secondary episode date is no longer eligible' USING ERRCODE = '23514';
  END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER guard_secondary_episode_date_decision BEFORE UPDATE OF state ON secondary_episode_date_reviews
FOR EACH ROW EXECUTE FUNCTION guard_secondary_episode_date_decision();
REVOKE ALL ON FUNCTION guard_secondary_episode_date_decision() FROM PUBLIC;
