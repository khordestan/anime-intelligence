package main

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
)

const danmachiProvider = "offline-preview-reviewed-danmachi"
const danmachiName = "Offline preview: reviewed DanMachi editions"
const danmachiReview = "https://github.com/khordestan/anime-intelligence/blob/main/docs/evidence/preview-danmachi/README.md"
const danmachiTitle = "Is It Wrong to Try to Pick Up Girls in a Dungeon?"
const danmachiNative = "ダンジョンに出会いを求めるのは間違っているだろうか"
const danmachiOriginalID = "33100000-0000-4000-8000-000000000004"

var errPreviewDanmachi = errors.New("could not load the reviewed DanMachi editions")

func danmachiSnapshot(now time.Time) feed.Snapshot {
	s := feed.Snapshot{Version: 1, ObservedAt: now, Provider: danmachiProvider}
	for _, edition := range []struct {
		num, previous, native string
		season                int32
		year, total           int
		genres                []string
	}{
		{"2", "1", "Ⅱ", 2, 2019, 12, []string{"Action", "Fantasy"}},
		{"3", "2", "Ⅲ", 3, 2020, 12, []string{"Adventure", "Fantasy"}},
		{"4", "3", "Ⅳ", 4, 2022, 22, []string{"Adventure", "Fantasy"}},
		{"5", "4", "Ⅴ", 5, 2024, 15, []string{"Action", "Fantasy"}},
	} {
		total := edition.total
		s.Titles = append(s.Titles, feed.Title{
			ExternalID: "season-" + edition.num, Title: danmachiTitle + " Season " + edition.num,
			NativeTitle: danmachiNative + edition.native, MediaType: "TV", Status: "FINISHED",
			ReleaseYear: edition.year, SeasonNumber: edition.season, EpisodeCount: &total, Genres: edition.genres,
			Synonyms:  []string{"DanMachi Season " + edition.num},
			Relations: []feed.Relation{{ExternalID: "season-" + edition.previous, Type: "PREQUEL"}},
		})
	}
	oratoriaTotal := 12
	s.Titles = append(s.Titles,
		feed.Title{
			ExternalID: "season-6", Title: danmachiTitle + " Season 6", NativeTitle: danmachiNative + "Ⅵ",
			// The production announcement does not give a format, year,
			// episode count or premiere date.
			MediaType: "UNKNOWN", Status: "ANNOUNCED", SeasonNumber: 6,
			Synonyms:  []string{"DanMachi Season 6"},
			Relations: []feed.Relation{{ExternalID: "season-5", Type: "PREQUEL"}},
		},
		feed.Title{
			ExternalID: "sword-oratoria-tv", Title: "Sword Oratoria: " + danmachiTitle + " On the Side",
			NativeTitle: danmachiNative + "外伝 ソード・オラトリア",
			MediaType:   "TV", Status: "FINISHED", ReleaseYear: 2017, EpisodeCount: &oratoriaTotal,
			Genres: []string{"Adventure", "Fantasy"}, Synonyms: []string{"DanMachi: Sword Oratoria"},
			// A side story is not a numbered sequel and is not included in
			// the explicit prequel/sequel chain.
			Relations: []feed.Relation{{ExternalID: "season-1", Type: "PARENT"}},
		})
	return s
}

func seedPreviewDanmachi(ctx context.Context, admin *pgx.Conn, now time.Time) error {
	_, err := addPreviewDanmachi(ctx, admin, now)
	return err
}

func addPreviewDanmachi(ctx context.Context, admin *pgx.Conn, now time.Time) (bool, error) {
	s := danmachiSnapshot(now)
	pending := reviewedPreviewBatch{s, danmachiName, danmachiReview, 0}
	added := false
	err := pgx.BeginFunc(ctx, admin, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(742019684)"); err != nil {
			return err
		}
		var anchor string
		err := tx.QueryRow(ctx, `SELECT a.id::text FROM anime a
			JOIN anime_external_ids x ON x.anime_id=a.id JOIN data_sources d ON d.provider_key=x.provider
			JOIN catalog_metadata m ON m.anime_id=a.id AND m.source_id=d.id
			WHERE a.id=$1 AND a.canonical_title=$2 AND a.media_type='TV' AND a.release_year=2015
			AND a.episode_count=13 AND a.status='FINISHED' AND x.provider='editorial-setting-s1' AND x.external_id='danmachi-s1'
			AND m.payload->>'seasonNumber'='1' AND d.enabled`, danmachiOriginalID, danmachiTitle).Scan(&anchor)
		if err != nil || anchor != danmachiOriginalID {
			return errPreviewDanmachi
		}
		exactAnchor := reviewedBatchAnchor{"season-1", anchor}
		var present, mapped bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM data_sources WHERE provider_key=$1),
		    EXISTS(SELECT 1 FROM anime_external_ids WHERE provider=$1)`,
			s.Provider).Scan(&present, &mapped); err != nil {
			return err
		}
		if present {
			return checkReviewedPreviewBatch(ctx, tx, pending, exactAnchor)
		}
		if mapped {
			return errPreviewDanmachi
		}
		for _, t := range s.Titles {
			if err := checkNewReviewedIdentity(ctx, tx, s.Provider, t); err != nil {
				return err
			}
		}
		// Add only the relation anchor, not a second catalog metadata
		// observation for the original edition.
		if _, err := tx.Exec(ctx, `INSERT INTO anime_external_ids(anime_id,provider,external_id)
			VALUES($1,$2,'season-1')`, anchor, s.Provider); err != nil {
			return err
		}
		if err := installNewPreviewSnapshot(ctx, tx, s, now, danmachiName, danmachiReview, 0); err != nil {
			return err
		}
		if err := checkReviewedPreviewBatch(ctx, tx, pending, exactAnchor); err != nil {
			return err
		}
		added = true
		return nil
	})
	if err != nil {
		return false, errPreviewDanmachi
	}
	return added, nil
}
