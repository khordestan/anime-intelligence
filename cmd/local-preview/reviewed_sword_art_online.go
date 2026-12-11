package main

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
)

const swordArtOnlineProvider = "offline-preview-reviewed-sword-art-online"
const swordArtOnlineReview = "https://github.com/khordestan/anime-intelligence/blob/main/docs/evidence/preview-sword-art-online/README.md"

var errPreviewSwordArtOnline = errors.New("could not load the reviewed Sword Art Online editions")

func reviewedSwordArtOnlineBatch(now time.Time) reviewedPreviewBatch {
	first, second, alice, war, single := 25, 24, 24, 23, 1
	rel := func(key, kind string) []feed.Relation { return []feed.Relation{{ExternalID: key, Type: kind}} }
	s := feed.Snapshot{Version: 1, ObservedAt: now, Provider: swordArtOnlineProvider, Titles: []feed.Title{
		{ExternalID: "original-tv", Title: "Sword Art Online", NativeTitle: "ソードアート・オンライン", MediaType: "TV",
			Status: "FINISHED", ReleaseYear: 2012, SeasonNumber: 1, EpisodeCount: &first,
			Synonyms:  []string{"Sword Art Online Season 1"},
			Relations: []feed.Relation{{ExternalID: "aria", Type: "ALTERNATIVE"}, {ExternalID: "extra-edition", Type: "SIDE_STORY"}}},
		{ExternalID: "second-tv", Title: "Sword Art Online II", NativeTitle: "ソードアート・オンラインⅡ", MediaType: "TV",
			Status: "FINISHED", ReleaseYear: 2014, SeasonNumber: 2, EpisodeCount: &second,
			Synonyms:  []string{"Sword Art Online Season 2"},
			Relations: []feed.Relation{{ExternalID: "original-tv", Type: "PREQUEL"}, {ExternalID: "ordinal-scale", Type: "SIDE_STORY"}, {ExternalID: "debriefing", Type: "SIDE_STORY"}}},
		// The production team describes Alicization as one four-cour arc.
		// The two named release editions each have a separate #1–finale sequence.
		{ExternalID: "alicization", Title: "Sword Art Online: Alicization", NativeTitle: "ソードアート・オンライン アリシゼーション",
			MediaType: "TV", Status: "FINISHED", ReleaseYear: 2018, SeasonNumber: 3, PartNumber: 1,
			EpisodeCount: &alice, Relations: rel("second-tv", "PREQUEL"),
			Synonyms: []string{"Sword Art Online Season 3 Part 1"}},
		{ExternalID: "war-of-underworld", Title: "Sword Art Online: Alicization - War of Underworld",
			NativeTitle: "ソードアート・オンライン アリシゼーション War of Underworld",
			MediaType:   "TV", Status: "FINISHED", ReleaseYear: 2019, SeasonNumber: 3, PartNumber: 2,
			EpisodeCount: &war, Relations: rel("alicization", "PREQUEL"),
			Synonyms: []string{"Sword Art Online Season 3 Part 2"}},
		{ExternalID: "extra-edition", Title: "Sword Art Online: Extra Edition", NativeTitle: "ソードアート・オンライン Extra Edition",
			MediaType: "SPECIAL", Status: "FINISHED", ReleaseYear: 2013, EpisodeCount: &single, Relations: rel("original-tv", "PARENT")},
		{ExternalID: "debriefing", Title: "Sword Art Online II: Debriefing", NativeTitle: "ソードアート・オンラインⅡ デブリーフィング",
			MediaType: "SPECIAL", Status: "FINISHED", ReleaseYear: 2014, EpisodeCount: &single, Relations: rel("second-tv", "SUMMARY")},
		{ExternalID: "ordinal-scale", Title: "Sword Art Online the Movie: Ordinal Scale", NativeTitle: "劇場版 ソードアート・オンライン -オーディナル・スケール-",
			MediaType: "MOVIE", Status: "FINISHED", ReleaseYear: 2017, Relations: rel("second-tv", "PARENT")},
		{ExternalID: "aria", Title: "Sword Art Online the Movie: Progressive - Aria of a Starless Night", NativeTitle: "劇場版 ソードアート・オンライン -プログレッシブ- 星なき夜のアリア",
			MediaType: "MOVIE", Status: "FINISHED", ReleaseYear: 2021, Relations: rel("original-tv", "ALTERNATIVE")},
		{ExternalID: "scherzo", Title: "Sword Art Online the Movie: Progressive - Scherzo of Deep Night", NativeTitle: "劇場版 ソードアート・オンライン -プログレッシブ- 冥き夕闇のスケルツォ",
			MediaType: "MOVIE", Status: "FINISHED", ReleaseYear: 2022, Relations: rel("aria", "PREQUEL")},
	}}
	return reviewedPreviewBatch{s, "Offline preview: reviewed Sword Art Online TV, films and specials", swordArtOnlineReview, 0}
}

func seedReviewedSwordArtOnline(ctx context.Context, admin *pgx.Conn, now time.Time) error {
	_, err := applyReviewedPreviewBatches(ctx, admin, now, []reviewedPreviewBatch{reviewedSwordArtOnlineBatch(now)}, errPreviewSwordArtOnline)
	return err
}
