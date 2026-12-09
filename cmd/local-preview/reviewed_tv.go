package main

import (
	"context"
	"errors"
	"io"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
)

const reviewedTVProvider = "offline-preview-reviewed-tv"
const reviewedTVFixture = "docs/evidence/preview-tv/catalog.json"

func decodeReviewedTV(input io.Reader, now time.Time) (feed.Snapshot, error) {
	// Exact regular-TV scopes only. In particular MADB C9604 is the partial
	// broadcast of Cowboy Bebop and not interchangeable with C12663.
	allowed := map[string]bool{"C10296": true, "C10997": true, "C12499": true,
		"C15838": true, "C12663": true, "C8806": true, "C9249": true}
	s, err := feed.Decode(input, now)
	if err != nil || s.Provider != reviewedTVProvider || len(s.Titles) != len(allowed) {
		return feed.Snapshot{}, errors.New("invalid reviewed TV preview catalog")
	}
	for _, title := range s.Titles {
		if !allowed[title.ExternalID] || title.MediaType != "TV" || title.Status != "UNKNOWN" ||
			title.EpisodeCount == nil || *title.EpisodeCount < 1 || title.ReleaseYear == 0 ||
			len(title.Episodes) != 0 || len(title.ConfirmedEpisodeDates) != 0 || len(title.Relations) != 0 {
			return feed.Snapshot{}, errors.New("invalid reviewed TV preview title")
		}
	}
	return s, nil
}

func seedReviewedTV(ctx context.Context, admin *pgx.Conn, now time.Time) error {
	file, err := os.Open(reviewedTVFixture)
	if err != nil {
		return errors.New("could not open the reviewed TV preview catalog")
	}
	defer file.Close()
	s, err := decodeReviewedTV(file, now)
	if err != nil {
		return err
	}
	s, err = withPreviewGenres(s)
	if err != nil {
		return err
	}
	s, dates, err := withReviewedFinaleDates(s)
	if err != nil {
		return err
	}
	const review = "https://github.com/khordestan/anime-intelligence/blob/main/docs/evidence/preview-tv/README.md"
	return seedNewPreviewSnapshot(ctx, admin, s, now, "Offline preview: reviewed television metadata", review, dates)
}
