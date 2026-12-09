package main

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
	"github.com/khordestan/anime-intelligence/internal/platform/curation"
)

const overgearedProvider = "offline-preview-reviewed-overgeared"
const overgearedKey = "overgeared-tv-2026"
const overgearedReview = "https://github.com/khordestan/anime-intelligence/blob/main/docs/evidence/preview-overgeared/README.md"
const overgearedStyleSource = "https://tempal-anime.net/introduction/"

func seedPreviewOvergeared(ctx context.Context, admin, curator *pgx.Conn, now time.Time) error {
	total := 12
	snapshot := feed.Snapshot{Version: 1, Provider: overgearedProvider, ObservedAt: now, Titles: []feed.Title{{
		ExternalID: overgearedKey, Title: "Overgeared", NativeTitle: "テムパル～アイテムの力～",
		MediaType: "TV", SeasonNumber: 1, ReleaseYear: 2026, Status: "UNKNOWN", EpisodeCount: &total,
		Synonyms: []string{"Tempal: Item no Chikara", "Tempal: The Power of Items"},
		// Retrospective distributor days, not the later TV plans, subtitled
		// availability, a finish status, or a guessed weekly schedule.
		ConfirmedEpisodeDates: []feed.ConfirmedEpisodeDate{
			{Number: 10, Date: "2026-11-29", Reference: "https://www.crunchyroll.com/watch/GE00384237ENUS/perfect-metal"},
			{Number: 11, Date: "2026-12-06", Reference: "https://www.crunchyroll.com/watch/GE00384238TEIN/cursed-pope"},
		},
	}}}
	if err := seedNewPreviewSnapshot(ctx, admin, snapshot, now, "Offline preview: reviewed Overgeared TV edition", overgearedReview, 2); err != nil {
		return err
	}
	positive := 1.0
	id := previewTitleID(overgearedProvider, overgearedKey).String()
	styles := curation.Snapshot{Version: 1, ObservedAt: now, Records: []curation.Record{
		{AnimeID: id, FeatureKey: generalLeveling, Value: &positive, Confidence: &positive, Reference: overgearedStyleSource, PublishReference: true},
		{AnimeID: id, FeatureKey: insideLeveling, Value: &positive, Confidence: &positive, Reference: overgearedStyleSource, PublishReference: true},
	}}
	result, err := curation.Apply(ctx, curator, styles, now)
	if err != nil || result.Inserted != len(styles.Records) {
		return errors.New("could not load exact reviewed Overgeared styles")
	}
	return nil
}
