package main

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
)

const fireForcePreviewProvider = "offline-preview-reviewed-fire-force"
const drStonePreviewProvider = "offline-preview-reviewed-dr-stone"
const recentFranchiseReview = "https://github.com/khordestan/anime-intelligence/blob/main/docs/evidence/preview-recent-franchises/README.md"
const drStoneFinaleDaySource = "https://dr-stone.jp/news/6340/"

var errPreviewRecentFranchises = errors.New("could not load the reviewed Fire Force and Dr. Stone editions")

func reviewedRecentFranchiseBatches(now time.Time) []reviewedPreviewBatch {
	prequel := func(key string) []feed.Relation { return []feed.Relation{{ExternalID: key, Type: "PREQUEL"}} }
	fireOne, fireTwo, fireThree := 24, 24, 25
	fire := feed.Snapshot{Version: 1, ObservedAt: now, Provider: fireForcePreviewProvider, Titles: []feed.Title{
		{ExternalID: "season-1", Title: "Fire Force", NativeTitle: "炎炎ノ消防隊",
			MediaType: "TV", Status: "FINISHED", ReleaseYear: 2019, SeasonNumber: 1, EpisodeCount: &fireOne,
			Synonyms: []string{"Enen no Shouboutai", "Fire Force Season 1"}},
		{ExternalID: "season-2", Title: "Fire Force Season 2", NativeTitle: "炎炎ノ消防隊 弐ノ章",
			MediaType: "TV", Status: "FINISHED", ReleaseYear: 2020, SeasonNumber: 2, EpisodeCount: &fireTwo,
			Synonyms: []string{"Enen no Shouboutai: Ni no Shou"}, Relations: prequel("season-1")},
		// Season three's two cours share the same 1–25 sequence.
		{ExternalID: "season-3", Title: "Fire Force Season 3", NativeTitle: "炎炎ノ消防隊 参ノ章",
			MediaType: "TV", Status: "FINISHED", ReleaseYear: 2025, SeasonNumber: 3, EpisodeCount: &fireThree,
			Synonyms: []string{"Enen no Shouboutai: San no Shou"}, Relations: prequel("season-2")},
	}}
	stoneOne, stoneTwo, ryusui, stoneThree, stoneFour := 24, 11, 1, 22, 37
	stone := feed.Snapshot{Version: 1, ObservedAt: now, Provider: drStonePreviewProvider, Titles: []feed.Title{
		{ExternalID: "season-1", Title: "Dr. Stone", NativeTitle: "Ｄｒ．ＳＴＯＮＥ",
			MediaType: "TV", Status: "FINISHED", ReleaseYear: 2019, SeasonNumber: 1, EpisodeCount: &stoneOne,
			Synonyms: []string{"Dr. Stone Season 1", "ドクターストーン"}},
		{ExternalID: "season-2", Title: "Dr. Stone: Stone Wars", NativeTitle: "Ｄｒ．ＳＴＯＮＥ 第2期",
			MediaType: "TV", Status: "FINISHED", ReleaseYear: 2021, SeasonNumber: 2, EpisodeCount: &stoneTwo,
			Synonyms: []string{"Dr. Stone Season 2"}, Relations: prequel("season-1")},
		// Ryusui continues Stone Wars, but is a single TV special, not
		// part of New World's regular 1–22 episode sequence.
		{ExternalID: "ryusui", Title: "Dr. Stone: Ryusui", NativeTitle: "Ｄｒ．ＳＴＯＮＥ 龍水",
			MediaType: "SPECIAL", Status: "FINISHED", ReleaseYear: 2022, EpisodeCount: &ryusui,
			Relations: prequel("season-2")},
		{ExternalID: "season-3", Title: "Dr. Stone: New World", NativeTitle: "Ｄｒ．ＳＴＯＮＥ NEW WORLD",
			MediaType: "TV", Status: "FINISHED", ReleaseYear: 2023, SeasonNumber: 3, EpisodeCount: &stoneThree,
			Synonyms: []string{"Dr. Stone Season 3"}, Relations: prequel("ryusui")},
		{ExternalID: "season-4", Title: "Dr. Stone: Science Future", NativeTitle: "Ｄｒ．ＳＴＯＮＥ SCIENCE FUTURE",
			MediaType: "TV", Status: "FINISHED", ReleaseYear: 2025, SeasonNumber: 4, EpisodeCount: &stoneFour,
			Synonyms: []string{"Dr. Stone Season 4"}, Relations: prequel("season-3"),
			ConfirmedEpisodeDates: []feed.ConfirmedEpisodeDate{{Number: 37, Date: "2026-06-25", Reference: drStoneFinaleDaySource}}},
		// Production is announced, but not a season number, year, format
		// or premiere. Do not copy metadata from Science Future.
		{ExternalID: "terraforming", Title: "Dr. Stone: Terraforming", NativeTitle: "Ｄｒ．ＳＴＯＮＥ TERRAFORMING",
			MediaType: "UNKNOWN", Status: "ANNOUNCED", Relations: prequel("season-4")},
	}}
	return []reviewedPreviewBatch{
		{fire, "Offline preview: reviewed Fire Force seasons", recentFranchiseReview + "#fire-force", 0},
		{stone, "Offline preview: reviewed Dr. Stone editions", recentFranchiseReview + "#dr-stone", 1},
	}
}

func seedReviewedRecentFranchises(ctx context.Context, admin *pgx.Conn, now time.Time) error {
	batches := reviewedRecentFranchiseBatches(now)
	for i, b := range batches {
		snapshot, err := withPreviewContinuationGenres(b.snapshot)
		if err != nil {
			return err
		}
		batches[i].snapshot = snapshot
	}
	_, err := applyReviewedPreviewBatches(ctx, admin, now, batches, errPreviewRecentFranchises)
	return err
}
