package main

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/premiere"
)

const numberedSeasonsProvider = "offline-preview-reviewed-numbered-seasons"
const numberedSeasonsName = "Offline preview: reviewed Wistoria, Mashle and Log Horizon seasons"
const numberedSeasonsReview = "https://github.com/khordestan/anime-intelligence/blob/main/docs/evidence/preview-numbered-seasons/README.md"
const wistoriaSeasonNews = "https://www.wistoria-anime.com/news-archive/610/"
const mashleSeasonNews = "https://www.aniplex.co.jp/lineup/mashle-3rd/"

var errNumberedSeasons = errors.New("could not link the reviewed Wistoria, Mashle and Log Horizon seasons")

type numberedSeasonAnchor struct {
	key, id, provider, originalKey, title string
	year, total                           int
}

func numberedSeasonAnchors() []numberedSeasonAnchor {
	return []numberedSeasonAnchor{
		{"wistoria-s1", "33100000-0000-4000-8000-000000000001", "editorial-setting-s1", "wistoria-s1", "Wistoria: Wand and Sword", 2024, 12},
		{"mashle-s1", "33100000-0000-4000-8000-000000000002", "editorial-setting-s1", "mashle-s1", "Mashle: Magic and Muscles", 2023, 12},
		{"log-horizon-s1", previewTitleID("offline-preview-leveling-cases", "log-horizon-s1").String(), "offline-preview-leveling-cases", "log-horizon-s1", "Log Horizon", 2013, 25},
	}
}

func numberedSeasonsSnapshot(now time.Time) feed.Snapshot {
	wistoria, mashle, logTwo, logThree := 12, 12, 25, 12
	prequel := func(key string) []feed.Relation { return []feed.Relation{{ExternalID: key, Type: "PREQUEL"}} }
	return feed.Snapshot{Version: 1, ObservedAt: now, Provider: numberedSeasonsProvider, Titles: []feed.Title{
		{ExternalID: "wistoria-s2", Title: "Wistoria: Wand and Sword Season 2", NativeTitle: "杖と剣のウィストリア Season2",
			MediaType: "TV", Status: "FINISHED", ReleaseYear: 2026, SeasonNumber: 2, EpisodeCount: &wistoria,
			Genres: []string{"Action", "Fantasy"}, Relations: prequel("wistoria-s1"),
			// Publisher #24 is the 12th regular episode of this edition.
			ConfirmedEpisodeDates: []feed.ConfirmedEpisodeDate{{Number: 12, Date: "2026-06-28", Reference: wistoriaSeasonNews}}},
		{ExternalID: "wistoria-s3", Title: "Wistoria: Wand and Sword Season 3", NativeTitle: "杖と剣のウィストリア Season3",
			MediaType: "TV", Status: "ANNOUNCED", SeasonNumber: 3, Relations: prequel("wistoria-s2")},
		{ExternalID: "mashle-s2", Title: "Mashle: Magic and Muscles Season 2", NativeTitle: "マッシュル-MASHLE- 神覚者候補選抜試験編",
			MediaType: "TV", Status: "FINISHED", ReleaseYear: 2024, SeasonNumber: 2, EpisodeCount: &mashle,
			Genres: []string{"Action", "Comedy", "Fantasy"}, Synonyms: []string{"Mashle: The Divine Visionary Candidate Exam Arc"}, Relations: prequel("mashle-s1")},
		{ExternalID: "mashle-s3", Title: "Mashle: Magic and Muscles Season 3", NativeTitle: "マッシュル-MASHLE- 三魔対争神覚者最終試験編",
			MediaType: "TV", Status: "ANNOUNCED", ReleaseYear: 2027, SeasonNumber: 3, Relations: prequel("mashle-s2"),
			// The source headlines January 9 but uses Japanese broadcast
			// notation 24:00. A date without that context could be read as
			// a different civil day. Keep only the unambiguous month here.
			PremierePlan: &premiere.Plan{Period: "2027-01", Reference: mashleSeasonNews}},
		{ExternalID: "log-horizon-s2", Title: "Log Horizon Season 2", NativeTitle: "ログ・ホライズン 第2シリーズ",
			MediaType: "TV", Status: "FINISHED", ReleaseYear: 2014, SeasonNumber: 2, EpisodeCount: &logTwo, Relations: prequel("log-horizon-s1")},
		{ExternalID: "log-horizon-s3", Title: "Log Horizon: Destruction of the Round Table", NativeTitle: "ログ・ホライズン 円卓崩壊",
			MediaType: "TV", Status: "FINISHED", ReleaseYear: 2021, SeasonNumber: 3, EpisodeCount: &logThree,
			Synonyms: []string{"Log Horizon Season 3"}, Relations: prequel("log-horizon-s2")},
	}}
}

// This fresh-only pack links already reviewed originals without adding any
// metadata snapshots for them. A cross-franchise collision aborts the pack.
func seedNumberedSeasons(ctx context.Context, admin *pgx.Conn, now time.Time) error {
	s := numberedSeasonsSnapshot(now)
	err := pgx.BeginFunc(ctx, admin, func(tx pgx.Tx) error {
		anchors := make([]reviewedBatchAnchor, 0, 3)
		for _, a := range numberedSeasonAnchors() {
			var ok bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM anime a
			    JOIN anime_external_ids x ON x.anime_id=a.id JOIN data_sources d ON d.provider_key=x.provider
			    JOIN catalog_metadata m ON m.anime_id=a.id AND m.source_id=d.id
			    WHERE a.id=$1 AND a.canonical_title=$2 AND a.media_type='TV' AND a.release_year=$3
			    AND a.episode_count=$4 AND a.status='FINISHED' AND x.provider=$5 AND x.external_id=$6
			    AND m.payload->>'seasonNumber'='1' AND d.enabled)`,
				a.id, a.title, a.year, a.total, a.provider, a.originalKey).Scan(&ok); err != nil || !ok {
				return errNumberedSeasons
			}
			anchors = append(anchors, reviewedBatchAnchor{a.key, a.id})
		}
		for _, title := range s.Titles {
			if err := checkNewReviewedIdentity(ctx, tx, s.Provider, title); err != nil {
				return err
			}
		}
		for _, a := range anchors {
			if _, err := tx.Exec(ctx, "INSERT INTO anime_external_ids(anime_id,provider,external_id) VALUES($1,$2,$3)", a.id, s.Provider, a.key); err != nil {
				return err
			}
		}
		if err := installNewPreviewSnapshot(ctx, tx, s, now, numberedSeasonsName, numberedSeasonsReview, 1); err != nil {
			return err
		}
		return checkReviewedPreviewBatch(ctx, tx, reviewedPreviewBatch{s, numberedSeasonsName, numberedSeasonsReview, 1}, anchors...)
	})
	if err != nil {
		return errNumberedSeasons
	}
	return nil
}
