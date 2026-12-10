package main

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
)

const broadcasterProvider = "offline-preview-reviewed-broadcaster"
const broadcasterName = "Offline preview: reviewed broadcaster editions"
const broadcasterReview = "https://github.com/khordestan/anime-intelligence/blob/main/docs/evidence/preview-broadcaster/README.md"
const championRoadReference = "https://www.ntv.co.jp/ippo_championroad/"

type broadcasterEdition struct {
	key, title, format, previous string
	year, total                  int
	season                       int32
	genres                       []string
}

// Each row refers to one reviewed edition, not a series bundle or streaming
// offer. Only the exact TV special below carries a Japanese broadcast day.
// Genre labels are a positive edition-level review, not inferred styles; nil
// means unreviewed.
var broadcasterEditions = []broadcasterEdition{
	{"ippo-original-tv", "Hajime no Ippo: The Fighting!", "TV", "", 2000, 76, 1, []string{"Sports"}},
	{"ippo-champion-road", "Hajime no Ippo: Champion Road", "SPECIAL", "ippo-original-tv", 2003, 1, 0, []string{"Sports"}},
	{"ippo-new-challenger", "Hajime no Ippo: New Challenger", "TV", "ippo-champion-road", 2009, 26, 2, []string{"Sports"}},
	{"ippo-rising", "Hajime no Ippo: Rising", "TV", "ippo-new-challenger", 2013, 25, 3, []string{"Sports"}},
	{"monster-original-tv", "Monster", "TV", "", 2004, 74, 0, []string{"Thriller"}},
	{"berserk-original-tv", "Berserk (1997)", "TV", "", 1997, 25, 0, nil},
	{"nana-original-tv", "Nana", "TV", "", 2006, 47, 0, []string{"Drama", "Music"}},
	{"ouran-original-tv", "Ouran High School Host Club", "TV", "", 2006, 26, 0, []string{"Comedy"}},
	{"parasyte-original-tv", "Parasyte -the maxim-", "TV", "", 2014, 24, 0, []string{"Horror", "Sci-Fi"}},
}

var broadcasterDramaEditions = []broadcasterEdition{
	{"clannad-original-tv", "Clannad", "TV", "", 2007, 22, 1, []string{"Drama", "Romance"}},
	{"clannad-after-story-tv", "Clannad: After Story", "TV", "clannad-original-tv", 2008, 22, 2, []string{"Drama", "Romance"}},
	{"your-lie-in-april-tv", "Your Lie in April", "TV", "", 2014, 22, 0, []string{"Drama", "Music"}},
	{"violet-evergarden-original-tv", "Violet Evergarden", "TV", "", 2018, 13, 0, []string{"Drama"}},
}

func broadcasterSnapshot(now time.Time, editions []broadcasterEdition) feed.Snapshot {
	s := feed.Snapshot{Version: 1, Provider: broadcasterProvider, ObservedAt: now}
	for _, edition := range editions {
		total := edition.total
		title := feed.Title{
			ExternalID: edition.key, Title: edition.title, MediaType: edition.format,
			Status: "FINISHED", ReleaseYear: edition.year, SeasonNumber: edition.season, EpisodeCount: &total,
			Genres: slices.Clone(edition.genres),
		}
		if edition.previous != "" {
			title.Relations = []feed.Relation{{ExternalID: edition.previous, Type: "PREQUEL"}}
		}
		if edition.key == "ippo-champion-road" {
			title.ConfirmedEpisodeDates = []feed.ConfirmedEpisodeDate{
				{Number: 1, Date: "2003-04-18", Reference: championRoadReference},
			}
		}
		s.Titles = append(s.Titles, title)
	}
	return s
}

func fullBroadcasterSnapshot(now time.Time) feed.Snapshot {
	s := broadcasterSnapshot(now, broadcasterEditions)
	s.Titles = append(s.Titles, broadcasterSnapshot(now, broadcasterDramaEditions).Titles...)
	return s
}

func seedReviewedBroadcaster(ctx context.Context, admin *pgx.Conn, now time.Time) error {
	s := fullBroadcasterSnapshot(now)
	err := pgx.BeginFunc(ctx, admin, func(tx pgx.Tx) error {
		// In a fresh preview a colliding title means the reviewed cohort no
		// longer has clean identities. Refuse rather than binding by name.
		for _, t := range s.Titles {
			var exists bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM anime
				WHERE lower(regexp_replace(canonical_title,'[^[:alnum:]]','','g'))=$1)`,
				classicKey(t.Title)).Scan(&exists); err != nil {
				return err
			}
			if exists {
				return errors.New("reviewed broadcaster title collides")
			}
		}
		return installNewPreviewSnapshot(ctx, tx, s, now, broadcasterName, broadcasterReview, 1)
	})
	if err != nil {
		return errors.New("could not load the reviewed broadcaster editions")
	}
	return nil
}
