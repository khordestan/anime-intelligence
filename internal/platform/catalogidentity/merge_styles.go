package catalogidentity

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/khordestan/anime-intelligence/internal/platform/curation"
)

// MergeStyleImpact counts evidence without returning references, notes or feature labels.
type MergeStyleImpact struct {
	EligibleSourceRows              int64 `json:"eligibleSourceRows"`
	OtherSourceRows                 int64 `json:"otherSourceRows"`
	LatestSourceWithdrawals         int64 `json:"latestSourceWithdrawals"`
	SourceFeaturesWithTargetHistory int64 `json:"sourceFeaturesWithTargetHistory"`
	OpposingCurrentStyles           int64 `json:"opposingCurrentStyles"`
}

func inspectMergeStyles(ctx context.Context, tx pgx.Tx, source, target pgtype.UUID) (MergeStyleImpact, error) {
	var result MergeStyleImpact
	err := tx.QueryRow(ctx, `WITH observations AS (
 SELECT o.id,o.anime_id,o.feature_id,o.observed_at,o.value,(`+curation.EligibleObservationSQL+`) IS TRUE AS eligible
 FROM anime_feature_observations o JOIN anime_features f ON f.id=o.feature_id
 WHERE o.anime_id IN ($1,$2)
 ), latest AS (
 SELECT DISTINCT ON (anime_id,feature_id) anime_id,feature_id,value
 FROM observations WHERE eligible ORDER BY anime_id,feature_id,observed_at DESC,id DESC
 )
 SELECT (SELECT count(*) FROM observations WHERE anime_id=$1 AND eligible),
 (SELECT count(*) FROM observations WHERE anime_id=$1 AND NOT eligible),
 (SELECT count(*) FROM latest WHERE anime_id=$1 AND value=0),
 (SELECT count(*) FROM latest s WHERE s.anime_id=$1 AND EXISTS
   (SELECT 1 FROM observations t WHERE t.anime_id=$2 AND t.feature_id=s.feature_id)),
 (SELECT count(*) FROM latest s JOIN latest t USING(feature_id)
   WHERE s.anime_id=$1 AND t.anime_id=$2 AND (s.value>0)<>(t.value>0))`, source, target).Scan(
		&result.EligibleSourceRows, &result.OtherSourceRows, &result.LatestSourceWithdrawals,
		&result.SourceFeaturesWithTargetHistory, &result.OpposingCurrentStyles)
	return result, err
}
