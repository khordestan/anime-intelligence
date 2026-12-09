package main

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
	"github.com/khordestan/anime-intelligence/internal/platform/catalogsync"
)

const titanProvider = "offline-preview-titan"
const titanOriginalID = "10000000-0000-4000-8000-000000000002"

// The starter migration already supplies the original series. Bind that UUID
// before import; the two whole-season MADB collection IDs are distinct works.
func seedTitanSeasons(ctx context.Context, admin *pgx.Conn, now time.Time) error {
	const review = "https://github.com/khordestan/anime-intelligence/blob/main/docs/evidence/preview-titan/README.md"
	if _, err := admin.Exec(ctx, `INSERT INTO data_sources(provider_key,display_name,enabled,policy_url)
		VALUES($1,'Offline preview: original Attack on Titan TV seasons',true,$2)`, titanProvider, review); err != nil {
		return err
	}
	const original = "original-tv"
	if _, err := admin.Exec(ctx, `INSERT INTO anime_external_ids(anime_id,provider,external_id) VALUES($1,$2,$3)`, titanOriginalID, titanProvider, original); err != nil {
		return err
	}
	first, second, third := 25, 12, 22
	s := feed.Snapshot{Version: 1, Provider: titanProvider, ObservedAt: now, Titles: []feed.Title{
		{ExternalID: original, Title: "Attack on Titan", NativeTitle: "進撃の巨人", MediaType: "TV", SeasonNumber: 1, ReleaseYear: 2013, Status: "FINISHED", EpisodeCount: &first},
		{ExternalID: "C16209", Title: "Attack on Titan Season 2", NativeTitle: "進撃の巨人 Season 2", MediaType: "TV", SeasonNumber: 2, ReleaseYear: 2017, Status: "UNKNOWN", EpisodeCount: &second, Relations: []feed.Relation{{ExternalID: original, Type: "PREQUEL"}}},
		{ExternalID: "C440816", Title: "Attack on Titan Season 3", NativeTitle: "進撃の巨人 Season 3", MediaType: "TV", SeasonNumber: 3, ReleaseYear: 2018, Status: "UNKNOWN", EpisodeCount: &third, Relations: []feed.Relation{{ExternalID: "C16209", Type: "PREQUEL"}}},
	}}
	result, err := catalogsync.Import(ctx, admin, s, now)
	if err != nil || result.Titles != 3 || result.UnresolvedRelations != 0 || result.ScheduleRevisions != 0 ||
		result.ConfirmedEpisodeDateRows != 0 || result.ReleaseEvents != 0 || result.SeasonAnnouncements != 0 {
		return errors.New("could not load three linked Attack on Titan TV seasons without release activity")
	}
	return nil
}
