package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
)

func TestFreshPreviewAnalysisEditionScope(t *testing.T) {
	if os.Getenv("LOCAL_PREVIEW_INTEGRATION") != "1" {
		t.Skip("requires disposable PostgreSQL 17 tools")
	}
	t.Chdir("../..")
	ctx, root := context.Background(), t.TempDir()
	state, err := openRehearsal(root, "")
	if err != nil {
		t.Fatal(err)
	}
	defer state.close()
	admin, curator, db, stop, err := startDatabase(ctx, root, cleanEnv(root, "127.0.0.1:8080"), state)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	defer admin.Close(ctx)
	defer curator.Close(ctx)
	defer db.Close()
	if err := seedPreviewCatalog(ctx, admin, curator, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}

	router := httpapi.NewLocalPreviewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db, 3000)
	fireOne := previewTitleID(fireForcePreviewProvider, "season-1").String()
	fireThree := previewTitleID(fireForcePreviewProvider, "season-3").String()
	stone := previewTitleID(drStonePreviewProvider, "season-4").String()
	terraforming := previewTitleID(drStonePreviewProvider, "terraforming").String()
	titanPartTwo := previewTitleID(titanFinalProvider, "final-part-2").String()
	titanSpecial := previewTitleID(titanFinalProvider, "final-chapters-specials").String()
	mugenTV := previewTitleID(demonSlayerProvider, "mugen-train-tv").String()
	mugenFilm := previewTitleID(demonSlayerProvider, "mugen-train-film").String()
	ryusui := previewTitleID(drStonePreviewProvider, "ryusui").String()
	cyberOriginal := previewTitleID(edgerunnersPreviewProvider, "original-2022").String()
	cyberFollowup := previewTitleID(edgerunnersPreviewProvider, "followup-2026").String()
	hunter2011 := "10000000-0000-4000-8000-000000000005"

	// Freeze the selected editions, wording and expected results before
	// evaluating the candidate. A date row never implies a timestamp or track.
	for _, tc := range []struct {
		name, id, question, field, value string
		mismatch                         bool
		episode                          int
		day                              string
	}{
		{"wrong season in Persian", fireOne, "فصل سوم چند قسمته؟", "episodeCount", "", true, 0, ""},
		{"matching season in Persian", fireThree, "فصل سوم چند قسمته؟", "episodeCount", "25", false, 0, ""},
		{"wrong season year", fireOne, "What year did season 3 start?", "releaseYear", "", true, 0, ""},
		{"matching season year", fireThree, "What year did season 3 start?", "releaseYear", "2025", false, 0, ""},
		{"combined edition is not a named part", fireThree, "How many episodes are in season 3 part 2?", "episodeCount", "", true, 0, ""},
		{"split edition is not a whole season", titanPartTwo, "How many episodes are in season 4?", "episodeCount", "", true, 0, ""},
		{"special is not a whole season", titanSpecial, "How many episodes are in season 4?", "episodeCount", "", true, 0, ""},
		{"exact part of split season", titanPartTwo, "فصل چهارم بخش دوم چند قسمته؟", "episodeCount", "12", false, 0, ""},
		{"mismatched split part", titanPartTwo, "فصل چهارم بخش اول چند قسمته؟", "episodeCount", "", true, 0, ""},
		{"explicit cour is not a canonical part", titanPartTwo, "How many episodes are in the second cour?", "episodeCount", "", true, 0, ""},
		{"combined cour is not an edition", stone, "How many episodes are in season 4 cour 3?", "episodeCount", "", true, 0, ""},
		{"parts are ambiguous", titanPartTwo, "How many episodes are in part 1 or 2?", "episodeCount", "", true, 0, ""},
		{"unnumbered edition does not prove a season", terraforming, "How many episodes are in season 5?", "episodeCount", "", true, 0, ""},
		{"part wording cannot borrow a whole edition date", stone, "When did episode 37 of the third cour air?", "confirmedReleases", "", true, 37, ""},
		{"same selected edition date", stone, "When did episode 37 of season 4 air?", "confirmedReleases", "", false, 37, "2026-06-25"},
		{"Persian film cannot borrow TV year", mugenTV, "سال انتشار فیلم قطار موگن چیه؟", "releaseYear", "", true, 0, ""},
		{"Persian film selected", mugenFilm, "سال انتشار فیلم قطار موگن چیه؟", "releaseYear", "2020", false, 0, ""},
		{"film cannot borrow TV count", mugenTV, "How many episodes does the Mugen Train movie have?", "episodeCount", "", true, 0, ""},
		{"special cannot borrow TV year", stone, "What is the release year of the TV special?", "releaseYear", "", true, 0, ""},
		{"special selected", ryusui, "What is the release year of the TV special?", "releaseYear", "2022", false, 0, ""},
		{"special cannot borrow the season finale date", stone, "When did episode 37 of the TV special air?", "confirmedReleases", "", true, 37, ""},
		{"explicit film and special are ambiguous", mugenFilm, "What is the release year of the film or TV special?", "releaseYear", "", true, 0, ""},
		{"explicit sequel year with original open", cyberOriginal, "What is the release year of Cyberpunk: Edgerunners 2?", "releaseYear", "", true, 0, ""},
		{"explicit original year with sequel open", cyberFollowup, "What is the release year of Cyberpunk: Edgerunners?", "releaseYear", "", true, 0, ""},
		{"explicit sequel year with sequel open", cyberFollowup, "What is the release year of Cyberpunk: Edgerunners 2?", "releaseYear", "2026", false, 0, ""},
		{"Persian sequel ordinal not first title", cyberOriginal, "سال انتشار Cyberpunk: Edgerunners ۲ چیه؟", "releaseYear", "", true, 0, ""},
		{"named alternate count cannot borrow 148", hunter2011, "How many episodes does Hunter × Hunter (1999) have?", "episodeCount", "", true, 0, ""},
		{"named related episode date cannot borrow the original day", cyberOriginal, "When did episode 10 of Cyberpunk: Edgerunners 2 air?", "confirmedReleases", "", true, 10, ""},
		{"unqualified question keeps selected title", cyberOriginal, "What is the release year?", "releaseYear", "2022", false, 0, ""},
		{"direct edition topic", titanPartTwo, "", "episodeCount", "12", false, 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := map[string]any{"animeIds": []string{tc.id}}
			if tc.question != "" {
				body["question"] = tc.question
			} else {
				body["topics"] = []string{tc.field}
			}
			if tc.episode > 0 {
				body["releaseScope"] = map[string]int{"episodeNumber": tc.episode}
			}
			raw, _ := json.Marshal(body)
			req := httptest.NewRequest(http.MethodPost, "/api/v1/analysis/catalog", bytes.NewReader(raw))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			var result struct {
				Engine       string
				TopicMatched bool
				Items        []struct {
					AnimeID  string
					Evidence []struct {
						betaAnalystFact
						EditionScopeMismatch bool
					}
				}
			}
			if err := json.Unmarshal(w.Body.Bytes(), &result); w.Code != http.StatusOK || err != nil ||
				!result.TopicMatched || result.Engine != "catalog-facts-v1" || len(result.Items) != 1 || result.Items[0].AnimeID != tc.id {
				t.Fatalf("unexpected deterministic HTTP result: %d %v", w.Code, err)
			}
			for _, fact := range result.Items[0].Evidence {
				if fact.Field != tc.field {
					continue
				}
				if fact.EditionScopeMismatch != tc.mismatch || len(fact.EpisodeFacts) != 0 || fact.PremierePlan != nil {
					t.Errorf("wrong scope outcome for %s: mismatch=%v, values=%v", tc.field, fact.EditionScopeMismatch, fact.Values)
				}
				if tc.value == "" && len(fact.Values) != 0 || tc.value != "" && (!slices.Equal(fact.Values, []string{tc.value}) || fact.Provider == "") {
					t.Errorf("wrong or unattributed value for %s: %v", tc.field, fact.Values)
				}
				if tc.mismatch && fact.Provider != "" {
					t.Error("withheld evidence carried another edition's attribution")
				}
				if tc.day == "" && len(fact.ConfirmedEpisodeDates) != 0 ||
					tc.day != "" && (len(fact.ConfirmedEpisodeDates) != 1 || fact.ConfirmedEpisodeDates[0].Date != tc.day ||
						fact.ConfirmedEpisodeDates[0].Number != tc.episode || fact.ConfirmedEpisodeDates[0].Reference != drStoneFinaleDaySource) {
					t.Error("wrong calendar day or source for the selected edition")
				}
				return
			}
			t.Fatalf("missing evidence field %s", tc.field)
		})
	}
}
