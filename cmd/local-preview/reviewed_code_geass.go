package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
)

const codeGeassPreviewProvider = "offline-preview-reviewed-code-geass"
const codeGeassOriginalKey = "original-tv"
const codeGeassReview = "https://github.com/khordestan/anime-intelligence/blob/main/docs/evidence/preview-code-geass/README.md"

var errPreviewCodeGeass = errors.New("could not load the reviewed Code Geass editions: television identity or edition scope did not match")

func reviewedCodeGeassBatch(now time.Time) reviewedPreviewBatch {
	link := func(key, kind string) []feed.Relation { return []feed.Relation{{ExternalID: key, Type: kind}} }
	s := feed.Snapshot{Version: 1, ObservedAt: now, Provider: codeGeassPreviewProvider, Titles: []feed.Title{
		{ExternalID: "initiation", Title: "Code Geass: Lelouch of the Rebellion I - Initiation",
			NativeTitle: "コードギアス 反逆のルルーシュ I 興道", MediaType: "MOVIE", Status: "FINISHED", ReleaseYear: 2017,
			Relations: link(codeGeassOriginalKey, "ALTERNATIVE")},
		{ExternalID: "transgression", Title: "Code Geass: Lelouch of the Rebellion II - Transgression",
			NativeTitle: "コードギアス 反逆のルルーシュ II 叛道", MediaType: "MOVIE", Status: "FINISHED", ReleaseYear: 2018,
			Relations: link("initiation", "PREQUEL")},
		{ExternalID: "glorification", Title: "Code Geass: Lelouch of the Rebellion III - Glorification",
			NativeTitle: "コードギアス 反逆のルルーシュ III 皇道", MediaType: "MOVIE", Status: "FINISHED", ReleaseYear: 2018,
			Relations: link("transgression", "PREQUEL")},
		{ExternalID: "resurrection", Title: "Code Geass: Lelouch of the Re;surrection",
			NativeTitle: "コードギアス 復活のルルーシュ", MediaType: "MOVIE", Status: "FINISHED", ReleaseYear: 2019,
			Synonyms: []string{"Code Geass: Lelouch of the Resurrection"}, Relations: link("glorification", "PREQUEL")},
	}}
	for act, numeral := range []string{"1", "2", "3", "Final"} {
		key := fmt.Sprintf("roze-act-%d", act+1)
		label := "Act " + numeral
		native := fmt.Sprintf("第%d幕", act+1)
		if act == 3 {
			label, native = "Final Act", "最終幕"
		}
		item := feed.Title{ExternalID: key, Title: "Code Geass: Rozé of the Recapture - " + label,
			NativeTitle: "コードギアス 奪還のロゼ " + native, MediaType: "MOVIE", Status: "FINISHED", ReleaseYear: 2024}
		if act > 0 {
			item.Relations = link(fmt.Sprintf("roze-act-%d", act), "PREQUEL")
		}
		s.Titles = append(s.Titles, item)
	}
	twelve := 12
	s.Titles = append(s.Titles, feed.Title{ExternalID: "roze-online", Title: "Code Geass: Rozé of the Recapture",
		NativeTitle: "コードギアス 奪還のロゼ", MediaType: "ONA", Status: "FINISHED", ReleaseYear: 2024, EpisodeCount: &twelve,
		Synonyms: []string{"Code Geass: Roze of the Recapture"},
		// A navigation link into the theatrical cut, not an episode mapping.
		Relations: link("roze-act-1", "ALTERNATIVE")})
	return reviewedPreviewBatch{s, "Offline preview: reviewed Code Geass theatrical and online editions", codeGeassReview, 0}
}

func codeGeassTVAnchor(ctx context.Context, tx pgx.Tx) ([]reviewedBatchAnchor, error) {
	const key = "C12499"
	id := previewTitleID(reviewedTVProvider, key).String()
	var exact bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (
	SELECT 1 FROM anime a
	JOIN anime_external_ids i ON i.anime_id=a.id
	JOIN data_sources s ON s.provider_key=i.provider
	JOIN catalog_metadata m ON m.source_id=s.id AND m.anime_id=a.id
	WHERE i.provider=$1 AND i.external_id=$2 AND a.id=$3 AND s.enabled
	  AND a.canonical_title='Code Geass: Lelouch of the Rebellion'
	  AND a.native_title='コードギアス 反逆のルルーシュ'
	  AND a.media_type='TV' AND a.status='UNKNOWN' AND a.release_year=2006 AND a.episode_count=25
	  AND NOT (m.payload ? 'seasonNumber' OR m.payload ? 'partNumber')
	  AND NOT EXISTS (SELECT 1 FROM anime_redirects WHERE retired_id=a.id)
	)`, reviewedTVProvider, key, id).Scan(&exact)
	if err != nil || !exact {
		return nil, errPreviewCodeGeass
	}
	return []reviewedBatchAnchor{{codeGeassOriginalKey, id}}, nil
}

func seedReviewedCodeGeass(ctx context.Context, admin *pgx.Conn, now time.Time) error {
	_, err := applyReviewedPreviewBatches(ctx, admin, now, []reviewedPreviewBatch{reviewedCodeGeassBatch(now)}, errPreviewCodeGeass)
	return err
}
