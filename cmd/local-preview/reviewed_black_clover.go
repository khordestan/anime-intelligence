package main

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
	"github.com/khordestan/anime-intelligence/internal/platform/catalogsync"
)

const blackCloverProvider = "offline-preview-black-clover"
const blackCloverName = "Offline preview: reviewed Black Clover broadcast days"
const blackCloverReview = "https://github.com/khordestan/anime-intelligence/blob/main/docs/evidence/preview-black-clover/README.md"
const blackCloverFinale = "https://www.tv-tokyo.co.jp/anime/bclover/episodes/"
const blackCloverPremiere = "https://www.avex-pictures.co.jp/topic/98729/"

func blackCloverBundle(now time.Time) feed.Snapshot {
	total := 170
	return feed.Snapshot{Version: 1, Provider: blackCloverProvider, ObservedAt: now, Titles: []feed.Title{
		{ExternalID: "original-tv-2017", Title: "Black Clover", NativeTitle: "ブラッククローバー",
			MediaType: "TV", SeasonNumber: 1, ReleaseYear: 2017, Status: "FINISHED", EpisodeCount: &total,
			ConfirmedEpisodeDates: []feed.ConfirmedEpisodeDate{{Number: 170, Date: "2021-03-30", Reference: blackCloverFinale}}},
		{ExternalID: "second-tv-2026", Title: "Black Clover Season 2", NativeTitle: "ブラッククローバー 2nd Season",
			MediaType: "TV", SeasonNumber: 2, ReleaseYear: 2026, Status: "UNKNOWN",
			Synonyms:  []string{"Black Clover 2nd Season"},
			Relations: []feed.Relation{{ExternalID: "original-tv-2017", Type: "PREQUEL"}},
			// Publisher Page 171 is installment-local episode 1, not the
			// original's episode 171 or a total for either installment.
			ConfirmedEpisodeDates: []feed.ConfirmedEpisodeDate{{Number: 1, Date: "2026-10-03", Reference: blackCloverPremiere}}},
	}}
}

func seedBlackClover(ctx context.Context, admin *pgx.Conn, now time.Time) error {
	failure := errors.New("could not load exact Black Clover preview records and broadcast dates")
	err := pgx.BeginFunc(ctx, admin, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(742019684)"); err != nil {
			return err
		}
		s := blackCloverBundle(now)
		// This fixture has two new exact identities and never claims a
		// starter title by similarity. Abort the whole import on a collision.
		var conflict bool
		err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM anime WHERE
			lower(regexp_replace(canonical_title,'[^[:alnum:]]','','g')) IN ('blackclover','blackcloverseason2','blackclover2ndseason')
			OR lower(btrim(native_title))=ANY($1::text[]))
			OR EXISTS(SELECT 1 FROM anime_external_ids WHERE provider=$2)`,
			[]string{"ブラッククローバー", "ブラッククローバー 2nd season"}, blackCloverProvider).Scan(&conflict)
		if err != nil || conflict {
			return failure
		}
		if _, err := tx.Exec(ctx, `INSERT INTO data_sources(provider_key,display_name,enabled,policy_url)
			VALUES($1,$2,true,$3)`, blackCloverProvider, blackCloverName, blackCloverReview); err != nil {
			return err
		}
		if err := bindNewPreviewTitles(ctx, tx, blackCloverProvider, s.Titles); err != nil {
			return err
		}
		result, err := catalogsync.ImportInTransaction(ctx, tx, s, now)
		if err != nil || result.Titles != 2 || result.ConfirmedEpisodeDateRows != 2 ||
			result.UnresolvedRelations != 0 || result.ScheduleRevisions != 0 || result.ReleaseEvents != 0 ||
			result.SeasonAnnouncements != 0 {
			return failure
		}
		return nil
	})
	if err != nil {
		return failure
	}
	return nil
}
