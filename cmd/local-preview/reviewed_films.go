package main

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
)

const previewFilmProvider = "offline-preview-ghibli-films"
const previewFilmReview = "https://github.com/khordestan/anime-intelligence/blob/main/docs/evidence/preview-films/README.md"

// Manually reviewed original Japanese theatrical works, not newer distributor
// editions. Only the exact public facts listed in the review are projected.
func previewFilmSnapshot(now time.Time) feed.Snapshot {
	films := []struct {
		key, title, native string
		year               int
		synonyms, genres   []string
	}{
		{"laputa", "Castle in the Sky", "天空の城ラピュタ", 1986, nil, nil},
		{"totoro", "My Neighbor Totoro", "となりのトトロ", 1988, nil, nil},
		{"majo", "Kiki's Delivery Service", "魔女の宅急便", 1989, nil, []string{"Fantasy"}},
		{"mononoke", "Princess Mononoke", "もののけ姫", 1997, nil, nil},
		{"chihiro", "Spirited Away", "千と千尋の神隠し", 2001, nil, []string{"Adventure", "Fantasy"}},
		{"howl", "Howl's Moving Castle", "ハウルの動く城", 2004, nil, nil},
		{"ponyo", "Ponyo", "崖の上のポニョ", 2008, []string{"Ponyo on the Cliff by the Sea"}, []string{"Adventure", "Fantasy"}},
		{"kazetachinu", "The Wind Rises", "風立ちぬ", 2013, nil, nil},
		{"kaguyahime", "The Tale of the Princess Kaguya", "かぐや姫の物語", 2013, nil, nil},
		{"kimitachi", "The Boy and the Heron", "君たちはどう生きるか", 2023, nil, nil},
	}
	snapshot := feed.Snapshot{Version: 1, Provider: previewFilmProvider, ObservedAt: now}
	for _, f := range films {
		snapshot.Titles = append(snapshot.Titles, feed.Title{
			ExternalID: f.key, Title: f.title, NativeTitle: f.native, ReleaseYear: f.year, MediaType: "MOVIE", Status: "FINISHED",
			Synonyms: f.synonyms, Genres: f.genres, Studios: []string{"Studio Ghibli"},
		})
	}
	return snapshot
}

func seedPreviewFilms(ctx context.Context, admin *pgx.Conn, now time.Time) error {
	return seedNewPreviewSnapshot(ctx, admin, previewFilmSnapshot(now), now,
		"Offline preview: reviewed Studio Ghibli films", previewFilmReview, 0)
}
