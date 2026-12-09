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
	"strings"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

func TestBlackCloverPreviewUsesInstallmentEpisodeNumbers(t *testing.T) {
	s := blackCloverBundle(time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC))
	if err := s.Validate(s.ObservedAt); err != nil {
		t.Fatal(err)
	}
	for i, want := range []struct {
		number int
		day    string
	}{
		{170, "2021-03-30"}, {1, "2026-10-03"},
	} {
		title := s.Titles[i]
		dates := title.ConfirmedEpisodeDates
		if title.SeasonNumber != int32(i+1) || len(title.Episodes) != 0 ||
			len(dates) != []int{1, 10}[i] || dates[0].Number != want.number || dates[0].Date != want.day {
			t.Fatalf("wrong installment fact: %+v", title)
		}
	}
	if s.Titles[0].EpisodeCount == nil || *s.Titles[0].EpisodeCount != 170 || s.Titles[1].EpisodeCount != nil ||
		!singlePrequel(s.Titles[1], s.Titles[0].ExternalID) {
		t.Fatal("cumulative numbering must not be used as an installment total or new entry")
	}
}

func TestFreshPreviewBlackCloverKeepsBroadcastEvidenceAndTrackingSeparate(t *testing.T) {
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
	defer state.close()
	admin, curator, db, stop, err := startDatabase(ctx, dir, cleanEnv(dir, "127.0.0.1:8080"), state)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	defer admin.Close(ctx)
	defer curator.Close(ctx)
	defer db.Close()
	now := time.Now().UTC()
	const lookalike = "ca411754-f51d-4c33-87d1-fac06cf68d33"
	if _, err := admin.Exec(ctx, "INSERT INTO anime(id,canonical_title) VALUES($1,'Black-Clover: Season 2')", lookalike); err != nil {
		t.Fatal(err)
	}
	if err := seedBlackClover(ctx, admin, now); err == nil {
		t.Fatal("accepted an unmapped lookalike")
	}
	var rows int
	if err := admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM data_sources WHERE provider_key=$1)+
		(SELECT count(*) FROM anime_external_ids WHERE provider=$1)`, blackCloverProvider).Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("conflicting title left partial source or identity: %d %v", rows, err)
	}
	if _, err := admin.Exec(ctx, "DELETE FROM anime WHERE id=$1", lookalike); err != nil {
		t.Fatal(err)
	}
	if err := seedPreviewCatalog(ctx, admin, curator, now); err != nil {
		t.Fatal(err)
	}
	h := httpapi.NewLocalPreviewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db, 3000)
	request := func(method, path string, body any, into any) {
		t.Helper()
		var encoded []byte
		if body != nil {
			encoded, err = json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, path, bytes.NewReader(encoded)))
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), into) != nil {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
		}
	}
	var list struct{ Items []store.Anime }
	request("GET", "/api/v1/anime?q=Black+Clover&limit=100", nil, &list)
	if len(list.Items) != 2 {
		t.Fatalf("wrong search result: %+v", list.Items)
	}
	var one, two store.CatalogDetails
	for _, a := range list.Items {
		switch a.Title {
		case "Black Clover":
			request("GET", "/api/v1/anime/"+a.ID+"/details", nil, &one)
		case "Black Clover Season 2":
			request("GET", "/api/v1/anime/"+a.ID+"/details", nil, &two)
		}
	}
	wantOne := store.CatalogConfirmedEpisodeDate{Number: 170, Date: "2021-03-30", Reference: blackCloverFinale}
	wantTwo := []store.CatalogConfirmedEpisodeDate{
		{Number: 1, Date: "2026-10-03", Reference: blackCloverPremiere},
		{Number: 2, Date: "2026-10-10"},
		{Number: 3, Date: "2026-10-17"},
		{Number: 4, Date: "2026-10-24"},
		{Number: 5, Date: "2026-10-31"},
		{Number: 6, Date: "2026-11-07"},
		{Number: 7, Date: "2026-11-14"},
		{Number: 8, Date: "2026-11-21"},
		{Number: 9, Date: "2026-11-28"},
		{Number: 10, Date: "2026-12-05"},
	}
	if len(two.ConfirmedEpisodeDates) != len(wantTwo) {
		t.Fatalf("got %d historical season-two dates, want %d", len(two.ConfirmedEpisodeDates), len(wantTwo))
	}
	for i, date := range two.ConfirmedEpisodeDates {
		if i > 0 {
			if !strings.HasPrefix(date.Reference, "https://www.crunchyroll.com/") {
				t.Fatalf("episode %d does not have a distributor citation: %+v", i+1, date)
			}
			wantTwo[i].Reference = date.Reference
		}
	}
	if one.Anime.ID == "" || two.Anime.ID == "" || one.Anime.ID == two.Anime.ID ||
		!one.Anime.EpisodeCountKnown || one.Anime.EpisodeCount != 170 || two.Anime.EpisodeCountKnown ||
		one.SeasonNumber != 1 || two.SeasonNumber != 2 || one.Provider != blackCloverProvider || two.Provider != blackCloverProvider ||
		len(one.Episodes) != 0 || len(two.Episodes) != 0 ||
		!reflect.DeepEqual(one.ConfirmedEpisodeDates, []store.CatalogConfirmedEpisodeDate{wantOne}) ||
		!reflect.DeepEqual(two.ConfirmedEpisodeDates, wantTwo) ||
		len(one.Relations) != 1 || one.Relations[0].Type != "SEQUEL" || one.Relations[0].AnimeID != two.Anime.ID ||
		len(two.Relations) != 1 || two.Relations[0].Type != "PREQUEL" || two.Relations[0].AnimeID != one.Anime.ID {
		t.Fatalf("incorrect separate seasons or broadcast-only evidence: %+v / %+v", one, two)
	}
	for _, tc := range []struct {
		number int
		track  string
		want   int
	}{
		{170, "", 0}, {1, "", 1}, {10, "", 1}, {11, "", -1}, {171, "", -1}, {180, "", -1}, {10, "SUB", -1}, {10, "DUB", -1},
	} {
		var got struct {
			Items []struct {
				AnimeID  string
				Evidence []struct {
					ConfirmedEpisodeDates []store.CatalogConfirmedEpisodeDate
					EpisodeFacts          []json.RawMessage
				}
			}
		}
		request("POST", "/api/v1/analysis/catalog", map[string]any{
			"topics": []string{"confirmedReleases"}, "animeIds": []string{one.Anime.ID, two.Anime.ID},
			"releaseScope": map[string]any{"episodeNumber": tc.number, "track": tc.track},
		}, &got)
		if len(got.Items) != 2 || got.Items[0].AnimeID != one.Anime.ID || got.Items[1].AnimeID != two.Anime.ID {
			t.Fatalf("analysis changed selected identities: %+v", got)
		}
		for i, result := range got.Items {
			var dates []store.CatalogConfirmedEpisodeDate
			for _, fact := range result.Evidence {
				dates = append(dates, fact.ConfirmedEpisodeDates...)
				if len(fact.EpisodeFacts) != 0 {
					t.Fatal("historical broadcast day was promoted to timestamp/track confirmation")
				}
			}
			var want []store.CatalogConfirmedEpisodeDate
			if i == tc.want {
				expected := wantOne
				if i == 1 {
					expected = wantTwo[tc.number-1]
				}
				want = []store.CatalogConfirmedEpisodeDate{expected}
			}
			if !reflect.DeepEqual(dates, want) {
				t.Fatalf("episode %d %s title %d: got %+v, want %+v", tc.number, tc.track, i, dates, want)
			}
		}
	}
	if err := createSyntheticAccount(ctx, db, previewEmail, state.keys.First); err != nil {
		t.Fatal(err)
	}
	login, err := db.Login(ctx, previewEmail, state.keys.First)
	if err != nil {
		t.Fatal(err)
	}
	repo := db.Repository(login.Token)
	for id, progress := range map[string]int{one.Anime.ID: 169, two.Anime.ID: 1} {
		if _, err := repo.Add(ctx, id, "WATCHING", progress); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := repo.Library(ctx)
	if err != nil || len(entries) != 2 {
		t.Fatalf("separate tracker entries not found: %+v %v", entries, err)
	}
	progress := map[string]int{}
	for _, e := range entries {
		progress[e.AnimeID] = e.EpisodesWatched
	}
	if progress[one.Anime.ID] != 169 || progress[two.Anime.ID] != 1 {
		t.Fatalf("installment progress was combined: %+v", progress)
	}
	if err := admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM airing_schedule)+(SELECT count(*) FROM domain_events)+
		(SELECT count(*) FROM notifications)+(SELECT count(*) FROM release_email_jobs)`).Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("date-only broadcast facts caused release side effects: %d %v", rows, err)
	}
}
