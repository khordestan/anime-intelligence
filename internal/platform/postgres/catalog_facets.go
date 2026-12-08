package postgres

import (
	"context"
	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
	"time"
)

func (r *Repository) CatalogFacets(ctx context.Context, field, prefix string, limit int) (store.CatalogFacetPage, error) {
	out := store.CatalogFacetPage{Items: []string{}}
	if err := store.ValidateFacet(field, prefix, limit); err != nil {
		return out, err
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	tx, err := r.db.beginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return out, err
	}
	defer rollback(tx)
	if _, err = tx.Exec(ctx, "SET LOCAL statement_timeout='2s'"); err != nil {
		return out, err
	}
	query := `SELECT min(btrim(label.value) COLLATE "C") AS label FROM catalog_metadata m
 CROSS JOIN LATERAL jsonb_array_elements(COALESCE(m.payload->(CASE $1::text WHEN 'staff' THEN 'staffCredits' WHEN 'characters' THEN 'characterCredits' ELSE $1 END),'[]'::jsonb)) item(value)
 CROSS JOIN LATERAL (SELECT CASE WHEN $1 IN ('staff','characters') THEN item.value->>'name' ELSE item.value#>>'{}' END) label(value)
 WHERE btrim(label.value)<>'' AND octet_length(btrim(label.value))<=256
 AND starts_with(lower(btrim(label.value)),lower($2))
 GROUP BY lower(btrim(label.value)) ORDER BY lower(btrim(label.value)) LIMIT $3`
	args := []any{field, prefix, limit + 1}
	if field == "providers" {
		query = `SELECT DISTINCT d.provider_key FROM catalog_metadata m JOIN data_sources d ON d.id=m.source_id
   WHERE starts_with(lower(d.provider_key),lower($1))
   ORDER BY d.provider_key LIMIT $2`
		args = []any{prefix, limit + 1}
	}
	if field == "styles" {
		query = `WITH latest AS (
    SELECT DISTINCT ON (o.anime_id,o.feature_id) o.value,btrim(f.display_name) AS label
    FROM anime_feature_observations o JOIN anime_features f ON f.id=o.feature_id
    WHERE ` + eligibleRecommendationObservation + `
      AND octet_length(btrim(f.display_name)) BETWEEN 1 AND 256
      AND starts_with(lower(btrim(f.display_name)),lower($1))
    ORDER BY o.anime_id,o.feature_id,o.observed_at DESC,o.id DESC
  )
  SELECT min(label COLLATE "C") FROM latest WHERE value>0
  GROUP BY lower(label) ORDER BY lower(label) LIMIT $2`
		args = []any{prefix, limit + 1}
	}
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var value string
		if err = rows.Scan(&value); err != nil {
			rows.Close()
			return out, err
		}
		out.Items = append(out.Items, value)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return out, err
	}
	if len(out.Items) > limit {
		out.HasMore = true
		out.Items = out.Items[:limit]
	}
	if err = tx.Commit(ctx); err != nil {
		return store.CatalogFacetPage{Items: []string{}}, err
	}
	return out, nil
}
