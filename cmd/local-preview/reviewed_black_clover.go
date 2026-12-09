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

// blackCloverOriginalBundle recognizes retained previews built before the
// distributor evidence was added. Do not edit the installed v1 payload.
func blackCloverOriginalBundle(now time.Time) feed.Snapshot {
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

// The local numbers below are Black Clover Season 2 episodes 2–10 (publisher
// Pages 172–180). Each row is an individually observed past release day, not
// an extrapolated schedule or verification of any particular audio track.
var blackCloverSupplement = []feed.ConfirmedEpisodeDate{
	{Number: 2, Date: "2026-10-10", Reference: "https://www.crunchyroll.com/es/watch/GE00385473JAJP/the-door-to-hell"},
	{Number: 3, Date: "2026-10-17", Reference: "https://www.crunchyroll.com/hi/watch/GE00385474JAJP/black-guardian"},
	{Number: 4, Date: "2026-10-24", Reference: "https://www.crunchyroll.com/watch/GE00385475JAJP/day-of-atonement"},
	{Number: 5, Date: "2026-10-31", Reference: "https://www.crunchyroll.com/watch/GE00385476JAJP/the-highest-vs-the-lowest"},
	{Number: 6, Date: "2026-11-07", Reference: "https://www.crunchyroll.com/watch/GE00385477ENUS/the-sacred-valkyrie"},
	{Number: 7, Date: "2026-11-14", Reference: "https://www.crunchyroll.com/watch/GE00385478JAJP/beyond-tenacity"},
	{Number: 8, Date: "2026-11-21", Reference: "https://www.crunchyroll.com/es/watch/GE00385479JAJP/a-devils-heart"},
	{Number: 9, Date: "2026-11-28", Reference: "https://www.crunchyroll.com/watch/GE00385480JAJP/yuno-grinberryall"},
	{Number: 10, Date: "2026-12-05", Reference: "https://www.crunchyroll.com/es/watch/GE00385481JAJP/slash-of-the-unchosen"},
}

const blackCloverDateCount = 11 // One date for season 1 and ten for season 2.

func blackCloverBundle(now time.Time) feed.Snapshot {
	snapshot := blackCloverOriginalBundle(now)
	second := &snapshot.Titles[1]
	second.ConfirmedEpisodeDates = append(second.ConfirmedEpisodeDates, blackCloverSupplement...)
	return snapshot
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
		if err != nil || result.Titles != 2 || result.ConfirmedEpisodeDateRows != blackCloverDateCount ||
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
