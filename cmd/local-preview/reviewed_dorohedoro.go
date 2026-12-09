package main

import (
	"context"
	"errors"
	"io"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
	"github.com/khordestan/anime-intelligence/internal/platform/catalogsync"
)

const doroFixture = "docs/evidence/preview-dorohedoro/catalog.json"
const doroProvider = "offline-preview-dorohedoro"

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
		len(one.ConfirmedEpisodeDates) != 0 || len(two.ConfirmedEpisodeDates) != 2 || len(three.ConfirmedEpisodeDates) != 0 {
		return feed.Snapshot{}, bad
	}
	for _, d := range two.ConfirmedEpisodeDates {
		switch d.Number {
		case 6:
			if d.Date == "2026-04-22" && d.Reference == "https://dorohedoro.net/news/news_20260428_01.html" {
				continue
			}
		case 11:
			if d.Date == "2026-05-27" && d.Reference == "https://dorohedoro.net/news/news_20260527_01.html" {
				continue
			}
		}
		return feed.Snapshot{}, bad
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
	const review = "https://github.com/khordestan/anime-intelligence/blob/main/docs/evidence/preview-dorohedoro/README.md"
	if _, err := admin.Exec(ctx, `INSERT INTO data_sources(provider_key,display_name,enabled,policy_url)
		VALUES($1,'Offline preview: reviewed Dorohedoro release days',true,$2)`, doroProvider, review); err != nil {
		return errors.New("could not prepare Dorohedoro preview source")
	}
	result, err := catalogsync.Import(ctx, admin, s, now)
	if err != nil || result.Titles != 3 || result.ConfirmedEpisodeDateRows != 2 || result.ScheduleRevisions != 0 ||
		result.ReleaseEvents != 0 || result.SeasonAnnouncements != 0 || result.UnresolvedRelations != 0 {
		return errors.New("could not load exact Dorohedoro preview dates without release events")
	}
	return nil
}
