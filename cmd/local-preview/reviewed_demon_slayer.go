package main

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
)

const demonSlayerProvider = "offline-preview-reviewed-demon-slayer"
const demonSlayerName = "Offline preview: reviewed Demon Slayer arcs and film"
const demonSlayerReview = "https://github.com/khordestan/anime-intelligence/blob/main/docs/evidence/preview-demon-slayer/README.md"

func demonSlayerSnapshot(now time.Time) feed.Snapshot {
	const base = "Demon Slayer: Kimetsu no Yaiba"
	const mugenTV = "mugen-train-tv"
	const mugenFilm = "mugen-train-film"
	arcs := []struct {
		key, suffix, native string
		year, total         int
	}{
		{"tanjiro-unwavering-resolve", "", "鬼滅の刃 竈門炭治郎 立志編", 2019, 26},
		{mugenTV, " Mugen Train Arc", "鬼滅の刃 無限列車編", 2021, 7},
		{"entertainment-district", " Entertainment District Arc", "鬼滅の刃 遊郭編", 2021, 11},
		{"swordsmith-village", " Swordsmith Village Arc", "鬼滅の刃 刀鍛冶の里編", 2023, 11},
		{"hashira-training", " Hashira Training Arc", "鬼滅の刃 柱稽古編", 2024, 8},
	}
	s := feed.Snapshot{Version: 1, Provider: demonSlayerProvider, ObservedAt: now}
	for i, arc := range arcs {
		// Use the official named television arcs. This does not assign a season
		// or part number from a distributor's grouping of the two 2021 arcs.
		t := feed.Title{ExternalID: arc.key, Title: base + arc.suffix, NativeTitle: arc.native, ReleaseYear: arc.year,
			MediaType: "TV", Status: "FINISHED", EpisodeCount: &arc.total}
		if i == 0 {
			t.Synonyms = []string{"Kimetsu no Yaiba", "Demon Slayer: Kimetsu no Yaiba Tanjiro Kamado, Unwavering Resolve Arc"}
		} else {
			t.Relations = []feed.Relation{{ExternalID: arcs[i-1].key, Type: "PREQUEL"}}
		}
		if arc.key == mugenTV {
			t.Relations = append(t.Relations, feed.Relation{ExternalID: mugenFilm, Type: "ALTERNATIVE"})
		}
		s.Titles = append(s.Titles, t)
	}
	// The 2020 theatrical cut is an alternative, not a required TV sequel,
	// and must never acquire a TV episode total or enter linked-season alerts.
	s.Titles = append(s.Titles, feed.Title{ExternalID: mugenFilm, Title: base + " - The Movie: Mugen Train",
		NativeTitle: "劇場版「鬼滅の刃」無限列車編", ReleaseYear: 2020, MediaType: "MOVIE", Status: "FINISHED",
		Relations: []feed.Relation{{ExternalID: mugenTV, Type: "ALTERNATIVE"}}})
	return s
}

// The previous exact edition identities remain recognizable by retained
// refresh. Genres here are positive reviews of each specific published cut.
func demonSlayerGenreSnapshot(now time.Time) feed.Snapshot {
	s := demonSlayerSnapshot(now)
	for i, t := range s.Titles {
		switch t.ExternalID {
		case "tanjiro-unwavering-resolve", "mugen-train-tv", "entertainment-district",
			"swordsmith-village", "hashira-training", "mugen-train-film":
			s.Titles[i].Genres = []string{"Action", "Fantasy"}
		}
	}
	return s
}

func seedPreviewDemonSlayer(ctx context.Context, admin *pgx.Conn, now time.Time) error {
	return seedNewPreviewSnapshot(ctx, admin, demonSlayerGenreSnapshot(now), now, demonSlayerName, demonSlayerReview, 0)
}
