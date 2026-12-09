package main

import (
	"errors"
	"slices"

	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
)

type reviewedFinale struct {
	provider, key, title string
	year, total          int
	dates                []feed.ConfirmedEpisodeDate
}

const reviewedNarutoFinale = "https://www.tv-tokyo.co.jp/contents/naruto2002/trailer.html"
const reviewedShippudenFinale = "https://www.tv-tokyo.co.jp/anime/naruto/sp/episodes/episodes41/index.html"

var reviewedFinales = []reviewedFinale{
	{reviewedTVProvider, "C10296", "Naruto", 2002, 220, []feed.ConfirmedEpisodeDate{
		{Number: 218, Date: "2007-01-25", Reference: reviewedNarutoFinale},
		{Number: 219, Date: "2007-02-01", Reference: reviewedNarutoFinale},
		{Number: 220, Date: "2007-02-08", Reference: reviewedNarutoFinale},
	}},
	{classicBatchProvider, "naruto-shippuden", "Naruto Shippuden", 2007, 500, []feed.ConfirmedEpisodeDate{
		// The broadcaster's 718–720 include the 220 original episodes.
		{Number: 498, Date: "2017-03-09", Reference: reviewedShippudenFinale},
		{Number: 499, Date: "2017-03-16", Reference: reviewedShippudenFinale},
		{Number: 500, Date: "2017-03-23", Reference: reviewedShippudenFinale},
	}},
	{reviewedTVProvider, "C10997", "Bleach", 2004, 366, []feed.ConfirmedEpisodeDate{
		{Number: 364, Date: "2012-03-13", Reference: "https://www.tv-tokyo.co.jp/broad_tvtokyo/program/detail/201203/10155_201203131800.html"},
		{Number: 365, Date: "2012-03-20", Reference: "https://www.tv-tokyo.co.jp/broad_tvtokyo/program/detail/201203/10155_201203201800.html"},
		{Number: 366, Date: "2012-03-27", Reference: "https://www.tv-tokyo.co.jp/broad_tvtokyo/program/detail/201203/10155_201203271800.html"},
	}},
	{bleachPreviewProvider, bleachWarKey, bleachWarTitle, 2022, 50, []feed.ConfirmedEpisodeDate{
		{Number: 48, Date: "2026-09-12", Reference: "https://www.tv-tokyo.co.jp/broad_tvtokyo/program/detail/202609/27169_202609122300.html"},
		// TV Tokyo explicitly writes 10/19 and 10/26 at 24:00. These
		// two curated records use the next local civil day, not a
		// generic rollover or an inferred streaming release time.
		{Number: 49, Date: "2026-10-20", Reference: "https://www.tv-tokyo.co.jp/broad_tvtokyo/program/detail/202610/27169_202610192400.html"},
		{Number: 50, Date: "2026-10-27", Reference: "https://www.tv-tokyo.co.jp/broad_tvtokyo/program/detail/202610/27169_202610262400.html"},
	}},
}

var errReviewedFinales = errors.New("reviewed finale dates require the exact unmodified television installment")

// Apply reviewed broadcaster facts only in a fresh local preview after the
// title fixture was decoded. No existing source payloads are overwritten.
func withReviewedFinaleDates(s feed.Snapshot) (feed.Snapshot, int, error) {
	out := s
	out.Titles = slices.Clone(s.Titles)
	count := 0
	for _, finale := range reviewedFinales {
		if finale.provider != s.Provider {
			continue
		}
		index := -1
		for i, t := range s.Titles {
			if t.ExternalID != finale.key {
				continue
			}
			if index >= 0 || t.Title != finale.title || t.MediaType != "TV" || t.ReleaseYear != finale.year ||
				t.EpisodeCount == nil || *t.EpisodeCount != finale.total || len(t.ConfirmedEpisodeDates)+len(t.Episodes) > 0 ||
				(t.Status != "UNKNOWN" && t.Status != "FINISHED") {
				return feed.Snapshot{}, 0, errReviewedFinales
			}
			index = i
		}
		if index < 0 {
			return feed.Snapshot{}, 0, errReviewedFinales
		}
		// These exact installments have independently reviewed completed runs.
		// Do not infer this status for any other title with a dated episode.
		out.Titles[index].Status = "FINISHED"
		out.Titles[index].ConfirmedEpisodeDates = slices.Clone(finale.dates)
		count += len(finale.dates)
	}
	if count == 0 {
		return feed.Snapshot{}, 0, errReviewedFinales
	}
	return out, count, nil
}
