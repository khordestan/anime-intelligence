package main

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

var errPreviewBroadcaster = errors.New("could not add the reviewed broadcaster editions: existing records did not match; the catalog was not changed")

// Add the approved offline pack only to a compatible retained rehearsal.
// Existing nine-title seeds get just the new distinct drama editions. A full
// exact replay is read-only. Conflicts never adopt or overwrite existing IDs.
func addPreviewBroadcasterEditions(ctx context.Context, admin *pgx.Conn, now time.Time) (int, error) {
	full := reviewedPreviewBatch{fullBroadcasterSnapshot(now), broadcasterName, broadcasterReview, 1}
	previous := reviewedPreviewBatch{broadcasterSnapshot(now, broadcasterEditions), broadcasterName, broadcasterReview, 1}
	drama := broadcasterSnapshot(now, broadcasterDramaEditions)
	added := 0
	err := pgx.BeginFunc(ctx, admin, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(742019684)"); err != nil {
			return err
		}
		var present, mapped bool
		err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM data_sources WHERE provider_key=$1),
		   EXISTS (SELECT 1 FROM anime_external_ids WHERE provider=$1)`,
			broadcasterProvider).Scan(&present, &mapped)
		if err != nil {
			return err
		}
		if present {
			if checkReviewedPreviewBatch(ctx, tx, full) == nil {
				return nil
			}
			if err := checkReviewedPreviewBatch(ctx, tx, previous); err != nil {
				return err
			}
			for _, title := range drama.Titles {
				if err := checkNewReviewedIdentity(ctx, tx, broadcasterProvider, title); err != nil {
					return err
				}
			}
			if err := bindAndImportNewPreviewTitles(ctx, tx, drama, now, 0); err != nil {
				return err
			}
			added = len(drama.Titles)
		} else {
			if mapped {
				return errPreviewBroadcaster
			}
			for _, title := range full.snapshot.Titles {
				if err := checkNewReviewedIdentity(ctx, tx, broadcasterProvider, title); err != nil {
					return err
				}
			}
			if err := installNewPreviewSnapshot(ctx, tx, full.snapshot, now, full.name, full.review, 1); err != nil {
				return err
			}
			added = len(full.snapshot.Titles)
		}
		return checkReviewedPreviewBatch(ctx, tx, full)
	})
	if err != nil {
		return 0, errPreviewBroadcaster
	}
	return added, nil
}
