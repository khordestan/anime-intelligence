package main

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
	"github.com/khordestan/anime-intelligence/internal/platform/catalogsync"
)

const titanProvider = "offline-preview-titan"
const titanOriginalID = "10000000-0000-4000-8000-000000000002"
const titanOriginalKey = "original-tv"
const titanReview = "https://github.com/khordestan/anime-intelligence/blob/main/docs/evidence/preview-titan/README.md"
const titanSourceName = "Offline preview: original Attack on Titan TV seasons"

var errTitan = errors.New("could not add the reviewed Attack on Titan seasons: the preview catalog did not match the expected starter or reviewed records")

func titanBundle(now time.Time) feed.Snapshot {
	first, second, third := 25, 12, 22
	return feed.Snapshot{Version: 1, Provider: titanProvider, ObservedAt: now, Titles: []feed.Title{
		{ExternalID: titanOriginalKey, Title: "Attack on Titan", NativeTitle: "進撃の巨人", MediaType: "TV", SeasonNumber: 1, ReleaseYear: 2013, Status: "FINISHED", EpisodeCount: &first},
		{ExternalID: "C16209", Title: "Attack on Titan Season 2", NativeTitle: "進撃の巨人 Season 2", MediaType: "TV", SeasonNumber: 2, ReleaseYear: 2017, Status: "UNKNOWN", EpisodeCount: &second, Relations: []feed.Relation{{ExternalID: titanOriginalKey, Type: "PREQUEL"}}},
		{ExternalID: "C440816", Title: "Attack on Titan Season 3", NativeTitle: "進撃の巨人 Season 3", MediaType: "TV", SeasonNumber: 3, ReleaseYear: 2018, Status: "UNKNOWN", EpisodeCount: &third, Relations: []feed.Relation{{ExternalID: "C16209", Type: "PREQUEL"}}},
	}}
}

// The starter migration already supplies the original series. Bind only that
// exact UUID; the two whole-season collections may be newly created, never
// matched to existing entries by a name. The provider setup is atomic with
// importing the reviewed records, even if a relation or authority check fails.
func seedTitanSeasons(ctx context.Context, admin *pgx.Conn, now time.Time) (bool, error) {
	tx, err := admin.Begin(ctx)
	if err != nil {
		return false, errTitan
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = tx.Rollback(cleanup)
	}()
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(742019684)"); err != nil {
		return false, errTitan
	}
	snapshot := titanBundle(now)
	var starterExact bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM anime
		WHERE id=$1 AND canonical_title=$2 AND native_title=$3 AND media_type=$4 AND release_year=$5
		AND status=$6 AND episode_count=$7 AND synopsis IS NULL)`,
		titanOriginalID, snapshot.Titles[0].Title, snapshot.Titles[0].NativeTitle, snapshot.Titles[0].MediaType,
		snapshot.Titles[0].ReleaseYear, snapshot.Titles[0].Status, *snapshot.Titles[0].EpisodeCount).Scan(&starterExact)
	if err != nil || !starterExact {
		return false, errTitan
	}
	var sourceExists bool
	if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM data_sources WHERE provider_key=$1)", titanProvider).Scan(&sourceExists); err != nil {
		return false, errTitan
	}
	if sourceExists {
		if !titanBundlePresent(ctx, tx, snapshot) {
			return false, errTitan
		}
		return false, nil
	}

	var conflict bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM anime WHERE id<>$1 AND (lower(btrim(canonical_title))=ANY($2::text[]) OR lower(btrim(native_title))=ANY($4::text[])))
		OR EXISTS(SELECT 1 FROM anime_external_ids WHERE provider=$3)
		OR EXISTS(SELECT 1 FROM catalog_metadata WHERE anime_id=$1)
		OR EXISTS(SELECT 1 FROM catalog_base_metadata WHERE anime_id=$1)
		OR EXISTS(SELECT 1 FROM catalog_field_choices WHERE anime_id=$1)`,
		titanOriginalID, []string{"attack on titan", "attack on titan season 2", "attack on titan season 3"}, titanProvider,
		[]string{"進撃の巨人", "進撃の巨人 season 2", "進撃の巨人 season 3"}).Scan(&conflict)
	if err != nil || conflict {
		return false, errTitan
	}
	if _, err := tx.Exec(ctx, `INSERT INTO data_sources(provider_key,display_name,enabled,policy_url)
		VALUES($1,$2,true,$3)`, titanProvider, titanSourceName, titanReview); err != nil {
		return false, errTitan
	}
	if _, err := tx.Exec(ctx, `INSERT INTO anime_external_ids(anime_id,provider,external_id) VALUES($1,$2,$3)`, titanOriginalID, titanProvider, titanOriginalKey); err != nil {
		return false, errTitan
	}
	if err := bindNewPreviewTitles(ctx, tx, titanProvider, snapshot.Titles[1:]); err != nil {
		return false, errTitan
	}
	result, err := catalogsync.ImportInTransaction(ctx, tx, snapshot, now)
	if err != nil || result.Titles != 3 || result.UnresolvedRelations != 0 || result.ScheduleRevisions != 0 ||
		result.ConfirmedEpisodeDateRows != 0 || result.ReleaseEvents != 0 || result.SeasonAnnouncements != 0 ||
		!titanBundlePresent(ctx, tx, snapshot) {
		return false, errTitan
	}
	if err := tx.Commit(ctx); err != nil {
		return false, errTitan
	}
	return true, nil
}

