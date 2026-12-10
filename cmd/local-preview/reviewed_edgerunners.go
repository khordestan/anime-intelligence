package main

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
)

const edgerunnersPreviewProvider = "offline-preview-reviewed-edgerunners"
const edgerunnersOriginalDaySource = "https://www.cdprojekt.com/en/wp-content/uploads-en/2023/03/management-board-report-on-cd-projekt-group-activities-in-2022-1.pdf#page=30"
const edgerunnersFollowupDaySource = "https://press.cdprojektred.com/en/news/1876/edgerunners-2-update-announced-for-cyberpunk-2077"

var errPreviewEdgerunners = errors.New("could not load the reviewed Cyberpunk: Edgerunners editions")

func reviewedEdgerunnersBatch(now time.Time) reviewedPreviewBatch {
	total := 10
	batchDays := func(day, source string) []feed.ConfirmedEpisodeDate {
		days := make([]feed.ConfirmedEpisodeDate, total)
		for index := range days {
			days[index] = feed.ConfirmedEpisodeDate{Number: index + 1, Date: day, Reference: source}
		}
		return days
	}
	s := feed.Snapshot{Version: 1, ObservedAt: now, Provider: edgerunnersPreviewProvider, Titles: []feed.Title{
		{ExternalID: "original-2022", Title: "Cyberpunk: Edgerunners", NativeTitle: "サイバーパンク: エッジランナーズ", MediaType: "ONA",
			Status: "FINISHED", ReleaseYear: 2022, EpisodeCount: &total, Genres: []string{"Action", "Sci-Fi"},
			ConfirmedEpisodeDates: batchDays("2022-09-13", edgerunnersOriginalDaySource)},
		{ExternalID: "followup-2026", Title: "Cyberpunk: Edgerunners 2", NativeTitle: "サイバーパンク: エッジランナーズ2", MediaType: "ONA",
			Status: "FINISHED", ReleaseYear: 2026, EpisodeCount: &total, Genres: []string{"Action", "Sci-Fi"},
			ConfirmedEpisodeDates: batchDays("2026-10-20", edgerunnersFollowupDaySource),
			// The publisher's second installment is a standalone story. Relate
			// the catalog editions in publication order without a season number
			// or a claim about the order of events in the story.
			Relations: []feed.Relation{{ExternalID: "original-2022", Type: "PREQUEL"}}},
	}}
	return reviewedPreviewBatch{s, "Offline preview: reviewed Cyberpunk Edgerunners releases",
		"https://github.com/khordestan/anime-intelligence/blob/main/docs/evidence/preview-edgerunners/README.md", 20}
}

func seedReviewedEdgerunners(ctx context.Context, admin *pgx.Conn, now time.Time) error {
	_, err := applyReviewedPreviewBatches(ctx, admin, now, []reviewedPreviewBatch{reviewedEdgerunnersBatch(now)}, errPreviewEdgerunners)
	return err
}
