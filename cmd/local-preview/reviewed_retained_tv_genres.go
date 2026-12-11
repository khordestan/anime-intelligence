package main

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

var errRetainedTVGenres = errors.New("could not add reviewed TV genres: the existing catalog did not match the supported rehearsal packs; no genres were changed")

type retainedGenrePack struct {
	baseline, reviewed reviewedPreviewBatch
	anchors            []reviewedBatchAnchor
}

func retainedGenrePacks(now time.Time) ([]retainedGenrePack, error) {
	classic, keys, err := loadClassicPreviewBatch(now, false)
	if err != nil {
		return nil, err
	}
	anchors := make([]reviewedBatchAnchor, 0, len(keys))
	for _, key := range keys {
		anchors = append(anchors, reviewedBatchAnchor{key, previewTitleID(reviewedTVProvider, key).String()})
	}
	packs := []retainedGenrePack{{baseline: classic, anchors: anchors}}
	for _, b := range reviewedRecentFranchiseBatches(now) {
		packs = append(packs, retainedGenrePack{baseline: b})
	}
	for i, p := range packs {
		packs[i].reviewed = p.baseline
		projected, err := withPreviewContinuationGenres(p.baseline.snapshot)
		if err != nil {
			return nil, err
		}
		packs[i].reviewed.snapshot = projected
	}
	return packs, nil
}

// This local-only upgrade is an editorial extension of bundled fixtures,
// not a re-import. Keep source observation times, raw history, relations and
// every other field untouched. Never run this on a user-supplied database.
func addRetainedPreviewTVGenres(ctx context.Context, admin *pgx.Conn, now time.Time) (int, error) {
	packs, err := retainedGenrePacks(now)
	if err != nil {
		return 0, errRetainedTVGenres
	}
	total := 0
	err = pgx.BeginFunc(ctx, admin, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(742019684)"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "SELECT set_config('app.catalog_metadata_projection','1',true)"); err != nil {
			return err
		}
		for _, pack := range packs {
			if checkReviewedPreviewBatch(ctx, tx, pack.reviewed, pack.anchors...) == nil {
				continue
			}
			if err := checkReviewedPreviewBatch(ctx, tx, pack.baseline, pack.anchors...); err != nil {
				return err
			}
			provider := pack.baseline.snapshot.Provider
			for _, title := range pack.reviewed.snapshot.Titles {
				if _, reviewed := continuationGenreReviews[provider][title.ExternalID]; !reviewed {
					continue
				}
				id := previewTitleID(provider, title.ExternalID).String()
				var hasChoice bool
				if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM catalog_field_choices WHERE anime_id=$1)", id).Scan(&hasChoice); err != nil {
					return err
				}
				if hasChoice {
					return errRetainedTVGenres
				}
				labels, err := json.Marshal(title.Genres)
				if err != nil {
					return err
				}
				updateBase, err := tx.Exec(ctx, `UPDATE catalog_base_metadata SET payload=jsonb_set(payload,'{genres}',$2::jsonb)
WHERE anime_id=$1 AND NOT (payload ? 'genres')`, id, labels)
				if err != nil || updateBase.RowsAffected() != 1 {
					return errRetainedTVGenres
				}
				updatePublic, err := tx.Exec(ctx, `UPDATE catalog_metadata SET payload=jsonb_set(payload,'{genres}',$2::jsonb)
WHERE anime_id=$1 AND NOT (payload ? 'genres')`, id, labels)
				if err != nil || updatePublic.RowsAffected() != 1 {
					return errRetainedTVGenres
				}
				total++
			}
			if err := checkReviewedPreviewBatch(ctx, tx, pack.reviewed, pack.anchors...); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, errRetainedTVGenres
	}
	return total, nil
}