// A prior import can be acknowledged but never rewritten. Verify the review
// and exact mapped rows and edges instead of assuming a provider key is proof.
func titanBundlePresent(ctx context.Context, tx pgx.Tx, snapshot feed.Snapshot) bool {
	var good bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(
		SELECT 1 FROM data_sources d JOIN catalog_sync_state s ON s.source_id=d.id
		WHERE d.provider_key=$1 AND d.display_name=$2 AND d.policy_url=$3 AND d.enabled)
		AND (SELECT count(*) FROM anime_external_ids WHERE provider=$1)=$4
		AND (SELECT count(*) FROM anime_relations r JOIN data_sources d ON d.id=r.source_id
			WHERE d.provider_key=$1)=$5`,
		titanProvider, titanSourceName, titanReview, len(snapshot.Titles), 2).Scan(&good); err != nil || !good {
		return false
	}
	ids := make(map[string]string, len(snapshot.Titles))
	for _, title := range snapshot.Titles {
		body, err := json.Marshal(title)
		if err != nil {
			return false
		}
		var id string
		err = tx.QueryRow(ctx, `SELECT i.anime_id::text FROM anime_external_ids i
			JOIN data_sources d ON d.provider_key=i.provider
			JOIN anime a ON a.id=i.anime_id
			JOIN catalog_base_metadata b ON b.anime_id=a.id AND b.source_id=d.id
			JOIN catalog_metadata m ON m.anime_id=a.id AND m.source_id=d.id
			WHERE i.provider=$1 AND i.external_id=$2 AND b.payload=$3::jsonb AND m.payload=$3::jsonb
			AND a.canonical_title=$4 AND a.episode_count=$5 AND a.media_type='TV' AND a.release_year=$6
			AND a.native_title=$7 AND a.status=$8`,
			titanProvider, title.ExternalID, body, title.Title, *title.EpisodeCount, title.ReleaseYear, title.NativeTitle, title.Status).Scan(&id)
		if err != nil || (title.ExternalID == titanOriginalKey && id != titanOriginalID) {
			return false
		}
		ids[title.ExternalID] = id
	}
	for _, title := range snapshot.Titles {
		for _, edge := range title.Relations {
			err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM anime_relations r JOIN data_sources d ON d.id=r.source_id
				WHERE d.provider_key=$1 AND r.source_anime_id=$2 AND r.target_anime_id=$3 AND r.relation_type=$4)`,
				titanProvider, ids[title.ExternalID], ids[edge.ExternalID], edge.Type).Scan(&good)
			if err != nil || !good {
				return false
			}
		}
	}
	return true
}
