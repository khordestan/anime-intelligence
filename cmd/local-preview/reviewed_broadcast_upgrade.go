package main

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
)

type reviewedPreviewBatch struct {
	snapshot     feed.Snapshot
	name, review string
	dates        int
}

var errPreviewBroadcast = errors.New("could not add the reviewed broadcast catalog: existing records did not match; the catalog was not changed")

var errPreviewRefresh = errors.New("could not refresh the reviewed catalog: existing records did not match; the catalog was not changed")

func reviewedBroadcastBatches(now time.Time) []reviewedPreviewBatch {
	return []reviewedPreviewBatch{
		{frierenPreviewSnapshot(now), frierenPreviewName, frierenPreviewReview, 15},
		{blackCloverBundle(now), blackCloverName, blackCloverReview, blackCloverDateCount},
	}
}

func addPreviewBroadcastCatalog(ctx context.Context, admin *pgx.Conn, now time.Time) (int, error) {
	return applyReviewedPreviewBatches(ctx, admin, now, reviewedBroadcastBatches(now), errPreviewBroadcast)
}

func refreshPreviewCatalog(ctx context.Context, admin *pgx.Conn, now time.Time) (int, error) {
	batches := append(reviewedBroadcastBatches(now),
		reviewedPreviewBatch{previewFilmSnapshot(now), previewFilmName, previewFilmReview, 0},
		reviewedPreviewBatch{demonSlayerGenreSnapshot(now), demonSlayerName, demonSlayerReview, 0},
		reviewedPreviewBatch{reviewedTVNumberingSnapshot(now), reviewedTVNumberingName, reviewedTVNumberingReference, 0})
	batches = append(batches, reviewedRecentFranchiseBatches(now)...)
	batches = append(batches, reviewedDandadanBatch(now), reviewedJujutsuKaisenBatch(now), reviewedAlternateAdaptationsBatch(now), reviewedEdgerunnersBatch(now))
	batches = append(batches, reviewedFantasyBatches(now)...)
	batches = append(batches, reviewedSwordArtOnlineBatch(now))
	batches = append(batches, reviewedMisfitTsukimichiBatches(now)...)
	return applyReviewedPreviewBatches(ctx, admin, now, batches, errPreviewRefresh)
}

// All additions commit together. Existing complete sources are only verified,
// so a later conflict rolls back every new title and its source.
func applyReviewedPreviewBatches(ctx context.Context, admin *pgx.Conn, now time.Time,
	batches []reviewedPreviewBatch, mismatch error) (int, error) {
	added := 0
	err := pgx.BeginFunc(ctx, admin, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(742019684)"); err != nil {
			return err
		}
		for _, b := range batches {
			var anchors []reviewedBatchAnchor
			var anchorErr error
			switch b.snapshot.Provider {
			case alternateAdaptationProvider:
				anchors, anchorErr = reviewedAlternateAdaptationAnchors(ctx, tx)
			case codeGeassPreviewProvider:
				anchors, anchorErr = codeGeassTVAnchor(ctx, tx)
			case overlordPreviewProvider:
				anchors, anchorErr = reviewedOverlordAnchors(ctx, tx)
			case shieldReturnProvider:
				anchors, anchorErr = reviewedShieldReturnAnchors(ctx, tx)
			case soloTheatricalProvider, kaijuTheatricalProvider:
				anchors, anchorErr = reviewedTheatricalAnchors(ctx, tx, b.snapshot.Provider)
			}
			if anchorErr != nil {
				return anchorErr
			}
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
					alternate := reviewedAlternateTarget(title, anchors)
					if err := checkNewReviewedIdentityExcept(ctx, tx, b.snapshot.Provider, title, alternate.id); err != nil {
						return err
					}
				}
				for _, anchor := range anchors {
					if _, err := tx.Exec(ctx, `INSERT INTO anime_external_ids(anime_id,provider,external_id)
							VALUES($1,$2,$3)`, anchor.id, b.snapshot.Provider, anchor.key); err != nil {
						return err
					}
				}
				if err := installNewPreviewSnapshot(ctx, tx, b.snapshot, now, b.name, b.review, b.dates); err != nil {
					return err
				}
				for _, title := range b.snapshot.Titles {
					if anchor := reviewedAlternateTarget(title, anchors); anchor.id != "" {
						if err := addReciprocalPreviewAlternative(ctx, tx, b.snapshot.Provider, anchor, title); err != nil {
							return err
						}
					}
				}
				added += len(b.snapshot.Titles)
			}
			if err := checkReviewedPreviewBatch(ctx, tx, b, anchors...); err != nil {
				if !present {
					return err
				}
				// Recognize whole previously published and richer fresh
				// packs, never a partial or mixed-edition reconstruction.
				alternates, variantErr := reviewedPreviewAlternateBatches(b, now)
				if variantErr != nil {
					return variantErr
				}
				matched := false
				for _, alternate := range alternates {
					if checkReviewedPreviewBatch(ctx, tx, alternate) == nil {
						matched = true
						break
					}
				}
				if !matched {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return 0, mismatch
	}
	return added, nil
}

