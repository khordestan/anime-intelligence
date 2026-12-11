package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

func TestPreviewGenresRejectUnreviewedScope(t *testing.T) {
	exact := feed.Title{ExternalID: "solo-leveling-s1", Title: "Solo Leveling", MediaType: "TV", ReleaseYear: 2024}
	snapshots := []feed.Snapshot{
		{Provider: "other", Titles: []feed.Title{exact}},
		{Provider: progressionProvider},
		{Provider: progressionProvider, Titles: []feed.Title{exact, exact}},
	}
	for _, change := range []func(*feed.Title){
		func(t *feed.Title) { t.Title = "Solo Leveling Season 2" },
		func(t *feed.Title) { t.ReleaseYear++ },
		func(t *feed.Title) { t.MediaType = "MOVIE" },
		func(t *feed.Title) { t.PartNumber = 1 },
		func(t *feed.Title) { t.Genres = []string{"Existing"} },
	} {
		other := exact
		change(&other)
		snapshots = append(snapshots, feed.Snapshot{Provider: progressionProvider, Titles: []feed.Title{other}})
	}
	for i, s := range snapshots {
		if _, err := withPreviewGenres(s); err == nil {
			t.Fatalf("invalid edition %d accepted", i)
		}
	}
	input := feed.Snapshot{Provider: progressionProvider, Titles: []feed.Title{exact, {ExternalID: "another-season"}}}
	got, err := withPreviewGenres(input)
	if err != nil || !slices.Equal(got.Titles[0].Genres, []string{"Action", "Fantasy"}) || len(got.Titles[1].Genres) != 0 || len(input.Titles[0].Genres) != 0 {
		t.Fatalf("review must leave the other edition and input untouched: %v", err)
	}
}

