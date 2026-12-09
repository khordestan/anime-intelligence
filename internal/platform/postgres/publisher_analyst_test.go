package postgres_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
	"github.com/khordestan/anime-intelligence/internal/platform/catalogsync"
)

func TestPublisherAnalystSeparatesHistoryFromUnknownSequelDates(t *testing.T) {
	db, owner, _, _ := testDB(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 9, 3, 0, 0, 0, time.UTC)
	importSnapshot := func(name string) string {
		t.Helper()
		file, err := os.Open(filepath.Join("..", "..", "..", "docs", "evidence", name, "catalog.json"))
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		s, err := feed.Decode(file, now)
		if err != nil {
			t.Fatal(err)
		}
		queueExec(t, owner, `INSERT INTO data_sources(provider_key,display_name,enabled,policy_url)
			VALUES($1,'Offline release-intent test',true,'https://example.test/only-test')`, s.Provider)
		result, err := catalogsync.Import(ctx, owner, s, now)
		if err != nil || result.Titles != len(s.Titles) || result.ReleaseEvents != 0 || result.ScheduleRevisions != 0 {
			t.Fatalf("fixture import: %+v %v", result, err)
		}
		return s.Provider
	}
	doro, tv := importSnapshot("preview-dorohedoro"), importSnapshot("preview-tv")
	h := httpapi.NewPostgresRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db)
	call := func(method, path string, body any) *httptest.ResponseRecorder {
		t.Helper()
		encoded, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		q := httptest.NewRequest(method, "/api/v1"+path, bytes.NewReader(encoded))
		q.Header.Set("Content-Type", "application/json")
		r := httptest.NewRecorder()
		h.ServeHTTP(r, q)
		if r.Code != http.StatusOK {
			t.Fatalf("HTTP %d: %s", r.Code, r.Body.String())
		}
		return r
	}
	lookup := func(provider, key string) string {
		t.Helper()
		r := call(http.MethodGet, "/anime/lookup?provider="+provider+"&externalId="+key, nil)
		var d struct{ ID string }
		if err := json.Unmarshal(r.Body.Bytes(), &d); err != nil || d.ID == "" {
			t.Fatalf("lookup: %s", r.Body)
		}
		return d.ID
	}
	s2, s3, naruto := lookup(doro, "season-2"), lookup(doro, "season-3"), lookup(tv, "C10296")
	for _, c := range []struct {
		name, anime, question, field, date, cite string
		scope                                    map[string]any
		values                                   []string
	}{
		{name: "future-English", anime: s3, question: "When does Dorohedoro Season 3 come out?", field: "upcomingSchedule"},
		{name: "future-Persian", anime: s3, question: "فصل ۳ دوروهِدورو کی میاد؟", field: "upcomingSchedule"},
		{name: "history-English", anime: s2, question: "When did episode 6 of Dorohedoro come out?", field: "confirmedReleases",
			scope: map[string]any{"episodeNumber": 6}, date: "2026-04-22", cite: "https://dorohedoro.net/news/news_20260428_01.html"},
		{name: "history-Persian", anime: s2, question: "قسمت ششم دوروهِدورو چه روزی اومد؟", field: "confirmedReleases",
			scope: map[string]any{"episodeNumber": 6}, date: "2026-04-22", cite: "https://dorohedoro.net/news/news_20260428_01.html"},
		{name: "no-dub-evidence", anime: s2, question: "When did the dub for episode 11 come out?", field: "confirmedReleases",
			scope: map[string]any{"episodeNumber": 11, "track": "DUB"}},
		{name: "real-catalog-count", anime: naruto, question: "How many episodes are in the original Naruto?", field: "episodeCount", values: []string{"220"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			body := map[string]any{"question": c.question, "animeIds": []string{c.anime}}
			if c.scope != nil {
				body["releaseScope"] = c.scope
			}
			r := call(http.MethodPost, "/analysis/catalog", body)
			var answer struct {
				TopicMatched bool
				Items        []struct {
					AnimeID  string
					Evidence []struct {
						Field                 string
						Values                []string
						ConfirmedEpisodeDates []struct {
							Number          int
							Date, Reference string
						}
						EpisodeFacts []json.RawMessage
					}
				}
			}
			if err := json.Unmarshal(r.Body.Bytes(), &answer); err != nil || !answer.TopicMatched ||
				len(answer.Items) != 1 || answer.Items[0].AnimeID != c.anime || len(answer.Items[0].Evidence) != 1 {
				t.Fatalf("unexpected answer: %s", r.Body)
			}
			fact := answer.Items[0].Evidence[0]
			if fact.Field != c.field || len(fact.EpisodeFacts) != 0 ||
				len(fact.Values) != len(c.values) || len(c.values) > 0 && !reflect.DeepEqual(fact.Values, c.values) {
				t.Fatalf("incorrect evidence: %s", r.Body)
			}
			dates := fact.ConfirmedEpisodeDates
			if c.date == "" {
				if len(dates) != 0 {
					t.Fatalf("date evidence escaped scope: %s", r.Body)
				}
			} else if len(dates) != 1 || dates[0].Date != c.date || dates[0].Reference != c.cite || dates[0].Number != 6 {
				t.Fatalf("incorrect date evidence: %s", r.Body)
			}
		})
	}
}
