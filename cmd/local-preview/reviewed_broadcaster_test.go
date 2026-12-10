package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

func TestFreshPreviewReviewedBroadcasterEditions(t *testing.T) {
	if os.Getenv("LOCAL_PREVIEW_INTEGRATION") != "1" {
		t.Skip("requires disposable PostgreSQL 17 tools")
	}
	t.Chdir("../..")
	ctx := context.Background()
	root := t.TempDir()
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
	if err := createSyntheticAccount(ctx, db, previewEmail, state.keys.First); err != nil {
		t.Fatal(err)
	}
	login, err := db.Login(ctx, previewEmail, state.keys.First)
	if err != nil {
		t.Fatal("could not authenticate the synthetic account")
	}

	h := httpapi.NewLocalPreviewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db, 3000)
	call := func(method, path, token string, body any, status int, out any) {
		t.Helper()
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal("could not encode fixture request")
		}
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(method, "/api/v1"+path, bytes.NewReader(data))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		h.ServeHTTP(rec, req)
		if rec.Code != status || out != nil && json.Unmarshal(rec.Body.Bytes(), out) != nil {
			t.Fatalf("%s %s: unexpected HTTP status or projection %d", method, path, rec.Code)
		}
	}
	type list struct{ Items []store.Anime }
	// Exact edition check from broadcaster totals, not the snapshot slice.
	want := []struct {
		key, title, query, format string
		total, year               int
		season                    int32
	}{
		{"ippo-original-tv", "Hajime no Ippo: The Fighting!", "The Fighting!", "TV", 76, 2000, 1},
		{"ippo-champion-road", "Hajime no Ippo: Champion Road", "Champion Road", "SPECIAL", 1, 2003, 0},
		{"ippo-new-challenger", "Hajime no Ippo: New Challenger", "New Challenger", "TV", 26, 2009, 2},
		{"ippo-rising", "Hajime no Ippo: Rising", "Hajime no Ippo: Rising", "TV", 25, 2013, 3},
		{"monster-original-tv", "Monster", "Monster", "TV", 74, 2004, 0},
		{"berserk-original-tv", "Berserk (1997)", "Berserk", "TV", 25, 1997, 0},
		{"nana-original-tv", "Nana", "Nana", "TV", 47, 2006, 0},
		{"ouran-original-tv", "Ouran High School Host Club", "Ouran", "TV", 26, 2006, 0},
		{"parasyte-original-tv", "Parasyte -the maxim-", "Parasyte", "TV", 24, 2014, 0},
		{"clannad-original-tv", "Clannad", "Clannad", "TV", 22, 2007, 1},
		{"clannad-after-story-tv", "Clannad: After Story", "Clannad", "TV", 22, 2008, 2},
		{"your-lie-in-april-tv", "Your Lie in April", "Your Lie in April", "TV", 22, 2014, 0},
		{"violet-evergarden-original-tv", "Violet Evergarden", "Violet Evergarden", "TV", 13, 2018, 0},
	}
	id := func(key string) string { return previewTitleID("offline-preview-reviewed-broadcaster", key).String() }
	for i, w := range want {
		var rows list
		query := "/anime?q=" + url.QueryEscape(w.query) + "&mediaType=" + w.format
		call("GET", query, "", nil, 200, &rows)
		if !slices.ContainsFunc(rows.Items, func(a store.Anime) bool { return a.ID == id(w.key) && a.Title == w.title }) {
			t.Fatalf("catalog search omitted %s", w.title)
		}
		var d store.CatalogDetails
		call("GET", "/anime/"+id(w.key)+"/details", "", nil, 200, &d)
		a := d.Anime
		if a.EpisodeCount != w.total || !a.EpisodeCountKnown || a.ReleaseYear != w.year || a.MediaType != w.format ||
			a.Status != "FINISHED" || d.SeasonNumber != w.season || d.Provider != "offline-preview-reviewed-broadcaster" ||
			len(d.Episodes) != 0 || d.PremierePlan != nil {
			t.Fatalf("wrong edition, count, or availability data for %s", w.title)
		}
		if w.format == "SPECIAL" {
			if !slices.Equal(d.ConfirmedEpisodeDates, []store.CatalogConfirmedEpisodeDate{
				{Number: 1, Date: "2003-04-18", Reference: "https://www.ntv.co.jp/ippo_championroad/"},
			}) {
				t.Fatal("Champion Road was not given the exact historical broadcast day and reference")
			}
		} else if len(d.ConfirmedEpisodeDates) != 0 {
			t.Fatal("the special's day was copied to an unrelated installment")
		}
		var preceding string
		switch {
		case i >= 1 && i <= 3:
			preceding = want[i-1].key
		case w.key == "clannad-after-story-tv":
			preceding = "clannad-original-tv"
		}
		if preceding != "" {
			if !slices.ContainsFunc(d.Relations, func(r store.CatalogRelation) bool {
				return r.AnimeID == id(preceding) && r.Type == "PREQUEL"
			}) {
				t.Fatalf("missing distinct prequel for %s", w.title)
			}
		}
		if i <= 3 || w.key == "clannad-original-tv" || w.key == "clannad-after-story-tv" {
			progress := 1
			if w.key == "clannad-after-story-tv" {
				progress = 2
			}
			var entry store.Entry
			call("POST", "/tracker", login.Token, map[string]any{
				"animeId": id(w.key), "watchStatus": "WATCHING", "episodesWatched": progress,
			}, 201, &entry)
			if entry.TotalEpisodes != w.total || entry.AnimeID != id(w.key) || entry.EpisodesWatched != progress {
				t.Fatalf("tracker conflated counts for %s", w.title)
			}
		}
	}
	// Same franchise and genre, but separate media scopes. A special cannot
	// become a television season just because it has the same genre.
	for _, filter := range []struct {
		query string
		keys  []string
	}{
		{"genre=Sports&mediaType=TV&q=Hajime+no+Ippo", []string{"ippo-original-tv", "ippo-new-challenger", "ippo-rising"}},
		{"genre=Sports&mediaType=SPECIAL&q=Hajime+no+Ippo", []string{"ippo-champion-road"}},
		{"genre=Thriller&releaseYear=2004", []string{"monster-original-tv"}},
		{"genre=Horror&q=Parasyte", []string{"parasyte-original-tv"}},
		{"genre=Music&q=Nana", []string{"nana-original-tv"}},
		{"genre=Music&q=Your+Lie+in+April", []string{"your-lie-in-april-tv"}},
		{"genre=Romance&mediaType=TV&q=Clannad", []string{"clannad-original-tv", "clannad-after-story-tv"}},
		{"genre=Romance&mediaType=MOVIE&q=Clannad", nil},
		{"genre=Comedy&q=Ouran", []string{"ouran-original-tv"}},
		{"genre=Sports&style=Overpowered+protagonist", nil},
	} {
		var rows list
		call("GET", "/anime?"+filter.query, "", nil, 200, &rows)
		var got, expected []string
		for _, row := range rows.Items {
			got = append(got, row.ID)
		}
		for _, key := range filter.keys {
			expected = append(expected, id(key))
		}
		slices.Sort(got)
		slices.Sort(expected)
		if !slices.Equal(got, expected) {
			t.Fatalf("unexpected reviewed genre results: %s (%d results)", filter.query, len(got))
		}
	}
	var special store.CatalogDetails
	call("GET", "/anime/"+id("ippo-champion-road")+"/details", "", nil, 200, &special)
	if !slices.Equal(special.Genres, []string{"Sports"}) {
		t.Fatal("special's exact genre did not reach public details")
	}
	var shows list
	call("GET", "/anime?q=Hajime+no+Ippo", "", nil, 200, &shows)
	if len(shows.Items) != 4 {
		t.Fatalf("expected four separately searchable Ippo editions, got %d", len(shows.Items))
	}
	call("GET", "/anime?q=Hajime+no+Ippo&confirmedRelease=true", "", nil, 200, &shows)
	if len(shows.Items) != 0 {
		t.Fatal("a historical day qualified as a confirmed timed release")
	}
	var library struct{ Items []store.Entry }
	call("GET", "/tracker", login.Token, nil, 200, &library)
	if len(library.Items) != 6 {
		t.Fatal("tracking distinct Ippo or Clannad editions overwrote existing progress")
	}
	for key, progress := range map[string]int{"clannad-original-tv": 1, "clannad-after-story-tv": 2} {
		if !slices.ContainsFunc(library.Items, func(entry store.Entry) bool {
			return entry.AnimeID == id(key) && entry.EpisodesWatched == progress && entry.TotalEpisodes == 22
		}) {
			t.Fatalf("the saved Clannad installment lost its distinct progress: %s", key)
		}
	}
	// Independently pin the reviewed boundaries before reading candidate rows.
	tv := []struct {
		key, title, previous  string
		year, total, progress int
		season                int32
	}{
		{"classroom-2017-tv", "Classroom of the Elite", "", 2017, 12, 2, 1},
		{"classroom-2022-tv", "Classroom of the Elite Season 2", "classroom-2017-tv", 2022, 13, 3, 2},
		{"classroom-2024-tv", "Classroom of the Elite Season 3", "classroom-2022-tv", 2024, 13, 4, 3},
		{"eighty-six-original-tv", "86 Eighty-Six", "", 2021, 23, 12, 0},
		{"kaiju-no-8-2024-tv", "Kaiju No. 8", "", 2024, 12, 12, 1},
		{"kaiju-no-8-2025-tv", "Kaiju No. 8 Season 2", "kaiju-no-8-2024-tv", 2025, 11, 11, 2},
	}
	tvID := func(key string) string { return previewTitleID("offline-preview-reviewed-tv-numbering", key).String() }
	for query, n := range map[string]int{"Classroom of the Elite": 3, "86 Eighty-Six": 1, "Kaiju No. 8": 2} {
		var results list
		call("GET", "/anime?mediaType=TV&q="+url.QueryEscape(query), "", nil, 200, &results)
		if len(results.Items) != n {
			t.Fatalf("%s: wrong number of tracked editions, got %d", query, len(results.Items))
		}
	}
	for _, w := range tv {
		var d store.CatalogDetails
		call("GET", "/anime/"+tvID(w.key)+"/details", "", nil, 200, &d)
		a := d.Anime
		wantDays := 0
		var wantGenres []string
		switch w.key {
		case "kaiju-no-8-2025-tv":
			wantDays = 11
			wantGenres = []string{"Action"}
		case "eighty-six-original-tv":
			wantGenres = []string{"Action", "Sci-Fi"}
		}
		if a.Title != w.title || a.Status != "FINISHED" || a.MediaType != "TV" || a.ReleaseYear != w.year ||
			!a.EpisodeCountKnown || a.EpisodeCount != w.total || d.SeasonNumber != w.season ||
			d.Provider != "offline-preview-reviewed-tv-numbering" || d.PartNumber != 0 ||
			len(d.Episodes) != 0 || len(d.ConfirmedEpisodeDates) != wantDays || d.PremierePlan != nil ||
			!slices.Equal(d.Genres, wantGenres) || len(d.CuratedFeatures) != 0 {
			t.Fatalf("unexpected exact edition, evidence or scope for %s", w.title)
		}
		if w.previous != "" && !slices.ContainsFunc(d.Relations, func(r store.CatalogRelation) bool {
			return r.AnimeID == tvID(w.previous) && r.Type == "PREQUEL"
		}) {
			t.Fatalf("missing distinct prequel for %s", w.title)
		}
		var entry store.Entry
		call("POST", "/tracker", login.Token, map[string]any{
			"animeId": tvID(w.key), "watchStatus": "WATCHING", "episodesWatched": w.progress,
		}, 201, &entry)
		if entry.AnimeID != tvID(w.key) || entry.EpisodesWatched != w.progress || entry.TotalEpisodes != w.total {
			t.Fatalf("edition-local progress and count disagree for %s", w.title)
		}
	}
	call("GET", "/tracker", login.Token, nil, 200, &library)
	if len(library.Items) != 12 {
		t.Fatal("an installment overwrote existing or newly tracked progress")
	}
	for _, w := range tv {
		if !slices.ContainsFunc(library.Items, func(entry store.Entry) bool {
			return entry.AnimeID == tvID(w.key) && entry.EpisodesWatched == w.progress && entry.TotalEpisodes == w.total
		}) {
			t.Fatalf("saved progress crossed an edition boundary for %s", w.title)
		}
	}

	// The catalog knows the exact second-season total but no dubbed or
	// subtitled total. Exercise the same deterministic endpoint as the UI.
	for _, q := range []struct {
		question, track string
		wantTotal       bool
	}{
		{"این انیمه چند قسمته؟", "", true},
		{"این فصل چند قسمت دوبله داره؟", "", false},
		{"How many episodes are dubbed?", "", false},
		{"How many dubbed episodes does this have?", "DUB", false},
	} {
		key := tvID("kaiju-no-8-2025-tv")
		request := map[string]any{"animeIds": []string{key}, "question": q.question}
		if q.track != "" {
			request["releaseScope"] = map[string]string{"track": q.track}
		}
		var answer struct {
			TopicMatched bool
			Items        []struct {
				AnimeID  string
				Evidence []struct {
					Field  string
					Values []string
				}
			}
		}
		call("POST", "/analysis/catalog", "", request, 200, &answer)
		if len(answer.Items) != 1 || answer.Items[0].AnimeID != key || answer.TopicMatched != q.wantTotal {
			t.Fatalf("unexpected catalog answer scope for %q", q.question)
		}
		found := false
		for _, f := range answer.Items[0].Evidence {
			if f.Field == "episodeCount" {
				found = true
				if !q.wantTotal || !slices.Equal(f.Values, []string{"11"}) {
					t.Fatalf("episode count incorrectly answered %q: %v", q.question, f.Values)
				}
			}
		}
		if found != q.wantTotal {
			t.Fatalf("incorrect count evidence for %q", q.question)
		}
	}

	// Historical Japanese television days, not timed release or Dub/Sub
	// evidence. The finale is #23 in series numbering, not local #23.
	for _, q := range []struct {
		question, track, wantDay, wantRef string
		episode                           int
	}{
		{"When did episode 1 air?", "", "2025-07-19", "202507/28669_202507192300.html", 1},
		{"قسمت ۴ کی پخش شد؟", "", "2025-08-09", "202508/28669_202508092315.html", 4},
		{"قسمت ۱۱ کی پخش شد؟", "", "2025-09-27", "202509/28669_202509272315.html", 11},
		{"قسمت ۱۱ کی پخش شد؟", "", "", "", 1},
		{"When did episode 23 air?", "", "", "", 23},
		{"When did episode 11 air?", "SUB", "", "", 11},
		{"When did episode 11 air?", "DUB", "", "", 11},
	} {
		key := tvID("kaiju-no-8-2025-tv")
		request := map[string]any{
			"animeIds": []string{key}, "question": q.question,
			"releaseScope": map[string]any{"episodeNumber": q.episode, "track": q.track},
		}
		var answer struct {
			Items []struct {
				AnimeID  string
				Evidence []struct {
					Field                 string
					ConfirmedEpisodeDates []store.CatalogConfirmedEpisodeDate
					EpisodeFacts          []json.RawMessage
				}
			}
		}
		call("POST", "/analysis/catalog", "", request, 200, &answer)
		if len(answer.Items) != 1 || answer.Items[0].AnimeID != key || len(answer.Items[0].Evidence) != 1 {
			t.Fatalf("unrecognized historical date question %q", q.question)
		}
		e := answer.Items[0].Evidence[0]
		if e.Field != "confirmedReleases" || len(e.EpisodeFacts) != 0 {
			t.Fatalf("a day changed the release evidence type: %q %+v", q.question, e)
		}
		if q.wantDay == "" {
			if len(e.ConfirmedEpisodeDates) != 0 {
				t.Fatalf("a terrestrial date escaped its scope: %q %+v", q.question, e)
			}
		} else if len(e.ConfirmedEpisodeDates) != 1 || e.ConfirmedEpisodeDates[0].Number != q.episode ||
			e.ConfirmedEpisodeDates[0].Date != q.wantDay ||
			e.ConfirmedEpisodeDates[0].Reference != "https://www.tv-tokyo.co.jp/broad_tvtokyo/program/detail/"+q.wantRef {
			t.Fatalf("wrong historical terrestrial broadcast day or citation: %q %+v", q.question, e)
		}
	}

	var effects int
	if err := admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM airing_schedule) + (SELECT count(*) FROM domain_events)
	    + (SELECT count(*) FROM notifications) + (SELECT count(*) FROM release_email_jobs)
	    + (SELECT count(*) FROM catalog_fetch_jobs)`).Scan(&effects); err != nil || effects != 0 {
		t.Fatal("the reviewed broadcaster additions generated timed rows, jobs or notices")
	}
}
