package main

import (
	"context"
	"errors"
	"io"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
)

const doroFixture = "docs/evidence/preview-dorohedoro/catalog.json"
const doroProvider = "offline-preview-dorohedoro"
const doroReview = "https://github.com/khordestan/anime-intelligence/blob/main/docs/evidence/preview-dorohedoro/README.md"

// Reviewed local numbers, historical calendar days and exact citations.
// The first three are one batch. Do not infer a day from the weekly cadence
// or substitute a later release of a different version.
var doroSeasonTwoDays = [...]feed.ConfirmedEpisodeDate{
	{Number: 1, Date: "2026-04-01", Reference: "https://www.crunchyroll.com/ar/watch/GE00375261ENUS/lets-use-our-resources-with-care--horror-bloody-mansion-slaughter-dance"},
	{Number: 2, Date: "2026-04-01", Reference: "https://www.crunchyroll.com/watch/GE00375262JAJP/meoto-zenzai--mastema-subnade--the-tragic-tale-of-the-cross-eyes"},
	{Number: 3, Date: "2026-04-01", Reference: "https://www.crunchyroll.com/watch/GE00375263JAJP/sweet-home--shining-youth--memories-keep-circling-round-and-round--come-back-home"},
	{Number: 4, Date: "2026-04-08", Reference: "https://www.crunchyroll.com/watch/GE00375264JAJP/golden-beetles-are-rich--cute-butcher--door-to-the-past"},
	{Number: 5, Date: "2026-04-15", Reference: "https://www.crunchyroll.com/watch/GE00375265JAJP/meeting-in-the-rain--travel-companions--final-night-for-two"},
	{Number: 6, Date: "2026-04-22", Reference: "https://dorohedoro.net/news/news_20260428_01.html"},
	{Number: 7, Date: "2026-04-29", Reference: "https://www.crunchyroll.com/watch/GE00375267JAJP/my-secret-plancross-eye-expeditiondeformed-reunion"},
	{Number: 8, Date: "2026-05-06", Reference: "https://dorohedoro.net/news/news_20260507_01.html"},
	{Number: 9, Date: "2026-05-13", Reference: "https://www.primevideo.com/-/fil/detail/0OF5X8JSOR3G488NN4AB2YZE9X"},
	{Number: 10, Date: "2026-05-20", Reference: "https://www.crunchyroll.com/watch/GE00375270JAJP/episode-10"},
	{Number: 11, Date: "2026-05-27", Reference: "https://dorohedoro.net/news/news_20260527_01.html"},
}

func decodeDoroRehearsal(input io.Reader, now time.Time) (feed.Snapshot, error) {
	s, err := feed.Decode(input, now)
	if err != nil || s.Provider != doroProvider || len(s.Titles) != 3 {
		return feed.Snapshot{}, errors.New("invalid reviewed Dorohedoro preview catalog")
	}
	bad := errors.New("reviewed Dorohedoro preview catalog escaped its installment or date scope")
	bySeason := make(map[int32]feed.Title, 3)
	for _, title := range s.Titles {
		if len(title.Episodes) > 0 || title.PartNumber != 0 {
			return feed.Snapshot{}, bad
		}
		bySeason[title.SeasonNumber] = title
	}
	one, two, three := bySeason[1], bySeason[2], bySeason[3]
	if one.ExternalID != "season-1" || two.ExternalID != "season-2" || three.ExternalID != "season-3" ||
		one.Status != "FINISHED" || two.Status != "FINISHED" || three.Status != "ANNOUNCED" ||
		one.EpisodeCount == nil || *one.EpisodeCount != 12 || two.EpisodeCount == nil || *two.EpisodeCount != 11 ||
		three.EpisodeCount != nil || three.ReleaseYear != 0 || three.Season != "" || three.MediaType != "UNKNOWN" ||
		len(one.Relations) != 0 || !singlePrequel(two, one.ExternalID) || !singlePrequel(three, two.ExternalID) ||
		len(one.ConfirmedEpisodeDates) != 0 || len(two.ConfirmedEpisodeDates) != len(doroSeasonTwoDays) || len(three.ConfirmedEpisodeDates) != 0 {
		return feed.Snapshot{}, bad
	}
	for i, date := range two.ConfirmedEpisodeDates {
		if date != doroSeasonTwoDays[i] {
			return feed.Snapshot{}, bad
		}
	}
	return s, nil
}

func singlePrequel(title feed.Title, externalID string) bool {
	return len(title.Relations) == 1 && title.Relations[0] == (feed.Relation{ExternalID: externalID, Type: "PREQUEL"})
}

func seedDoroRehearsal(ctx context.Context, admin *pgx.Conn, now time.Time) error {
	file, err := os.Open(doroFixture)
	if err != nil {
		return errors.New("could not open Dorohedoro preview catalog")
	}
	defer file.Close()
	s, err := decodeDoroRehearsal(file, now)
	if err != nil {
		return err
	}
	s, err = withPreviewBetaGenres(s)
	if err != nil {
		return err
	}
	return seedNewPreviewSnapshot(ctx, admin, s, now, "Offline preview: reviewed Dorohedoro release days", doroReview, len(doroSeasonTwoDays))
}
