package catalog

import (
	"testing"

	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

func TestNamedRelatedEditionVeto(t *testing.T) {
	one := store.CatalogDetails{
		Anime: store.Anime{ID: "one", Title: "Cyberpunk: Edgerunners"},
		Relations: []store.CatalogRelation{
			{AnimeID: "two", Title: "Cyberpunk: Edgerunners 2", Type: "SEQUEL"},
			{AnimeID: "side", Title: "Some Side Story", Type: "SIDE_STORY"},
			{AnimeID: "same-label", Title: "Cyberpunk Edgerunners", Type: "ALTERNATIVE"},
			{AnimeID: "single-label", Title: "Unknown", Type: "ALTERNATIVE"},
			{AnimeID: "two", Title: "Cyberpunk: Edgerunners 2", Type: "PREQUEL"},
		},
	}
	two := store.CatalogDetails{
		Anime: store.Anime{ID: "two", Title: "Cyberpunk: Edgerunners 2"},
		Relations: []store.CatalogRelation{
			{AnimeID: "one", Title: "Cyberpunk: Edgerunners", Type: "PREQUEL"},
		},
	}
	for _, tc := range []struct {
		question string
		details  store.CatalogDetails
		want     bool
	}{
		{"سال انتشار Cyberpunk: Edgerunners ۲ چیه؟", one, true},
		{"What is the release year of Cyberpunk: Edgerunners 2?", two, false},
		{"What is the release year of Cyberpunk: Edgerunners?", two, true},
		{"What is the release year of Cyberpunk: Edgerunners?", one, false},
		{"What years did Cyberpunk: Edgerunners and Cyberpunk: Edgerunners 2 come out?", one, false},
		{"What years did Cyberpunk: Edgerunners 2 and Cyberpunk: Edgerunners come out?", two, false},
		{"What is the release year of Cyberpunk: Edgerunners 20?", one, false},
		{"What is the release year of Cyberpunk: Edgerunners 2x?", one, false},
		{"What is the release year of Edgerunners 2?", one, false},
		{"What is the release year of Some Side Story?", one, false},
		{"What is the release year of Unknown?", one, false},
		{"", one, false},
	} {
		if got := analysisNamedRelatedEditionMismatch(normalizedAnalysisEditionTitle(tc.question), tc.details); got != tc.want {
			t.Errorf("%q with %q selected: got mismatch=%v, want %v", tc.question, tc.details.Anime.Title, got, tc.want)
		}
	}
}
