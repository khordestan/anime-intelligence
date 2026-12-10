package main

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
)

const reviewedTVNumberingProvider = "offline-preview-reviewed-tv-numbering"
const reviewedTVNumberingName = "Offline preview: reviewed TV season numbering"
const reviewedTVNumberingReference = "https://github.com/khordestan/anime-intelligence/blob/main/docs/evidence/preview-tv-season-numbering/README.md"

// Totals are local to the tracked edition, not the highest number a publisher
// prints. 86 uses one continuous run over two cours; Kaiju's named TV seasons
// are distinct despite the continuous source numbers. See the reviewed scope.
func reviewedTVNumberingSnapshot(now time.Time) feed.Snapshot {
	editions := []struct {
		key, label, previous string
		year, total          int
		season               int32
	}{
		{"classroom-2017-tv", "Classroom of the Elite", "", 2017, 12, 1},
		{"classroom-2022-tv", "Classroom of the Elite Season 2", "classroom-2017-tv", 2022, 13, 2},
		{"classroom-2024-tv", "Classroom of the Elite Season 3", "classroom-2022-tv", 2024, 13, 3},
		{"eighty-six-original-tv", "86 Eighty-Six", "", 2021, 23, 0},
		{"kaiju-no-8-2024-tv", "Kaiju No. 8", "", 2024, 12, 1},
		{"kaiju-no-8-2025-tv", "Kaiju No. 8 Season 2", "kaiju-no-8-2024-tv", 2025, 11, 2},
	}
	s := feed.Snapshot{Version: 1, Provider: reviewedTVNumberingProvider, ObservedAt: now}
	for _, e := range editions {
		total := e.total
		title := feed.Title{
			ExternalID: e.key, Title: e.label, MediaType: "TV", Status: "FINISHED", ReleaseYear: e.year, SeasonNumber: e.season, EpisodeCount: &total,
		}
		if e.previous != "" {
			title.Relations = []feed.Relation{{ExternalID: e.previous, Type: "PREQUEL"}}
		}
		s.Titles = append(s.Titles, title)
	}
	return s
}

func reviewedTVNumberingBroadcastSnapshot(now time.Time) feed.Snapshot {
	s := reviewedTVNumberingSnapshot(now)
	for i := range s.Titles {
		if s.Titles[i].ExternalID == "kaiju-no-8-2025-tv" {
			s.Titles[i].ConfirmedEpisodeDates = reviewedKaijuSecondSeasonDays()
		}
	}
	return s
}

func reviewedTVNumberingFreshSnapshot(now time.Time) (feed.Snapshot, error) {
	return withPreviewBetaGenres(reviewedTVNumberingBroadcastSnapshot(now))
}

// Only fresh previews receive the individually attributed terrestrial dates
// and reviewed genres. A new retained numbering import remains metadata-only.
func seedReviewedTVNumbering(ctx context.Context, admin *pgx.Conn, now time.Time) error {
	s, err := reviewedTVNumberingFreshSnapshot(now)
	if err != nil {
		return err
	}
	err = pgx.BeginFunc(ctx, admin, func(tx pgx.Tx) error {
		for _, title := range s.Titles {
			var exists bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM anime
        WHERE lower(regexp_replace(canonical_title,'[^[:alnum:]]','','g'))=$1)`,
				classicKey(title.Title)).Scan(&exists); err != nil {
				return err
			}
			if exists {
				return errors.New("reviewed television title collides")
			}
		}
		return installNewPreviewSnapshot(ctx, tx, s, now, reviewedTVNumberingName, reviewedTVNumberingReference, 11)
	})
	if err != nil {
		return errors.New("could not load reviewed television season numbering")
	}
	return nil
}