func TestClassicGenresRejectIncompleteOrConflictingEdition(t *testing.T) {
	file, err := os.Open("../../" + classicBatchPath)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	snapshot, _, err := decodeClassicBatch(file, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	target := slices.IndexFunc(snapshot.Titles, func(r feed.Title) bool { return r.ExternalID == "hikaru-no-go-2001" })
	if target < 0 {
		t.Fatal("missing explicit Hikaru no Go review target")
	}
	wrongTotal := 74
	for _, total := range []*int{nil, &wrongTotal} {
		badSnapshot := snapshot
		badSnapshot.Titles = slices.Clone(snapshot.Titles)
		badSnapshot.Titles[target].EpisodeCount = total
		if got, err := withPreviewGenres(badSnapshot); err == nil || len(got.Titles) != 0 {
			t.Fatal("a missing or conflicting total must not partially apply reviews")
		}
	}
	snapshot.Titles = slices.Delete(snapshot.Titles, target, target+1)
	if got, err := withPreviewGenres(snapshot); err == nil || len(got.Titles) != 0 {
		t.Fatal("a missing exact title must not partially apply reviews")
	}
}

func TestFreshPreviewReviewedGenres(t *testing.T) {
	if os.Getenv("LOCAL_PREVIEW_INTEGRATION") != "1" {
		t.Skip("set LOCAL_PREVIEW_INTEGRATION=1 with disposable PostgreSQL 17 binaries on PATH")
	}
	t.Chdir("../..")
	ctx := context.Background()
	dir := t.TempDir()
	state, err := openRehearsal(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	admin, curator, db, stop, err := startDatabase(ctx, dir, cleanEnv(dir, "127.0.0.1:8080"), state)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	defer admin.Close(ctx)
	defer curator.Close(ctx)
	defer db.Close()
	now := time.Now().UTC()
	if err = seedPreviewCatalog(ctx, admin, curator, now); err != nil {
		t.Fatal(err)
	}
	h := httpapi.NewLocalPreviewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db, 3000)
	get := func(path string, dst any) {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), dst) != nil {
			t.Fatalf("catalog request failed: %s %d", path, w.Code)
		}
	}
	type page struct {
		Items      []store.Anime
		NextCursor string
	}
	var maxEditions int
	if err := admin.QueryRow(ctx, "SELECT count(*) FROM anime").Scan(&maxEditions); err != nil {
		t.Fatal(err)
	}
	catalog := func(filters url.Values) []store.Anime {
		t.Helper()
		filters.Set("limit", "20")
		filters.Set("cursor", "start")
		var items []store.Anime
		seen := map[string]bool{}
		for range maxEditions/20 + 1 {
			var batch page
			get("/api/v1/anime?"+filters.Encode(), &batch)
			for _, a := range batch.Items {
				if seen[a.ID] {
					t.Fatal("duplicate catalog ID", a.ID)
				}
				seen[a.ID] = true
				items = append(items, a)
			}
			if batch.NextCursor == "" {
				return items
			}
			filters.Set("cursor", batch.NextCursor)
		}
		t.Fatal("catalog pagination did not end")
		return nil
	}
	reviewed := map[string][]string{
		"Mob Psycho 100 II":                       {"Supernatural"},
		"Mob Psycho 100 III":                      {"Supernatural"},
		"Sailor Moon R":                           {"Action", "Fantasy"},
		"Sailor Moon S":                           {"Action", "Fantasy"},
		"Sailor Moon SuperS":                      {"Action", "Fantasy"},
		"Sailor Moon Sailor Stars":                {"Action", "Fantasy"},
		"Fire Force":                              {"Action", "Fantasy"},
		"Fire Force Season 2":                     {"Action", "Fantasy"},
		"Fire Force Season 3":                     {"Action", "Fantasy"},
		"Dr. Stone":                               {"Sci-Fi"},
		"Dr. Stone: Stone Wars":                   {"Sci-Fi"},
		"Dr. Stone: New World":                    {"Adventure", "Sci-Fi"},
		"Dr. Stone: Science Future":               {"Sci-Fi"},
		"Naruto":                                  {"Action", "Fantasy"},
		"Bleach":                                  {"Action", "Fantasy"},
		"Cowboy Bebop":                            {"Action", "Sci-Fi"},
		"Sailor Moon":                             {"Action", "Fantasy"},
		"Neon Genesis Evangelion":                 {"Action", "Sci-Fi"},
		"Naruto Shippuden":                        {"Action", "Fantasy"},
		"Code Geass: Lelouch of the Rebellion R2": {"Sci-Fi"},
		"Yu Yu Hakusho":                           {"Action", "Fantasy"},
		"Hikaru no Go":                            {"Drama", "Sports"},
		"Wistoria: Wand and Sword":                {"Action", "Fantasy"},
		"Mashle: Magic and Muscles":               {"Comedy", "Fantasy"},
		"Little Witch Academia":                   {"Fantasy"},
		"Is It Wrong to Try to Pick Up Girls in a Dungeon?": {"Adventure", "Fantasy"},
		"Delicious in Dungeon":                              {"Comedy", "Fantasy"},
		"Solo Leveling":                                     {"Action", "Fantasy"},
		"Mob Psycho 100":                                    {"Comedy", "Supernatural"},
		"Code Geass: Lelouch of the Rebellion":              {"Sci-Fi"},
		"Hajime no Ippo: The Fighting!":                     {"Sports"},
		"Hajime no Ippo: New Challenger":                    {"Sports"},
		"Hajime no Ippo: Rising":                            {"Sports"},
		"Monster":                                           {"Thriller"},
		"Nana":                                              {"Drama", "Music"},
		"Ouran High School Host Club":                       {"Comedy"},
		"Parasyte -the maxim-":                              {"Horror", "Sci-Fi"},
		"Clannad":                                           {"Drama", "Romance"},
		"Clannad: After Story":                              {"Drama", "Romance"},
		"Your Lie in April":                                 {"Drama", "Music"},
		"Violet Evergarden":                                 {"Drama"},
		"Dorohedoro":                                        {"Fantasy"},
		"86 Eighty-Six":                                     {"Action", "Sci-Fi"},
		"Kaiju No. 8 Season 2":                              {"Action"},
		"Frieren: Beyond Journey's End Season 2":            {"Adventure", "Fantasy"},
		"Solo Leveling Season 2: Arise from the Shadow":     {"Action", "Fantasy"},
		"Shangri-La Frontier Season 2":                      {"Action"},
		"Wistoria: Wand and Sword Season 2":                 {"Action", "Fantasy"},
		"Mashle: Magic and Muscles Season 2":                {"Action", "Comedy", "Fantasy"},
		"Demon Slayer: Kimetsu no Yaiba":                    {"Action", "Fantasy"},
		"Demon Slayer: Kimetsu no Yaiba Mugen Train Arc":    {"Action", "Fantasy"},
		"Demon Slayer: Kimetsu no Yaiba Entertainment District Arc":                     {"Action", "Fantasy"},
		"Demon Slayer: Kimetsu no Yaiba Swordsmith Village Arc":                         {"Action", "Fantasy"},
		"Demon Slayer: Kimetsu no Yaiba Hashira Training Arc":                           {"Action", "Fantasy"},
		"Is It Wrong to Try to Pick Up Girls in a Dungeon? Season 2":                    {"Action", "Fantasy"},
		"Is It Wrong to Try to Pick Up Girls in a Dungeon? Season 3":                    {"Adventure", "Fantasy"},
		"Is It Wrong to Try to Pick Up Girls in a Dungeon? Season 4":                    {"Adventure", "Fantasy"},
		"Is It Wrong to Try to Pick Up Girls in a Dungeon? Season 5":                    {"Action", "Fantasy"},
		"Sword Oratoria: Is It Wrong to Try to Pick Up Girls in a Dungeon? On the Side": {"Adventure", "Fantasy"},
	}
	titles := map[string]store.CatalogDetails{}
	// The original editorial review covers TV installments; the film cohort
	// has separate edition and genre assertions.
	for _, a := range catalog(url.Values{"mediaType": {"TV"}}) {
		var d store.CatalogDetails
		get("/api/v1/anime/"+a.ID+"/details", &d)
		if !slices.Equal(d.Genres, reviewed[a.Title]) {
			t.Fatalf("%s genres = %v, want %v", a.Title, d.Genres, reviewed[a.Title])
		}
		titles[a.Title] = d
	}
	for title := range reviewed {
		if _, ok := titles[title]; !ok {
			t.Fatalf("reviewed edition not found: %s", title)
		}
	}
	wantFilters := []struct {
		genre, style string
		titles       []string
	}{
		{" cOmEdY ", "", []string{"Delicious in Dungeon", "Mashle: Magic and Muscles", "Mashle: Magic and Muscles Season 2", "Mob Psycho 100", "Ouran High School Host Club"}},
		{"Sci-Fi", "", []string{"86 Eighty-Six", "Code Geass: Lelouch of the Rebellion", "Code Geass: Lelouch of the Rebellion R2", "Cowboy Bebop", "Cyberpunk: Edgerunners", "Cyberpunk: Edgerunners 2", "Dr. Stone", "Dr. Stone: New World", "Dr. Stone: Science Future", "Dr. Stone: Stone Wars", "Neon Genesis Evangelion", "Parasyte -the maxim-"}},
		{"Sports", "", []string{"Hajime no Ippo: Champion Road", "Hajime no Ippo: New Challenger", "Hajime no Ippo: Rising", "Hajime no Ippo: The Fighting!", "Hikaru no Go"}},
		{"Fantasy", "Leveling outside a game", []string{"Is It Wrong to Try to Pick Up Girls in a Dungeon?", "Solo Leveling", "Solo Leveling Season 2: Arise from the Shadow"}},
		{"Shonen", "", nil},
	}
	for _, c := range wantFilters {
		params := url.Values{"genre": {c.genre}}
		if c.style != "" {
			params.Set("style", c.style)
		}
		var actual []string
		for _, a := range catalog(params) {
			actual = append(actual, a.Title)
		}
		if !slices.Equal(actual, c.titles) {
			t.Fatalf("filter %q/%q = %v, want %v", c.genre, c.style, actual, c.titles)
		}
	}
	// Check the added reviews on public collection filters and the exact
	// installment IDs, with separate-record controls for adjacent editions.
	continuations := map[string]map[string][]string{
		"Supernatural": {classicBatchProvider: {"mob-psycho-ii", "mob-psycho-iii"}},
		"Fantasy": {
			classicBatchProvider:     {"sailor-moon-r", "sailor-moon-s", "sailor-moon-supers", "sailor-moon-sailor-stars"},
			fireForcePreviewProvider: {"season-1", "season-2", "season-3"},
		},
		"Sci-Fi": {drStonePreviewProvider: {"season-1", "season-2", "season-3", "season-4"}},
	}
	for genre, families := range continuations {
		items := catalog(url.Values{"genre": {genre}, "mediaType": {"TV"}})
		for provider, keys := range families {
			for _, key := range keys {
				id := previewTitleID(provider, key).String()
				if !slices.ContainsFunc(items, func(a store.Anime) bool { return a.ID == id }) {
					t.Fatalf("the %s filter missed the exact reviewed edition %s", genre, key)
				}
			}
		}
	}
	for _, key := range []string{"ryusui", "terraforming"} {
		var d store.CatalogDetails
		get("/api/v1/anime/"+previewTitleID(drStonePreviewProvider, key).String()+"/details", &d)
		if len(d.Genres) != 0 {
			t.Fatal("the special or announced continuation inherited TV genres")
		}
	}
	if added, err := refreshPreviewCatalog(ctx, admin, now.Add(time.Second)); err != nil || added != 0 {
		t.Fatal("the exact richer fresh seed was not accepted as a no-op refresh", err)
	}
	sh := titles["Shangri-La Frontier Season 2"]
	if sh.SeasonNumber != 2 || !sh.Anime.EpisodeCountKnown || sh.Anime.EpisodeCount != 25 ||
		!reflect.DeepEqual(sh.ConfirmedEpisodeDates, []store.CatalogConfirmedEpisodeDate{
			{Number: 24, Date: "2025-03-23", Reference: "https://www.telasa.jp/videos/250193"},
			{Number: 25, Date: "2025-03-30", Reference: "https://www.telasa.jp/videos/250726"},
		}) || len(sh.Episodes) != 0 {
		t.Fatal("genre cohort altered distinct continuation release evidence")
	}
	if added, err := addProgressionContinuations(ctx, admin, now.Add(time.Second)); err != nil || added {
		t.Fatal("genre cohort altered continuation replay", err)
	}
	var effects int
	if err := admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM airing_schedule)+(SELECT count(*) FROM domain_events)+(SELECT count(*) FROM notifications)+(SELECT count(*) FROM release_email_jobs)`).Scan(&effects); err != nil || effects != 0 {
		t.Fatalf("unexpected release or delivery effects: %d %v", effects, err)
	}
}
