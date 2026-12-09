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
		if i >= 1 && i <= 3 {
			if !slices.ContainsFunc(d.Relations, func(r store.CatalogRelation) bool {
				return r.AnimeID == id(want[i-1].key) && r.Type == "PREQUEL"
			}) {
				t.Fatalf("missing distinct prequel for %s", w.title)
			}
		}
		if i <= 3 {
			var entry store.Entry
			call("POST", "/tracker", login.Token, map[string]any{
				"animeId": id(w.key), "watchStatus": "WATCHING", "episodesWatched": 1,
			}, 201, &entry)
			if entry.TotalEpisodes != w.total || entry.AnimeID != id(w.key) {
				t.Fatalf("tracker conflated counts for %s", w.title)
			}
		}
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
	if len(library.Items) != 4 {
		t.Fatal("tracking distinct Ippo editions overwrote existing progress")
	}
	var effects int
	if err := admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM airing_schedule) + (SELECT count(*) FROM domain_events)
	    + (SELECT count(*) FROM notifications) + (SELECT count(*) FROM release_email_jobs)
	    + (SELECT count(*) FROM catalog_fetch_jobs)`).Scan(&effects); err != nil || effects != 0 {
		t.Fatal("the reviewed broadcaster additions generated timed rows, jobs or notices")
	}
}
