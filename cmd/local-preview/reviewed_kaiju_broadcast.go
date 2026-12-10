package main

import "github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"

// Individual TV Tokyo terrestrial program archive pages. Series numbers
// #13–23 are season-local 1–11; neither a special nor a BS rebroadcast is
// part of this observation. Archive links identify the listed program,
// but no timestamp or audio/subtitle track is asserted.
func reviewedKaijuSecondSeasonDays() []feed.ConfirmedEpisodeDate {
	const archive = "https://www.tv-tokyo.co.jp/broad_tvtokyo/program/detail/"
	return []feed.ConfirmedEpisodeDate{
		{Number: 1, Date: "2025-07-19", Reference: archive + "202507/28669_202507192300.html"},
		{Number: 2, Date: "2025-07-26", Reference: archive + "202507/28669_202507262300.html"},
		{Number: 3, Date: "2025-08-02", Reference: archive + "202508/28669_202508022300.html"},
		{Number: 4, Date: "2025-08-09", Reference: archive + "202508/28669_202508092315.html"},
		{Number: 5, Date: "2025-08-16", Reference: archive + "202508/28669_202508162300.html"},
		{Number: 6, Date: "2025-08-23", Reference: archive + "202508/28669_202508232300.html"},
		{Number: 7, Date: "2025-08-30", Reference: archive + "202508/28669_202508302300.html"},
		{Number: 8, Date: "2025-09-06", Reference: archive + "202509/28669_202509062300.html"},
		{Number: 9, Date: "2025-09-13", Reference: archive + "202509/28669_202509132300.html"},
		{Number: 10, Date: "2025-09-20", Reference: archive + "202509/28669_202509202300.html"},
		{Number: 11, Date: "2025-09-27", Reference: archive + "202509/28669_202509272315.html"},
	}
}
