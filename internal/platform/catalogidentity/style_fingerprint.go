package catalogidentity

import (
	"context"
	"crypto/sha256"
	"encoding/hex"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/khordestan/anime-intelligence/internal/platform/curation"
)

const styleFingerprintVersion = "style-history-v1"

// Hash typed JSON arrays inside PostgreSQL so evidence never leaves the
// database. Stream fixed-size leaf hashes rather than aggregating both
// histories into one unbounded value. UUID ordering is independent of locale.
func styleHistoryFingerprint(ctx context.Context, tx pgx.Tx, source, target pgtype.UUID) (string, error) {
	rows, err := tx.Query(ctx, `WITH leaves(kind,id,payload) AS (
 SELECT 1,a.id,jsonb_build_array('title',a.id,a.canonical_title,a.native_title,a.media_type,a.release_year,a.season_name,a.status,a.episode_count,a.synopsis,a.cover_image_url)
 FROM anime a WHERE a.id IN ($1,$2)
 UNION ALL
 SELECT 2,x.id,jsonb_build_array('mapping',x.id,x.anime_id,x.provider,x.external_id,x.external_url,x.date_binding)
 FROM anime_external_ids x WHERE x.anime_id IN ($1,$2)
 UNION ALL
 SELECT 3,f.id,jsonb_build_array('feature',f.id,f.feature_key,f.display_name,f.category,f.description,f.active,f.spoiler_sensitive)
 FROM anime_features f WHERE EXISTS (SELECT 1 FROM anime_feature_observations o WHERE o.feature_id=f.id AND o.anime_id IN ($1,$2))
 UNION ALL
 SELECT 4,o.id,jsonb_build_array('observation',o.id,o.anime_id,o.feature_id,o.value,o.confidence,o.source_kind,o.source_id,
   o.evidence,o.scope,o.spoiler_level,encode(timestamptz_send(o.observed_at),'hex'),o.model_version,
   (`+curation.EligibleObservationSQL+`) IS TRUE)
 FROM anime_feature_observations o JOIN anime_features f ON f.id=o.feature_id WHERE o.anime_id IN ($1,$2)
 )
 SELECT sha256(convert_to(payload::text,'UTF8')) FROM leaves ORDER BY kind,id`, source, target)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	h := sha256.New()
	h.Write([]byte(styleFingerprintVersion))
	h.Write(source.Bytes[:])
	h.Write(target.Bytes[:])
	for rows.Next() {
		var digest []byte
		if err := rows.Scan(&digest); err != nil {
			return "", err
		}
		h.Write(digest)
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	return styleFingerprintVersion + ":" + hex.EncodeToString(h.Sum(nil)), nil
}