// A retained rehearsal may have received a sparse additive pack or a
// more complete fresh seed. Missing packs retain their explicit scope;
// existing catalog records are never normalized to a different variant.
func reviewedPreviewAlternateBatches(b reviewedPreviewBatch, now time.Time) ([]reviewedPreviewBatch, error) {
	with := func(s feed.Snapshot, dates int) reviewedPreviewBatch {
		return reviewedPreviewBatch{s, b.name, b.review, dates}
	}
	switch b.snapshot.Provider {
	case blackCloverProvider:
		return []reviewedPreviewBatch{with(blackCloverOriginalBundle(now), 2)}, nil
	case frierenPreviewProvider:
		fresh, err := frierenFreshSnapshot(now)
		if err != nil {
			return nil, err
		}
		return []reviewedPreviewBatch{with(frierenOriginalSnapshot(now), 15), with(fresh, 15)}, nil
	case fireForcePreviewProvider, drStonePreviewProvider:
		// A fresh preview may have the exact genre projection. A retained
		// refresh recognizes it without relabelling an older installation.
		fresh, err := withPreviewContinuationGenres(b.snapshot)
		if err != nil {
			return nil, err
		}
		return []reviewedPreviewBatch{with(fresh, b.dates)}, nil
	case demonSlayerProvider:
		return []reviewedPreviewBatch{with(demonSlayerSnapshot(now), 0)}, nil
	case reviewedTVNumberingProvider:
		fresh, err := reviewedTVNumberingFreshSnapshot(now)
		if err != nil {
			return nil, err
		}
		return []reviewedPreviewBatch{with(reviewedTVNumberingBroadcastSnapshot(now), 11), with(fresh, 11)}, nil
	default:
		return nil, nil
	}
}

func checkNewReviewedIdentity(ctx context.Context, tx pgx.Tx, provider string, title feed.Title) error {
	return checkNewReviewedIdentityExcept(ctx, tx, provider, title, "")
}

