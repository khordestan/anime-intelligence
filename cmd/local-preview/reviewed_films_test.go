package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

func TestFreshPreviewReviewedFilmCatalog(t *testing.T) {
	if os.Getenv("LOCAL_PREVIEW_INTEGRATION") != "1" {
		t.Skip("set LOCAL_PREVIEW_INTEGRATION=1 with disposable PostgreSQL 17 tools")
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
	if err := seedPreviewCatalog(ctx, admin, curator, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if added, err := addPreviewFilms(ctx, admin, time.Now().UTC()); added || err != nil {
		t.Fatalf("fresh film fixture should be acknowledged without changes: %v %v", added, err)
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
	type page struct{ Items []store.Anime }
	var films page
	get("/api/v1/anime?mediaType=MOVIE&studio=Studio%20Ghibli&limit=100", &films)
	want := map[string]struct {
		key, native string
		year        int
	}{
		"Castle in the Sky":               {"laputa", "天空の城ラピュタ", 1986},
		"My Neighbor Totoro":              {"totoro", "となりのトトロ", 1988},
		"Kiki's Delivery Service":         {"majo", "魔女の宅急便", 1989},
		"Princess Mononoke":               {"mononoke", "もののけ姫", 1997},
		"Spirited Away":                   {"chihiro", "千と千尋の神隠し", 2001},
		"Howl's Moving Castle":            {"howl", "ハウルの動く城", 2004},
		"Ponyo":                           {"ponyo", "崖の上のポニョ", 2008},
		"The Wind Rises":                  {"kazetachinu", "風立ちぬ", 2013},
		"The Tale of the Princess Kaguya": {"kaguyahime", "かぐや姫の物語", 2013},
		"The Boy and the Heron":           {"kimitachi", "君たちはどう生きるか", 2023},
	}
	if len(films.Items) != len(want) {
		t.Fatalf("movie + studio filter returned %d titles, want %d", len(films.Items), len(want))
	}
	const provider = "offline-preview-ghibli-films"
	ids := map[string]string{}
	for _, a := range films.Items {
		v, ok := want[a.Title]
		if !ok || ids[a.Title] != "" || a.ID != previewTitleID(provider, v.key).String() ||
			a.NativeTitle != v.native || int(a.ReleaseYear) != v.year || a.MediaType != "MOVIE" || a.Status != "FINISHED" || a.EpisodeCountKnown {
			t.Fatalf("unexpected exact film edition %s", a.Title)
		}
		ids[a.Title] = a.ID
		var details store.CatalogDetails
		get("/api/v1/anime/"+a.ID+"/details", &details)
		if details.Provider != provider || !slices.Equal(details.Studios, []string{"Studio Ghibli"}) || details.SeasonNumber != 0 ||
			details.PartNumber != 0 || details.Anime.Synopsis != "" || len(details.ConfirmedEpisodeDates)+len(details.Episodes)+len(details.Relations) != 0 ||
			!reflect.DeepEqual(details.ExternalIDs, []store.CatalogExternalID{{Provider: provider, ExternalID: v.key}}) {
			t.Fatalf("unexpected movie facts or episodic metadata for %s", a.Title)
		}
	}
	var found page
	get("/api/v1/anime?q=%E5%8D%83%E3%81%A8%E5%8D%83%E5%B0%8B%E3%81%AE%E7%A5%9E%E9%9A%A0%E3%81%97&mediaType=MOVIE", &found)
	if len(found.Items) != 1 || found.Items[0].ID != ids["Spirited Away"] {
		t.Fatal("native title did not resolve exact movie")
	}
	get("/api/v1/anime?q=Ponyo%20on%20the%20Cliff%20by%20the%20Sea&mediaType=MOVIE", &found)
	if len(found.Items) != 1 || found.Items[0].ID != ids["Ponyo"] {
		t.Fatal("alternate English title did not resolve exact movie")
	}
	get("/api/v1/anime?mediaType=MOVIE&studio=Studio%20Ghibli&genre=Fantasy", &found)
	var labels []string
	for _, a := range found.Items {
		labels = append(labels, a.Title)
	}
	if !slices.Equal(labels, []string{"Kiki's Delivery Service", "Ponyo", "Spirited Away"}) {
		t.Fatalf("combined genre and format filter: %v", labels)
	}
	get("/api/v1/anime?mediaType=MOVIE&studio=Studio%20Ghibli&confirmedRelease=true", &found)
	if len(found.Items) != 0 {
		t.Fatal("release year unexpectedly qualified as confirmed availability")
	}
	get("/api/v1/anime?q=Solo%20Leveling", &found)
	var televisionID string
	for _, item := range found.Items {
		if item.Title == "Solo Leveling" {
			televisionID = item.ID
		}
	}
	if televisionID == "" {
		t.Fatal("expected the original TV installment in the preview")
	}
	body, err := json.Marshal(map[string]any{
		"question": "این انیمه چند قسمت داره؟",
		"animeIds": []string{ids["Spirited Away"], televisionID},
	})
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/api/v1/analysis/catalog", bytes.NewReader(body)))
	var answer struct {
		Engine       string
		TopicMatched bool
		Comparisons  []json.RawMessage
		Items        []struct {
			AnimeID  string
			Evidence []struct {
				Field, EpisodeCountContext string
				Values                     []string
			}
		}
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &answer) != nil ||
		answer.Engine != "catalog-facts-v1" || !answer.TopicMatched || len(answer.Items) != 2 ||
		len(answer.Items[0].Evidence) != 1 || len(answer.Items[1].Evidence) != 1 || len(answer.Comparisons) != 0 {
		t.Fatalf("unexpected offline film/TV answer: %d %s", w.Code, w.Body)
	}
	movie, tv := answer.Items[0], answer.Items[1]
	if movie.AnimeID != ids["Spirited Away"] || movie.Evidence[0].Field != "episodeCount" ||
		movie.Evidence[0].EpisodeCountContext != "film" || len(movie.Evidence[0].Values) != 0 ||
		tv.AnimeID != televisionID || tv.Evidence[0].Field != "episodeCount" ||
		tv.Evidence[0].EpisodeCountContext != "" || !slices.Equal(tv.Evidence[0].Values, []string{"12"}) {
		t.Fatal("film/TV evidence conflated missing and known totals")
	}

	for i, email := range []string{previewEmail, secondEmail} {
		password := []string{state.keys.First, state.keys.Second}[i]
		if err := createSyntheticAccount(ctx, db, email, password); err != nil {
			t.Fatal(err)
		}
		session, err := db.Login(ctx, email, password)
		if err != nil {
			t.Fatal(err)
		}
		repo := db.Repository(session.Token)
		if i == 0 {
			if _, err := repo.Add(ctx, ids["Spirited Away"], "COMPLETED", 0); err != nil {
				t.Fatal(err)
			}
		}
		entries, err := repo.Library(ctx)
		if err != nil || len(entries) != 1-i {
			t.Fatalf("isolated movie library: %d %v", i, err)
		}
		if i == 0 && (entries[0].AnimeID != ids["Spirited Away"] || entries[0].MediaType != "MOVIE" || entries[0].WatchStatus != "COMPLETED" || entries[0].EpisodesWatched != 0) {
			t.Fatal("tracked movie lost its format or status, or fabricated an episode")
		}
	}
	var effects int
	if err := admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM airing_schedule)+(SELECT count(*) FROM domain_events)+(SELECT count(*) FROM notifications)+(SELECT count(*) FROM release_email_jobs)`).Scan(&effects); err != nil || effects != 0 {
		t.Fatalf("movie metadata produced release/delivery effects: %d %v", effects, err)
	}
}
