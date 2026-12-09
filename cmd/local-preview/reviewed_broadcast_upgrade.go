package main

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
)

type broadcastPreviewBatch struct {
	snapshot     feed.Snapshot
	name, review string
	dates        int
}

var errPreviewBroadcast = errors.New("could not add the reviewed broadcast catalog: existing records did not match; the catalog was not changed")

// All changes across the two sources commit together. An existing complete
// source is verified without importing it again, including its continuity.
func addPreviewBroadcastCatalog(ctx context.Context, admin *pgx.Conn, now time.Time) (int, error) {
	batches := []broadcastPreviewBatch{
		{frierenPreviewSnapshot(now), frierenPreviewName, frierenPreviewReview, 15},
		{blackCloverBundle(now), blackCloverName, blackCloverReview, 2},
	}
	added := 0
	err := pgx.BeginFunc(ctx, admin, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(742019684)"); err != nil {
			return err
		}
		for _, b := range batches {
			var present, mapped bool
			err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM data_sources WHERE provider_key=$1),
    EXISTS(SELECT 1 FROM anime_external_ids WHERE provider=$1)`, b.snapshot.Provider).Scan(&present, &mapped)
			if err != nil {
				return err
			}
			if !present {
				if mapped {
					return errPreviewBroadcast
				}
				for _, title := range b.snapshot.Titles {
					if err := checkNewBroadcastIdentity(ctx, tx, b.snapshot.Provider, title); err != nil {
						return err
					}
				}
				if err := installNewPreviewSnapshot(ctx, tx, b.snapshot, now, b.name, b.review, b.dates); err != nil {
					return err
				}
				added += len(b.snapshot.Titles)
			}
			if err := checkBroadcastPreviewBatch(ctx, tx, b); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, errPreviewBroadcast
	}
	return added, nil
}

func checkNewBroadcastIdentity(ctx context.Context, tx pgx.Tx, provider string, title feed.Title) error {
	names := []string{classicKey(title.Title), classicKey(title.NativeTitle)}
	for _, alias := range title.Synonyms {
		names = append(names, classicKey(alias))
	}
	id := previewTitleID(provider, title.ExternalID)
	var conflict bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (
  SELECT 1 FROM anime a
   WHERE lower(regexp_replace(a.canonical_title,'[^[:alnum:]]','','g'))=ANY($1::text[])
   OR lower(btrim(a.native_title))=lower($2) OR lower(btrim(a.canonical_title))=lower($2)
  UNION ALL SELECT 1 FROM catalog_metadata m CROSS JOIN LATERAL
   jsonb_array_elements_text(CASE WHEN jsonb_typeof(m.payload->'synonyms')='array'
    THEN m.payload->'synonyms' ELSE '[]'::jsonb END) alias(value)
   WHERE lower(regexp_replace(alias.value,'[^[:alnum:]]','','g'))=ANY($1::text[])
    OR lower(btrim(alias.value))=lower($2)
  UNION ALL SELECT 1 FROM anime_redirects WHERE retired_id=$3
 )`, names, title.NativeTitle, id).Scan(&conflict)
	if err != nil || conflict {
		return errPreviewBroadcast
	}
	return nil
}

func checkBroadcastPreviewBatch(ctx context.Context, tx pgx.Tx, b broadcastPreviewBatch) error {
	provider := b.snapshot.Provider
	edges := 0
	for _, title := range b.snapshot.Titles {
		edges += len(title.Relations)
	}
	var exact bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM data_sources d JOIN catalog_sync_state s ON s.source_id=d.id
   WHERE d.provider_key=$1 AND d.display_name=$2 AND d.policy_url=$3 AND d.enabled
   AND (SELECT count(*) FROM catalog_base_metadata WHERE source_id=d.id)=$4
   AND (SELECT count(*) FROM catalog_metadata WHERE source_id=d.id)=$4
   AND (SELECT count(*) FROM anime_relations WHERE source_id=d.id)=$5)
  AND (SELECT count(*) FROM anime_external_ids WHERE provider=$1)=$4`,
		provider, b.name, b.review, len(b.snapshot.Titles), edges).Scan(&exact)
	if err != nil || !exact {
		return errPreviewBroadcast
	}
	ids := make(map[string]string, len(b.snapshot.Titles))
	legacyCount := 0
	for _, title := range b.snapshot.Titles {
		body, err := json.Marshal(title)
		if err != nil {
			return err
		}
		canonicalID := previewTitleID(provider, title.ExternalID).String()
		// The first released Black Clover seed used database-generated v4
		// IDs. Its exact source and public rows are recognizable without
		// changing IDs that a retained watch list may already refer to.
		var id string
		err = tx.QueryRow(ctx, `SELECT a.id::text FROM data_sources d
   JOIN anime_external_ids i ON i.provider=d.provider_key
   JOIN anime a ON a.id=i.anime_id
   JOIN catalog_base_metadata b ON b.anime_id=a.id AND b.source_id=d.id
   JOIN catalog_metadata m ON m.anime_id=a.id AND m.source_id=d.id
   WHERE i.provider=$1 AND i.external_id=$2 AND i.external_url IS NULL
   AND (a.id=$3 OR ($11 AND a.id::text ~ '^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab]'
     AND NOT EXISTS (SELECT 1 FROM anime WHERE id=$3)
     AND NOT EXISTS (SELECT 1 FROM anime_redirects WHERE retired_id=$3)))
   AND a.canonical_title=$4 AND a.native_title=$5 AND a.media_type='TV' AND a.status=$6
   AND a.release_year=$7 AND a.episode_count IS NOT DISTINCT FROM $8
   AND a.synopsis IS NOT DISTINCT FROM NULLIF($9,'')
   AND b.payload=$10::jsonb AND m.payload=$10::jsonb`,
			provider, title.ExternalID, canonicalID, title.Title, title.NativeTitle, title.Status, title.ReleaseYear,
			title.EpisodeCount, title.Synopsis, body, provider == blackCloverProvider).Scan(&id)
		if err != nil {
			return errPreviewBroadcast
		}
		if id != canonicalID {
			legacyCount++
		}
		ids[title.ExternalID] = id
	}
	if legacyCount != 0 && legacyCount != len(b.snapshot.Titles) {
		return errPreviewBroadcast
	}
	for _, title := range b.snapshot.Titles {
		for _, edge := range title.Relations {
			err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM anime_relations r JOIN data_sources d ON d.id=r.source_id
    WHERE d.provider_key=$1 AND r.source_anime_id=$2 AND r.target_anime_id=$3 AND r.relation_type=$4 AND r.confidence=1)`,
				provider, ids[title.ExternalID], ids[edge.ExternalID], edge.Type).Scan(&exact)
			if err != nil || !exact {
				return errPreviewBroadcast
			}
		}
	}
	return nil
}
