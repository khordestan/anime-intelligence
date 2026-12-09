package main

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
	"github.com/khordestan/anime-intelligence/internal/platform/catalogsync"
)

const bleachPreviewProvider = "offline-preview-reviewed-bleach"
const bleachReview = "https://github.com/khordestan/anime-intelligence/blob/main/docs/evidence/preview-bleach/README.md"
const bleachClassicKey = "bleach-classic-2004"
const bleachWarKey = "bleach-thousand-year-blood-war-2022"
const bleachWarTitle = "Bleach: Thousand-Year Blood War"
const bleachWarNative = "BLEACH 千年血戦篇"

var errBleachPreview = errors.New("could not load the reviewed Bleach sequel into the fresh preview")

// Preserve the classic record and its existing authority. The secondary exact
// mapping is only to resolve the sequel's prequel edge inside this import.
func seedBleachContinuation(ctx context.Context, admin *pgx.Conn, now time.Time) error {
	tx, err := admin.Begin(ctx)
	if err != nil {
		return errBleachPreview
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = tx.Rollback(cleanup)
	}()
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(742019684)"); err != nil {
		return errBleachPreview
	}
	var classic string
	err = tx.QueryRow(ctx, `SELECT a.id::text FROM anime a
		JOIN anime_external_ids i ON i.anime_id=a.id
		JOIN data_sources d ON d.provider_key=i.provider
		JOIN catalog_metadata m ON m.anime_id=a.id AND m.source_id=d.id
		WHERE i.provider=$1 AND i.external_id='C10997' AND a.canonical_title='Bleach'
			AND a.native_title='BLEACH' AND a.media_type='TV' AND a.release_year=2004 AND a.episode_count=366`,
		reviewedTVProvider).Scan(&classic)
	if err != nil {
		return errBleachPreview
	}
	var conflict bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM anime WHERE id<>$1 AND
		(lower(regexp_replace(canonical_title,'[^[:alnum:]]','','g')) IN ('bleach','bleachthousandyearbloodwar','bleachtybw')
		OR lower(btrim(native_title))=lower($2)))
		OR EXISTS(SELECT 1 FROM anime_external_ids WHERE provider=$3)`, classic, bleachWarNative, bleachPreviewProvider).Scan(&conflict)
	if err != nil || conflict {
		return errBleachPreview
	}
	if _, err = tx.Exec(ctx, `INSERT INTO data_sources(provider_key,display_name,enabled,policy_url)
		VALUES($1,'Offline preview: reviewed Bleach TV continuation',true,$2)`, bleachPreviewProvider, bleachReview); err != nil {
		return errBleachPreview
	}
	if _, err = tx.Exec(ctx, `INSERT INTO anime_external_ids(anime_id,provider,external_id)
		VALUES($1,$2,$3)`, classic, bleachPreviewProvider, bleachClassicKey); err != nil {
		return errBleachPreview
	}
	total := 50
	s := feed.Snapshot{Version: 1, Provider: bleachPreviewProvider, ObservedAt: now, Titles: []feed.Title{{
		ExternalID: bleachWarKey, Title: bleachWarTitle, NativeTitle: bleachWarNative, MediaType: "TV",
		Status: "FINISHED", ReleaseYear: 2022, EpisodeCount: &total, Synonyms: []string{"Bleach TYBW"},
		Relations: []feed.Relation{{ExternalID: bleachClassicKey, Type: "PREQUEL"}},
	}}}
	s, dates, err := withReviewedFinaleDates(s)
	if err != nil {
		return errBleachPreview
	}
	if err := bindNewPreviewTitles(ctx, tx, bleachPreviewProvider, s.Titles); err != nil {
		return errBleachPreview
	}
	result, err := catalogsync.ImportInTransaction(ctx, tx, s, now)
	if err != nil || result.Titles != 1 || result.UnresolvedRelations != 0 || result.ScheduleRevisions != 0 ||
		result.ConfirmedEpisodeDateRows != dates || result.SkippedConfirmedEpisodeDateRows != 0 || result.ReleaseEvents != 0 || result.SeasonAnnouncements != 0 {
		return errBleachPreview
	}
	if err := tx.Commit(ctx); err != nil {
		return errBleachPreview
	}
	return nil
}
