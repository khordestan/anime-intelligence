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

const titanFinalProvider = "offline-preview-titan-final"
const titanFinalSourceName = "Offline preview: reviewed Attack on Titan finale editions"
const titanFinalReview = "https://github.com/khordestan/anime-intelligence/blob/main/docs/evidence/preview-titan-final/README.md"
const titanFinalAnchor = "season-3-anchor"
const titanSpecialsSource = "https://www.crunchyroll.com/news/announcements/2024/12/20/attack-on-titan-the-last-attack-movie-international-theatrical-release-dates"

var errTitanFinal = errors.New("could not add the reviewed Attack on Titan finale: this rehearsal needs the exact original-season bundle and no conflicting finale records")

func titanFinalBundle(now time.Time) feed.Snapshot {
	part1, part2, specials := 16, 12, 2
	return feed.Snapshot{Version: 1, Provider: titanFinalProvider, ObservedAt: now, Titles: []feed.Title{
		{ExternalID: "final-part-1", Title: "Attack on Titan The Final Season Part 1", NativeTitle: "進撃の巨人 The Final Season Part 1",
			MediaType: "TV", Status: "FINISHED", ReleaseYear: 2020, SeasonNumber: 4, PartNumber: 1, EpisodeCount: &part1,
			Synonyms: []string{"Attack on Titan Season 4 Part 1"}, Relations: []feed.Relation{{ExternalID: titanFinalAnchor, Type: "PREQUEL"}}},
		{ExternalID: "final-part-2", Title: "Attack on Titan The Final Season Part 2", NativeTitle: "進撃の巨人 The Final Season Part 2",
			MediaType: "TV", Status: "FINISHED", ReleaseYear: 2022, SeasonNumber: 4, PartNumber: 2, EpisodeCount: &part2,
			Synonyms: []string{"Attack on Titan Season 4 Part 2"}, Relations: []feed.Relation{{ExternalID: "final-part-1", Type: "PREQUEL"}}},
		{ExternalID: "final-chapters-specials", Title: "Attack on Titan: The Final Chapters", NativeTitle: "進撃の巨人 The Final Season 完結編",
			MediaType: "SPECIAL", Status: "FINISHED", ReleaseYear: 2023, SeasonNumber: 4, EpisodeCount: &specials,
			Synonyms: []string{"Attack on Titan The Final Season The Final Chapters"}, Relations: []feed.Relation{{ExternalID: "final-part-2", Type: "PREQUEL"}, {ExternalID: "last-attack-film", Type: "ALTERNATIVE"}},
			ConfirmedEpisodeDates: []feed.ConfirmedEpisodeDate{
				{Number: 1, Date: "2023-03-04", Reference: titanSpecialsSource},
				{Number: 2, Date: "2023-11-05", Reference: titanSpecialsSource},
			}},
		{ExternalID: "last-attack-film", Title: "Attack on Titan: The Last Attack", NativeTitle: "劇場版「進撃の巨人」完結編 THE LAST ATTACK",
			MediaType: "MOVIE", Status: "FINISHED", ReleaseYear: 2024,
			Relations: []feed.Relation{{ExternalID: "final-chapters-specials", Type: "ALTERNATIVE"}}},
	}}
}

