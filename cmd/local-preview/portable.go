package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
	"github.com/khordestan/anime-intelligence/internal/platform/catalogsync"
)

// The UUIDv8 recipe is a compatibility contract for new local previews.
// Never change its namespace or repurpose a fixture's exact provider/key pair
// for another installment. This is not a production catalog identity scheme.
func previewTitleID(provider, key string) pgtype.UUID {
	digest := sha256.Sum256([]byte("anime-intelligence/offline-local-preview/catalog/v1\x00" + provider + "\x00" + key))
	var id pgtype.UUID
	copy(id.Bytes[:], digest[:])
	id.Bytes[6] = id.Bytes[6]&0x0f | 0x80
	id.Bytes[8] = id.Bytes[8]&0x3f | 0x80
	id.Valid = true
	return id
}

// Bind only newly reviewed titles. Do not silently adopt a mapping or UUID
// already present. The caller deliberately excludes every exact starter anchor.
func bindNewPreviewTitles(ctx context.Context, tx pgx.Tx, provider string, titles []feed.Title) error {
	for _, title := range titles {
		id := previewTitleID(provider, title.ExternalID)
		if _, err := tx.Exec(ctx, "INSERT INTO anime(id,canonical_title) VALUES($1,$2)", id, title.Title); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO anime_external_ids(anime_id,provider,external_id) VALUES($1,$2,$3)",
			id, provider, title.ExternalID); err != nil {
			return err
		}
	}
	return nil
}

// For snapshots without starter anchors, register and bind in the same
// transaction as adoption. Do not touch retained state or the live importer.
func seedNewPreviewSnapshot(ctx context.Context, admin *pgx.Conn, snapshot feed.Snapshot, now time.Time,
	display, review string, dates int) error {
	err := pgx.BeginFunc(ctx, admin, func(tx pgx.Tx) error {
		return installNewPreviewSnapshot(ctx, tx, snapshot, now, display, review, dates)
	})
	if err != nil {
		return errors.New("could not load the reviewed local preview snapshot")
	}
	return nil
}

// installNewPreviewSnapshot is also used by an explicitly selected retained
// upgrade, after the caller validates that the source and identities are new.
func installNewPreviewSnapshot(ctx context.Context, tx pgx.Tx, snapshot feed.Snapshot, now time.Time,
	display, review string, dates int) error {
	if _, err := tx.Exec(ctx, `INSERT INTO data_sources(provider_key,display_name,enabled,policy_url)
		VALUES($1,$2,true,$3)`, snapshot.Provider, display, review); err != nil {
		return err
	}
	return bindAndImportNewPreviewTitles(ctx, tx, snapshot, now, dates)
}

// Call only after checking that every title in the additive observation is new.
func bindAndImportNewPreviewTitles(ctx context.Context, tx pgx.Tx, snapshot feed.Snapshot, now time.Time, dates int) error {
	if err := bindNewPreviewTitles(ctx, tx, snapshot.Provider, snapshot.Titles); err != nil {
		return err
	}
	result, err := catalogsync.ImportInTransaction(ctx, tx, snapshot, now)
	if err != nil {
		return err
	}
	if result.Titles != len(snapshot.Titles) || result.ConfirmedEpisodeDateRows != dates ||
		result.SkippedConfirmedEpisodeDateRows != 0 || result.UnresolvedRelations != 0 ||
		result.ScheduleRevisions != 0 || result.ReleaseEvents != 0 || result.SeasonAnnouncements != 0 {
		return errors.New("unexpected local snapshot result")
	}
	return nil
}
