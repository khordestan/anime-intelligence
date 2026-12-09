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

const previewFilmProvider = "offline-preview-ghibli-films"
const previewFilmName = "Offline preview: reviewed Studio Ghibli films"
const previewFilmReview = "https://github.com/khordestan/anime-intelligence/blob/main/docs/evidence/preview-films/README.md"

// Manually reviewed original Japanese theatrical works, not newer distributor
// editions. Only the exact public facts listed in the review are projected.
func previewFilmSnapshot(now time.Time) feed.Snapshot {
	films := []struct {
		key, title, native string
		year               int
		synonyms, genres   []string
	}{
		{"laputa", "Castle in the Sky", "天空の城ラピュタ", 1986, nil, nil},
		{"totoro", "My Neighbor Totoro", "となりのトトロ", 1988, nil, nil},
		{"majo", "Kiki's Delivery Service", "魔女の宅急便", 1989, nil, []string{"Fantasy"}},
		{"mononoke", "Princess Mononoke", "もののけ姫", 1997, nil, nil},
		{"chihiro", "Spirited Away", "千と千尋の神隠し", 2001, nil, []string{"Adventure", "Fantasy"}},
		{"howl", "Howl's Moving Castle", "ハウルの動く城", 2004, nil, nil},
		{"ponyo", "Ponyo", "崖の上のポニョ", 2008, []string{"Ponyo on the Cliff by the Sea"}, []string{"Adventure", "Fantasy"}},
		{"kazetachinu", "The Wind Rises", "風立ちぬ", 2013, nil, nil},
		{"kaguyahime", "The Tale of the Princess Kaguya", "かぐや姫の物語", 2013, nil, nil},
		{"kimitachi", "The Boy and the Heron", "君たちはどう生きるか", 2023, nil, nil},
	}
	snapshot := feed.Snapshot{Version: 1, Provider: previewFilmProvider, ObservedAt: now}
	for _, f := range films {
		snapshot.Titles = append(snapshot.Titles, feed.Title{
			ExternalID: f.key, Title: f.title, NativeTitle: f.native, ReleaseYear: f.year, MediaType: "MOVIE", Status: "FINISHED",
			Synonyms: f.synonyms, Genres: f.genres, Studios: []string{"Studio Ghibli"},
		})
	}
	return snapshot
}

func seedPreviewFilms(ctx context.Context, admin *pgx.Conn, now time.Time) error {
	return seedNewPreviewSnapshot(ctx, admin, previewFilmSnapshot(now), now,
		previewFilmName, previewFilmReview, 0)
}

var errPreviewFilms = errors.New("could not add the reviewed films: this rehearsal does not match expected catalog records")

// Only retained synthetic previews can call this opt-in update. A previous
// fresh seed and a previously applied retained update use the same exact IDs
// and payload. The acknowledged repeat never rewrites those records.
func addPreviewFilms(ctx context.Context, admin *pgx.Conn, now time.Time) (bool, error) {
	s := previewFilmSnapshot(now)
	added := false
	err := pgx.BeginFunc(ctx, admin, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(742019684)"); err != nil {
			return err
		}
		var sourceExists, orphanMapping bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM data_sources WHERE provider_key=$1),
			EXISTS(SELECT 1 FROM anime_external_ids WHERE provider=$1)`, s.Provider).Scan(&sourceExists, &orphanMapping); err != nil {
			return err
		}
		if sourceExists {
			return checkPreviewFilmBatch(ctx, tx, s)
		}
		if orphanMapping {
			return errPreviewFilms
		}
		for _, film := range s.Titles {
			names := []string{classicKey(film.Title), classicKey(film.NativeTitle)}
			for _, name := range film.Synonyms {
				names = append(names, classicKey(name))
			}
			var conflict bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(
				SELECT 1 FROM anime a WHERE lower(regexp_replace(a.canonical_title,'[^[:alnum:]]','','g'))=ANY($1)
					OR lower(btrim(a.native_title))=lower($2)
				UNION ALL SELECT 1 FROM catalog_metadata m CROSS JOIN LATERAL
					jsonb_array_elements_text(CASE WHEN jsonb_typeof(m.payload->'synonyms')='array'
						THEN m.payload->'synonyms' ELSE '[]'::jsonb END) alias(value)
					WHERE lower(regexp_replace(alias.value,'[^[:alnum:]]','','g'))=ANY($1))`,
				names, film.NativeTitle).Scan(&conflict); err != nil || conflict {
				return errPreviewFilms
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO data_sources(provider_key,display_name,enabled,policy_url)
			VALUES($1,$2,true,$3)`, s.Provider, previewFilmName, previewFilmReview); err != nil {
			return err
		}
		if err := bindNewPreviewTitles(ctx, tx, s.Provider, s.Titles); err != nil {
			return err
		}
		result, err := catalogsync.ImportInTransaction(ctx, tx, s, now)
		if err != nil || result.Titles != len(s.Titles) || result.UnresolvedRelations != 0 ||
			result.ConfirmedEpisodeDateRows != 0 || result.SkippedConfirmedEpisodeDateRows != 0 ||
			result.ScheduleRevisions != 0 || result.ReleaseEvents != 0 || result.SeasonAnnouncements != 0 {
			return errPreviewFilms
		}
		if err := checkPreviewFilmBatch(ctx, tx, s); err != nil {
			return err
		}
		added = true
		return nil
	})
	if err != nil {
		return false, errPreviewFilms
	}
	return added, nil
}

func checkPreviewFilmBatch(ctx context.Context, tx pgx.Tx, s feed.Snapshot) error {
	var exact bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(
		SELECT 1 FROM data_sources d JOIN catalog_sync_state s ON s.source_id=d.id
		WHERE d.provider_key=$1 AND d.display_name=$2 AND d.policy_url=$3 AND d.enabled
			AND (SELECT count(*) FROM catalog_base_metadata WHERE source_id=d.id)=$4
			AND (SELECT count(*) FROM catalog_metadata WHERE source_id=d.id)=$4)
		AND (SELECT count(*) FROM anime_external_ids WHERE provider=$1)=$4`,
		s.Provider, previewFilmName, previewFilmReview, len(s.Titles)).Scan(&exact); err != nil || !exact {
		return errPreviewFilms
	}
	for _, film := range s.Titles {
		body, err := json.Marshal(film)
		if err != nil {
			return err
		}
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM anime_external_ids i
			JOIN data_sources d ON d.provider_key=i.provider
			JOIN anime a ON a.id=i.anime_id
			JOIN catalog_base_metadata b ON b.anime_id=a.id AND b.source_id=d.id
			JOIN catalog_metadata m ON m.anime_id=a.id AND m.source_id=d.id
			WHERE i.provider=$1 AND i.external_id=$2 AND a.id=$3 AND i.external_url IS NULL
				AND a.canonical_title=$4 AND a.native_title=$5 AND a.release_year=$6
				AND a.media_type='MOVIE' AND a.status='FINISHED' AND a.episode_count IS NULL
				AND b.payload=$7::jsonb AND m.payload=$7::jsonb)`,
			s.Provider, film.ExternalID, previewTitleID(s.Provider, film.ExternalID), film.Title,
			film.NativeTitle, film.ReleaseYear, body).Scan(&exact)
		if err != nil || !exact {
			return errPreviewFilms
		}
	}
	return nil
}
