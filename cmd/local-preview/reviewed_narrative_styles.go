package main

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/platform/curation"
)

type narrativeStyleEdition struct {
	id, provider, key, title, source string
	year, total, season              int
	features                         []string
	anchor                           bool
}

// Keep source and feature evidence on the original reviewed TV edition.
// Unmapped starters require the exact original year and total. Overlord is
// the only reviewed starter with a provider mapping but no provider metadata:
// the fantasy catalog links its existing row without rewriting it.
func seedReviewedNarrativeStyles(ctx context.Context, admin, curator *pgx.Conn, now time.Time) error {
	failure := errors.New("could not load exact reviewed narrative styles")
	reviews := []narrativeStyleEdition{
		{"10000000-0000-4000-8000-000000000003", "", "", "Death Note",
			"https://www.ntv.co.jp/english/pc/2011/03/death-note-1.html", 2006, 37, 0,
			[]string{"protagonist.hidden_identity", "protagonist.morally_ambiguous"}, false},
		{"10000000-0000-4000-8000-000000000007", "", "", "Steins;Gate",
			"https://kadokawa-animation.jp/lineup/steinsgate", 2011, 24, 0, []string{"narrative.conspiracy"}, false},
		{previewTitleID(reviewedTVProvider, "C12499").String(), reviewedTVProvider, "C12499", "Code Geass: Lelouch of the Rebellion",
			"https://geass.jp/first/story_04.html", 2006, 25, 0, []string{"protagonist.hidden_identity"}, false},
		{previewTitleID(broadcasterProvider, "monster-original-tv").String(), broadcasterProvider, "monster-original-tv", "Monster",
			"https://www.ntv.co.jp/english/pc/2011/02/monster.html", 2004, 74, 0, []string{"narrative.mystery", "narrative.psychological"}, false},
		{previewTitleID(broadcasterProvider, "berserk-original-tv").String(), broadcasterProvider, "berserk-original-tv", "Berserk (1997)",
			"https://www.vap.co.jp/berserk/story.html", 1997, 25, 0, []string{"world.dark_fantasy"}, false},
		{overlordOriginalID, overlordPreviewProvider, overlordOriginalKey, "Overlord",
			"https://overlord-anime.com/_season1/introduction.html", 2015, 13, 1,
			[]string{"power.magic", "protagonist.overpowered", "world.dark_fantasy"}, true},
		{previewTitleID(eminencePreviewProvider, "season-1").String(), eminencePreviewProvider, "season-1", "The Eminence in Shadow",
			"https://shadow-garden.jp/1st/story/", 2022, 20, 1,
			[]string{"power.magic", "protagonist.hidden_identity", "protagonist.overpowered"}, false},
		{titanOriginalID, titanProvider, titanOriginalKey, "Attack on Titan",
			"https://www.shingeki.tv/season1/story/", 2013, 25, 1, []string{"theme.survival"}, false},
	}
	snapshot := curation.Snapshot{Version: 1, ObservedAt: now}
	positive, confidence := 1.0, 0.95
	for _, row := range reviews {
		var id string
		err := admin.QueryRow(ctx, `SELECT a.id::text FROM anime a
			WHERE a.id=$1 AND a.canonical_title=$4 AND a.media_type='TV' AND a.release_year=$5 AND a.episode_count=$6
			AND (
				($2='' AND NOT EXISTS (SELECT 1 FROM anime_external_ids x WHERE x.anime_id=a.id)
				       AND NOT EXISTS (SELECT 1 FROM catalog_metadata m WHERE m.anime_id=a.id))
				OR ($9 AND EXISTS (
					SELECT 1 FROM anime_external_ids x JOIN data_sources d ON d.provider_key=x.provider
					WHERE x.anime_id=a.id AND x.provider=$2 AND x.external_id=$3 AND x.external_url IS NULL AND d.enabled)
					AND NOT EXISTS (SELECT 1 FROM catalog_metadata m WHERE m.anime_id=a.id))
				OR ($2<>'' AND NOT $9 AND EXISTS (
					SELECT 1 FROM anime_external_ids x JOIN data_sources d ON d.provider_key=x.provider
					JOIN catalog_metadata m ON m.anime_id=x.anime_id AND m.source_id=d.id
					WHERE x.anime_id=a.id AND x.provider=$2 AND x.external_id=$3 AND d.enabled
					AND COALESCE((m.payload->>'seasonNumber')::int,0)=$7))
			)
			AND NOT EXISTS (SELECT 1 FROM anime_redirects WHERE retired_id=a.id)
			AND NOT EXISTS (
				SELECT 1 FROM anime_feature_observations o JOIN anime_features f ON f.id=o.feature_id
				WHERE o.anime_id=a.id AND f.feature_key=ANY($8::text[]))`,
			row.id, row.provider, row.key, row.title, row.year, row.total, row.season, row.features, row.anchor).Scan(&id)
		if err != nil {
			return failure
		}
		for _, feature := range row.features {
			snapshot.Records = append(snapshot.Records, curation.Record{
				AnimeID: id, FeatureKey: feature, Value: &positive, Confidence: &confidence,
				Reference: row.source, PublishReference: true,
			})
		}
	}
	// Only the already restricted curator writes, in a single transaction.
	result, err := curation.Apply(ctx, curator, snapshot, now)
	if err != nil || result.Inserted != len(snapshot.Records) {
		return failure
	}
	return nil
}
