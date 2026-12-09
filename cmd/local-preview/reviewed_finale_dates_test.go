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
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

func TestFreshPreviewFinalesKeepBroadcastScope(t *testing.T) {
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
	defer state.close()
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
	h := httpapi.NewLocalPreviewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db, 3000)
	call := func(method, path string, body any, out any) {
		t.Helper()
		encoded, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, path, bytes.NewReader(encoded)))
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), out) != nil {
			t.Fatalf("catalog request failed: %s %d", path, w.Code)
		}
	}
	type analysisAnswer struct {
		Engine       string
		TopicMatched bool
		Items        []struct {
			AnimeID  string
			Evidence []struct {
				Field                 string
				Values                []string
				ConfirmedEpisodeDates []store.CatalogConfirmedEpisodeDate
				EpisodeFacts          []json.RawMessage
			}
		}
	}
	assertFinale := func(id string, body map[string]any, expected []store.CatalogConfirmedEpisodeDate) {
		t.Helper()
		body["animeIds"] = []string{id}
		var answer analysisAnswer
		call("POST", "/api/v1/analysis/catalog", body, &answer)
		if answer.Engine != "catalog-facts-v1" || !answer.TopicMatched ||
			len(answer.Items) != 1 || answer.Items[0].AnimeID != id || len(answer.Items[0].Evidence) != 1 {
			t.Fatalf("wrong final episode answer for %v: %+v", body, answer)
		}
		fact := answer.Items[0].Evidence[0]
		if fact.Field != "finalEpisodeDate" || len(fact.Values)+len(fact.EpisodeFacts) != 0 ||
			!slices.Equal(fact.ConfirmedEpisodeDates, expected) {
			t.Fatalf("incorrect final episode evidence for %s: %+v", id, fact)
		}
	}
	type dateRow struct{ day, source string }
	type list struct{ Items []store.Anime }
	for _, tc := range []struct {
		title, provider, key string
		first                int
		dates                [3]dateRow
	}{
		{"Naruto", "offline-preview-reviewed-tv", "C10296", 218, [3]dateRow{
			{"2007-01-25", "https://www.tv-tokyo.co.jp/contents/naruto2002/trailer.html"},
			{"2007-02-01", "https://www.tv-tokyo.co.jp/contents/naruto2002/trailer.html"},
			{"2007-02-08", "https://www.tv-tokyo.co.jp/contents/naruto2002/trailer.html"},
		}},
		{"Naruto Shippuden", classicBatchProvider, "naruto-shippuden", 498, [3]dateRow{
			{"2017-03-09", "https://www.tv-tokyo.co.jp/anime/naruto/sp/episodes/episodes41/index.html"},
			{"2017-03-16", "https://www.tv-tokyo.co.jp/anime/naruto/sp/episodes/episodes41/index.html"},
			{"2017-03-23", "https://www.tv-tokyo.co.jp/anime/naruto/sp/episodes/episodes41/index.html"},
		}},
		{"Bleach", "offline-preview-reviewed-tv", "C10997", 364, [3]dateRow{
			{"2012-03-13", "https://www.tv-tokyo.co.jp/broad_tvtokyo/program/detail/201203/10155_201203131800.html"},
			{"2012-03-20", "https://www.tv-tokyo.co.jp/broad_tvtokyo/program/detail/201203/10155_201203201800.html"},
			{"2012-03-27", "https://www.tv-tokyo.co.jp/broad_tvtokyo/program/detail/201203/10155_201203271800.html"},
		}},
		{"Bleach: Thousand-Year Blood War", bleachPreviewProvider, bleachWarKey, 48, [3]dateRow{
			{"2026-09-12", "https://www.tv-tokyo.co.jp/broad_tvtokyo/program/detail/202609/27169_202609122300.html"},
			{"2026-10-20", "https://www.tv-tokyo.co.jp/broad_tvtokyo/program/detail/202610/27169_202610192400.html"},
			{"2026-10-27", "https://www.tv-tokyo.co.jp/broad_tvtokyo/program/detail/202610/27169_202610262400.html"},
		}},
	} {
		var rows list
		query := "/api/v1/anime?q=" + url.QueryEscape(tc.title)
		call("GET", query, nil, &rows)
		id := ""
		for _, title := range rows.Items {
			if title.Title == tc.title {
				if id != "" {
					t.Fatal("duplicate exact title")
				}
				id = title.ID
			}
		}
		if id == "" || id != previewTitleID(tc.provider, tc.key).String() {
			t.Fatalf("missing exact preview identity: %s", tc.title)
		}
		var d store.CatalogDetails
		call("GET", "/api/v1/anime/"+id+"/details", nil, &d)
		var want []store.CatalogConfirmedEpisodeDate
		for i, value := range tc.dates {
			want = append(want, store.CatalogConfirmedEpisodeDate{Number: tc.first + i, Date: value.day, Reference: value.source})
		}
		if d.Provider != tc.provider || d.Anime.Status != "FINISHED" || len(d.Episodes) != 0 || !d.Anime.EpisodeCountKnown ||
			d.Anime.EpisodeCount != tc.first+2 || !slices.Equal(d.ConfirmedEpisodeDates, want) {
			t.Fatalf("wrong historical dates for %s: %+v", tc.title, d.ConfirmedEpisodeDates)
		}
		for _, body := range []map[string]any{
			{"topics": []string{"finalEpisodeDate"}},
			{"question": "When did the final episode air?"},
			{"question": "قسمت آخر کی پخش شد؟"},
		} {
			assertFinale(id, body, want[2:])
		}
		for _, scope := range []map[string]any{
			{"episodeNumber": tc.first + 2}, {"episodeNumber": tc.first + 2, "track": "SUB"},
			{"episodeNumber": tc.first + 2, "track": "DUB"}, {"episodeNumber": tc.first - 1},
		} {
			var answer struct {
				Engine string
				Items  []struct {
					AnimeID  string
					Evidence []struct {
						Field                 string
						ConfirmedEpisodeDates []store.CatalogConfirmedEpisodeDate
						EpisodeFacts          []json.RawMessage
					}
				}
			}
			call("POST", "/api/v1/analysis/catalog", map[string]any{
				"topics": []string{"confirmedReleases"}, "animeIds": []string{id}, "releaseScope": scope,
			}, &answer)
			if answer.Engine != "catalog-facts-v1" || len(answer.Items) != 1 || answer.Items[0].AnimeID != id ||
				len(answer.Items[0].Evidence) != 1 {
				t.Fatalf("wrong evidence response for %s", tc.title)
			}
			fact := answer.Items[0].Evidence[0]
			var dates []store.CatalogConfirmedEpisodeDate
			if scope["episodeNumber"] == tc.first+2 && scope["track"] == nil {
				dates = want[2:]
			}
			if fact.Field != "confirmedReleases" || len(fact.EpisodeFacts) != 0 || !slices.Equal(fact.ConfirmedEpisodeDates, dates) {
				t.Fatalf("incorrect scoped evidence for %s: %+v", tc.title, fact)
			}
		}
		call("GET", query+"&confirmedRelease=true", nil, &rows)
		if len(rows.Items) != 0 {
			t.Fatal("a calendar day implied confirmed availability")
		}
	}
	// The latest reviewed date does not establish a finale in a season
	// with no known total. The public route must show unknown instead.
	assertFinale(previewTitleID(blackCloverProvider, "second-tv-2026").String(),
		map[string]any{"question": "قسمت پایانی چه روزی پخش شد؟"}, nil)
	// Direct finale evidence is deliberately distinct from an explicit
	// numbered-episode or track request.
	scoped, err := json.Marshal(map[string]any{
		"topics": []string{"finalEpisodeDate"}, "releaseScope": map[string]any{"track": "DUB"},
		"animeIds": []string{previewTitleID(blackCloverProvider, "original-tv-2017").String()},
	})
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/api/v1/analysis/catalog", bytes.NewReader(scoped)))
	if w.Code != 400 {
		t.Fatalf("accepted a scoped direct finale topic: %d", w.Code)
	}
	var sideEffects int
	if err := admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM airing_schedule)+(SELECT count(*) FROM domain_events)+
		(SELECT count(*) FROM notifications)+(SELECT count(*) FROM release_email_jobs)`).Scan(&sideEffects); err != nil || sideEffects != 0 {
		t.Fatalf("historical broadcasts generated a release or delivery side effect: %d %v", sideEffects, err)
	}
}

func TestReviewedFinalesRejectAmbiguousOrAlreadyDatedInstallment(t *testing.T) {
	newSnapshot := func() feed.Snapshot {
		count := 50
		return feed.Snapshot{Provider: bleachPreviewProvider, Titles: []feed.Title{{
			ExternalID: bleachWarKey, Title: bleachWarTitle, MediaType: "TV", Status: "FINISHED", ReleaseYear: 2022, EpisodeCount: &count,
		}}}
	}
	original := newSnapshot()
	updated, count, err := withReviewedFinaleDates(original)
	if err != nil || count != 3 || len(updated.Titles[0].ConfirmedEpisodeDates) != 3 || len(original.Titles[0].ConfirmedEpisodeDates) != 0 {
		t.Fatalf("update did not keep the original snapshot untouched: %v", err)
	}
	for name, modify := range map[string]func(*feed.Snapshot){
		"wrong title":   func(s *feed.Snapshot) { s.Titles[0].Title = "Bleach" },
		"releasing":     func(s *feed.Snapshot) { s.Titles[0].Status = "RELEASING" },
		"wrong count":   func(s *feed.Snapshot) { *s.Titles[0].EpisodeCount = 366 },
		"wrong key":     func(s *feed.Snapshot) { s.Titles[0].ExternalID = bleachClassicKey },
		"duplicate key": func(s *feed.Snapshot) { s.Titles = append(s.Titles, s.Titles[0]) },
		"earlier date":  func(s *feed.Snapshot) { s.Titles[0].ConfirmedEpisodeDates = updated.Titles[0].ConfirmedEpisodeDates },
	} {
		t.Run(name, func(t *testing.T) {
			s := newSnapshot()
			modify(&s)
			projection, added, err := withReviewedFinaleDates(s)
			if err == nil || added != 0 || len(projection.Titles) != 0 {
				t.Fatal("accepted a conflicting installment")
			}
		})
	}
}