// Check the old whole-season bundle without changing it. The exact mapping,
// not a title search or regenerated UUID, identifies the retained Season 3.
func seedTitanFinalSeasons(ctx context.Context, admin *pgx.Conn, now time.Time) (bool, error) {
	s := titanFinalBundle(now)
	added := false
	err := pgx.BeginFunc(ctx, admin, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(742019684)"); err != nil {
			return err
		}
		if !titanBundlePresent(ctx, tx, titanBundle(now)) {
			return errTitanFinal
		}
		var anchor string
		if err := tx.QueryRow(ctx, "SELECT anime_id::text FROM anime_external_ids WHERE provider=$1 AND external_id='C440816'", titanProvider).Scan(&anchor); err != nil {
			return err
		}
		var exists, stray bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM data_sources WHERE provider_key=$1),
			EXISTS(SELECT 1 FROM anime_external_ids WHERE provider=$1)`, s.Provider).Scan(&exists, &stray); err != nil {
			return err
		}
		if exists {
			if !titanFinalBundlePresent(ctx, tx, s, anchor) {
				return errTitanFinal
			}
			return nil
		}
		if stray {
			return errTitanFinal
		}
		for _, t := range s.Titles {
			names := []string{classicKey(t.Title)}
			for _, alias := range t.Synonyms {
				names = append(names, classicKey(alias))
			}
			// A pre-existing whole-season or individually split specials
			// record cannot be adopted as the reviewed cut.
			switch t.ExternalID {
			case "final-part-1":
				names = append(names, classicKey("Attack on Titan The Final Season"), classicKey("Attack on Titan Season 4"))
			case "final-chapters-specials":
				names = append(names, classicKey("Attack on Titan The Final Chapters Special 1"), classicKey("Attack on Titan The Final Chapters Special 2"))
			}
			var conflict bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(
				SELECT 1 FROM anime WHERE lower(regexp_replace(canonical_title,'[^[:alnum:]]','','g'))=ANY($1)
					OR lower(btrim(native_title))=lower($2)
				UNION ALL SELECT 1 FROM catalog_metadata m CROSS JOIN LATERAL
					jsonb_array_elements_text(CASE WHEN jsonb_typeof(m.payload->'synonyms')='array'
						THEN m.payload->'synonyms' ELSE '[]'::jsonb END) alias(value)
					WHERE lower(regexp_replace(alias.value,'[^[:alnum:]]','','g'))=ANY($1))`,
				names, t.NativeTitle).Scan(&conflict); err != nil || conflict {
				return errTitanFinal
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO data_sources(provider_key,display_name,enabled,policy_url)
			VALUES($1,$2,true,$3)`, s.Provider, titanFinalSourceName, titanFinalReview); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO anime_external_ids(anime_id,provider,external_id)
			VALUES($1,$2,$3)`, anchor, s.Provider, titanFinalAnchor); err != nil {
			return err
		}
		if err := bindNewPreviewTitles(ctx, tx, s.Provider, s.Titles); err != nil {
			return err
		}
		result, err := catalogsync.ImportInTransaction(ctx, tx, s, now)
		if err != nil || result.Titles != len(s.Titles) || result.UnresolvedRelations != 0 ||
			result.ConfirmedEpisodeDateRows != 2 || result.SkippedConfirmedEpisodeDateRows != 0 || result.ScheduleRevisions != 0 || result.ReleaseEvents != 0 ||
			result.SeasonAnnouncements != 0 || !titanFinalBundlePresent(ctx, tx, s, anchor) {
			return errTitanFinal
		}
		added = true
		return nil
	})
	if err != nil {
		return false, errTitanFinal
	}
	return added, nil
}

func titanFinalBundlePresent(ctx context.Context, tx pgx.Tx, s feed.Snapshot, anchor string) bool {
	expectedEdges := 0
	for _, title := range s.Titles {
		expectedEdges += len(title.Relations)
	}
	var good bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(
		SELECT 1 FROM data_sources d JOIN catalog_sync_state s ON s.source_id=d.id
		WHERE d.provider_key=$1 AND d.display_name=$2 AND d.policy_url=$3 AND d.enabled)
		AND (SELECT count(*) FROM anime_external_ids WHERE provider=$1)=$4
		AND (SELECT count(*) FROM anime_relations r JOIN data_sources d ON d.id=r.source_id WHERE d.provider_key=$1)=$5
		AND EXISTS(SELECT 1 FROM anime_external_ids WHERE provider=$1 AND external_id=$6 AND anime_id=$7)`,
		s.Provider, titanFinalSourceName, titanFinalReview, 1+len(s.Titles), expectedEdges, titanFinalAnchor, anchor).Scan(&good); err != nil || !good {
		return false
	}
	for _, title := range s.Titles {
		body, err := json.Marshal(title)
		if err != nil {
			return false
		}
		for _, edge := range title.Relations {
			target := anchor
			if edge.ExternalID != titanFinalAnchor {
				target = previewTitleID(s.Provider, edge.ExternalID).String()
			}
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM anime_external_ids i JOIN data_sources d ON d.provider_key=i.provider
				JOIN anime a ON a.id=i.anime_id
				JOIN catalog_base_metadata b ON b.anime_id=a.id AND b.source_id=d.id
				JOIN catalog_metadata m ON m.anime_id=a.id AND m.source_id=d.id
				JOIN anime_relations r ON r.source_id=d.id AND r.source_anime_id=a.id
				WHERE i.provider=$1 AND i.external_id=$2 AND a.id=$3 AND a.canonical_title=$4 AND a.native_title=$5
				AND a.episode_count IS NOT DISTINCT FROM $6 AND a.media_type=$7 AND a.release_year=$8 AND a.status=$9
				AND b.payload=$10::jsonb AND m.payload=$10::jsonb AND r.target_anime_id=$11 AND r.relation_type=$12)`,
				s.Provider, title.ExternalID, previewTitleID(s.Provider, title.ExternalID).String(), title.Title, title.NativeTitle,
				title.EpisodeCount, title.MediaType, title.ReleaseYear, title.Status, body, target, edge.Type).Scan(&good); err != nil || !good {
				return false
			}
		}
	}
	return true
}
