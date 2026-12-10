package main

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
)

const alternateAdaptationProvider = "offline-preview-reviewed-alternate-adaptations"

var errPreviewAlternateAdaptations = errors.New("could not load the reviewed alternate adaptations")

func reviewedAlternateAdaptationsBatch(now time.Time) reviewedPreviewBatch {
	hunterOld, alchemistOld := 62, 51
	alternative := func(key string) []feed.Relation { return []feed.Relation{{ExternalID: key, Type: "ALTERNATIVE"}} }
	s := feed.Snapshot{Version: 1, ObservedAt: now, Provider: alternateAdaptationProvider, Titles: []feed.Title{
		{ExternalID: "hunter-1999", Title: "Hunter × Hunter (1999)", NativeTitle: "HUNTER×HUNTER", MediaType: "TV",
			Status: "FINISHED", ReleaseYear: 1999, EpisodeCount: &hunterOld,
			Synonyms: []string{"Hunter x Hunter (1999)"}, Relations: alternative("hunter-2011")},
		{ExternalID: "fullmetal-2003", Title: "Fullmetal Alchemist (2003)", NativeTitle: "鋼の錬金術師", MediaType: "TV",
			Status: "FINISHED", ReleaseYear: 2003, EpisodeCount: &alchemistOld,
			Relations: alternative("fullmetal-2009")},
	}}
	return reviewedPreviewBatch{s, "Offline preview: reviewed alternate television adaptations",
		"https://github.com/khordestan/anime-intelligence/blob/main/docs/evidence/preview-alternate-adaptations/README.md", 0}
}

func seedReviewedAlternateAdaptations(ctx context.Context, admin *pgx.Conn, now time.Time) error {
	_, err := applyReviewedPreviewBatches(ctx, admin, now, []reviewedPreviewBatch{reviewedAlternateAdaptationsBatch(now)}, errPreviewAlternateAdaptations)
	return err
}

// Retain the canonical IDs installed by the starter migration. These anchors
// get an edition-verified relation only; their own metadata stays untouched.
func reviewedAlternateAdaptationAnchors(ctx context.Context, tx pgx.Tx) ([]reviewedBatchAnchor, error) {
	return verifiedReviewedStarterAnchors(ctx, tx, []reviewedStarterEdition{
		{reviewedBatchAnchor{"hunter-2011", "10000000-0000-4000-8000-000000000005"}, "Hunter x Hunter (2011)", "HUNTER×HUNTER", 2011, 148},
		{reviewedBatchAnchor{"fullmetal-2009", "10000000-0000-4000-8000-000000000004"}, "Fullmetal Alchemist: Brotherhood", "鋼の錬金術師 FULLMETAL ALCHEMIST", 2009, 64},
	}, errPreviewAlternateAdaptations)
}

type reviewedStarterEdition struct {
	reviewedBatchAnchor
	title, native string
	year, total   int
}

func verifiedReviewedStarterAnchors(ctx context.Context, tx pgx.Tx, seeds []reviewedStarterEdition, mismatch error) ([]reviewedBatchAnchor, error) {
	anchors := make([]reviewedBatchAnchor, 0, len(seeds))
	for _, seed := range seeds {
		var exact bool
		err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM anime a
			WHERE a.id=$1 AND a.canonical_title=$2 AND a.native_title=$3 AND a.media_type='TV'
			AND a.status='FINISHED' AND a.release_year=$4 AND a.episode_count=$5
			AND NOT EXISTS (SELECT 1 FROM anime_redirects WHERE retired_id=a.id))`,
			seed.id, seed.title, seed.native, seed.year, seed.total).Scan(&exact)
		if err != nil || !exact {
			return nil, mismatch
		}
		anchors = append(anchors, seed.reviewedBatchAnchor)
	}
	return anchors, nil
}

// Only the explicitly verified alternate target may share the new title's
// native name. Canonical and alias conflicts still fail as before.
func reviewedAlternateTarget(title feed.Title, anchors []reviewedBatchAnchor) reviewedBatchAnchor {
	if len(title.Relations) == 1 && title.Relations[0].Type == "ALTERNATIVE" {
		for _, anchor := range anchors {
			if title.Relations[0].ExternalID == anchor.key {
				return anchor
			}
		}
	}
	return reviewedBatchAnchor{}
}

// Public alternative relations are directed. Record the reviewed reverse
// edge without adding an observation or rewriting the existing anchor.
func addReciprocalPreviewAlternative(ctx context.Context, tx pgx.Tx, provider string, anchor reviewedBatchAnchor, title feed.Title) error {
	tag, err := tx.Exec(ctx, `INSERT INTO anime_relations (source_anime_id,target_anime_id,relation_type,source_id,confidence)
		SELECT r.target_anime_id,r.source_anime_id,r.relation_type,r.source_id,r.confidence
		FROM data_sources d
		JOIN anime_external_ids i ON i.provider=d.provider_key AND i.external_id=$3
		JOIN anime_relations r ON r.source_id=d.id AND r.source_anime_id=i.anime_id AND r.target_anime_id=$2
		WHERE d.provider_key=$1 AND r.relation_type='ALTERNATIVE' AND r.confidence=1`,
		provider, anchor.id, title.ExternalID)
	if err != nil || tag.RowsAffected() != 1 {
		return errPreviewAlternateAdaptations
	}
	return nil
}