func checkNewReviewedIdentityExcept(ctx context.Context, tx pgx.Tx, provider string, title feed.Title, exactAlternateID string) error {
	names := []string{classicKey(title.Title), classicKey(title.NativeTitle)}
	for _, alias := range title.Synonyms {
		names = append(names, classicKey(alias))
	}
	id := previewTitleID(provider, title.ExternalID)
	var conflict bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (
  SELECT 1 FROM anime a
   WHERE lower(regexp_replace(a.canonical_title,'[^[:alnum:]]','','g'))=ANY($1::text[])
   OR (a.id::text<>$4 AND lower(btrim(a.native_title))=lower($2)) OR lower(btrim(a.canonical_title))=lower($2)
  UNION ALL SELECT 1 FROM catalog_metadata m CROSS JOIN LATERAL
   jsonb_array_elements_text(CASE WHEN jsonb_typeof(m.payload->'synonyms')='array'
    THEN m.payload->'synonyms' ELSE '[]'::jsonb END) alias(value)
   WHERE lower(regexp_replace(alias.value,'[^[:alnum:]]','','g'))=ANY($1::text[])
    OR lower(btrim(alias.value))=lower($2)
  UNION ALL SELECT 1 FROM anime_redirects WHERE retired_id=$3
 )`, names, title.NativeTitle, id, exactAlternateID).Scan(&conflict)
	if err != nil || conflict {
		return errPreviewBroadcast
	}
	return nil
}

type reviewedBatchAnchor struct {
	key, id string
}

func checkReviewedPreviewBatch(ctx context.Context, tx pgx.Tx, b reviewedPreviewBatch, anchors ...reviewedBatchAnchor) error {
	provider := b.snapshot.Provider
	edges := 0
	for _, title := range b.snapshot.Titles {
		edges += len(title.Relations)
		if reviewedAlternateTarget(title, anchors).id != "" {
			edges++
		}
	}
	var exact bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM data_sources d JOIN catalog_sync_state s ON s.source_id=d.id
   WHERE d.provider_key=$1 AND d.display_name=$2 AND d.policy_url=$3 AND d.enabled
   AND (SELECT count(*) FROM catalog_base_metadata WHERE source_id=d.id)=$4
   AND (SELECT count(*) FROM catalog_metadata WHERE source_id=d.id)=$4
   AND (SELECT count(*) FROM anime_relations WHERE source_id=d.id)=$5)
  AND (SELECT count(*) FROM anime_external_ids WHERE provider=$1)=$6`,
		provider, b.name, b.review, len(b.snapshot.Titles), edges, len(b.snapshot.Titles)+len(anchors)).Scan(&exact)
	if err != nil || !exact {
		return errPreviewBroadcast
	}
	ids := make(map[string]string, len(b.snapshot.Titles)+len(anchors))
	for _, anchor := range anchors {
		err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM anime_external_ids
		    WHERE provider=$1 AND external_id=$2 AND anime_id=$3 AND external_url IS NULL)`,
			provider, anchor.key, anchor.id).Scan(&exact)
		if err != nil || !exact {
			return errPreviewBroadcast
		}
		ids[anchor.key] = anchor.id
	}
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
   AND a.canonical_title=$4 AND COALESCE(a.native_title,'')=$5 AND a.media_type=$12 AND a.status=$6
   AND a.release_year IS NOT DISTINCT FROM NULLIF($7::int,0) AND a.episode_count IS NOT DISTINCT FROM $8
   AND a.synopsis IS NOT DISTINCT FROM NULLIF($9,'')
   AND b.payload=$10::jsonb AND m.payload=$10::jsonb`,
			provider, title.ExternalID, canonicalID, title.Title, title.NativeTitle, title.Status, title.ReleaseYear,
			title.EpisodeCount, title.Synopsis, body, provider == blackCloverProvider, title.MediaType).Scan(&id)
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
	checkEdge := func(from, to, kind string) error {
		err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM anime_relations r JOIN data_sources d ON d.id=r.source_id
    WHERE d.provider_key=$1 AND r.source_anime_id=$2 AND r.target_anime_id=$3 AND r.relation_type=$4 AND r.confidence=1)`,
			provider, from, to, kind).Scan(&exact)
		if err != nil || !exact {
			return errPreviewBroadcast
		}
		return nil
	}
	for _, title := range b.snapshot.Titles {
		for _, edge := range title.Relations {
			if err := checkEdge(ids[title.ExternalID], ids[edge.ExternalID], edge.Type); err != nil {
				return err
			}
		}
		if anchor := reviewedAlternateTarget(title, anchors); anchor.id != "" {
			if err := checkEdge(anchor.id, ids[title.ExternalID], "ALTERNATIVE"); err != nil {
				return err
			}
		}
	}
	return nil
}
