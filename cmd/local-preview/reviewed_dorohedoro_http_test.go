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
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
	"github.com/khordestan/anime-intelligence/internal/platform/catalogsync"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

func TestReviewedDoroDatesStaySilentForExistingFollowers(t *testing.T) {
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
	raw, err := os.ReadFile(doroFixture)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	full, err := decodeDoroRehearsal(bytes.NewReader(raw), now)
	if err != nil {
		t.Fatal(err)
	}
	old := full
	old.Titles = append([]feed.Title(nil), full.Titles...)
	old.Titles[1].ConfirmedEpisodeDates = []feed.ConfirmedEpisodeDate{doroSeasonTwoDays[5], doroSeasonTwoDays[10]}
	old.ObservedAt = full.ObservedAt.Add(-time.Hour)
	if err := seedNewPreviewSnapshot(ctx, admin, old, now, "Offline preview: reviewed Dorohedoro release days", doroReview, 2); err != nil {
		t.Fatal(err)
	}
	animeID := func(season string) string { return previewTitleID(doroProvider, "season-"+season).String() }
	var tokens [2]string
	var saved [2][]store.Entry
	for i, email := range []string{previewEmail, secondEmail} {
		pass := []string{state.keys.First, state.keys.Second}[i]
		if err := createSyntheticAccount(ctx, db, email, pass); err != nil {
			t.Fatal(err)
		}
		login, err := db.Login(ctx, email, pass)
		if err != nil {
			t.Fatal(err)
		}
		tokens[i] = login.Token
		repo := db.Repository(login.Token)
		if _, err := repo.Add(ctx, animeID("1"), "COMPLETED", 12); err != nil {
			t.Fatal(err)
		}
		if ok, err := repo.FollowScope(ctx, animeID("1"), "SUB", []string{"FRANCHISE", "ANIME"}[i]); err != nil || !ok {
			t.Fatal("synthetic follow not recorded")
		}
		saved[i], err = repo.Library(ctx)
		if err != nil || len(saved[i]) != 1 {
			t.Fatal("synthetic watch history not recorded")
		}
	}
	out, err := catalogsync.Import(ctx, admin, full, now)
	if err != nil || out.ConfirmedEpisodeDateRows != 11 || out.ReleaseEvents != 0 || out.SeasonAnnouncements != 0 || out.ScheduleRevisions != 0 {
		t.Fatalf("date replay made release or relationship changes: %+v %v", out, err)
	}
	h := httpapi.NewLocalPreviewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db, 3000)
	call := func(method, path, body string, out any) {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body)))
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), out) != nil {
			t.Fatalf("catalog request failed: %s %d", path, w.Code)
		}
	}
	for i := range 3 {
		var d store.CatalogDetails
		call("GET", "/anime/"+animeID([]string{"1", "2", "3"}[i])+"/details", "", &d)
		expected := 0
		if i == 1 {
			expected = 11
		}
		if len(d.ConfirmedEpisodeDates) != expected || len(d.Episodes) != 0 || d.SeasonNumber != int32(i+1) {
			t.Fatalf("date evidence crossed scope or created a timed row in season %d: %+v", i+1, d)
		}
		for j, day := range d.ConfirmedEpisodeDates {
			if day.Number != j+1 || day.Date != doroSeasonTwoDays[j].Date || day.Reference != doroSeasonTwoDays[j].Reference {
				t.Fatalf("wrong historical day or citation on episode %d: %+v", j+1, day)
			}
		}
		if i == 2 && (d.Anime.Status != "ANNOUNCED" || d.Anime.EpisodeCountKnown || d.Anime.ReleaseYear != 0) {
			t.Fatal("unconfirmed season three schedule was inferred")
		}
	}
	for _, tc := range []struct{ question, scope, day string }{
		{"", `{"episodeNumber":3}`, "2026-04-01"},
		{"", `{"episodeNumber":15}`, ""},
		{"", `{"episodeNumber":3,"track":"SUB"}`, ""},
		{"قسمت ۳ کی منتشر شد؟", `{"episodeNumber":3}`, "2026-04-01"},
		{"قسمت ۶ کی منتشر شد؟", "", ""},
		{"قسمت ۶ کی منتشر شد؟", `{"episodeNumber":3}`, ""},
		{"قسمت ۶ کی منتشر شد؟", `{"episodeNumber":6}`, "2026-04-22"},
		{"When did episode #6 air?", `{"episodeNumber":6}`, "2026-04-22"},
		{"When did episodes 3–6 air?", `{"episodeNumber":3}`, ""},
		{"قسمت ۳ دوبله کی منتشر شد؟", `{"episodeNumber":3}`, ""},
		{"When did the dub for episode 3 come out?", `{"episodeNumber":3,"track":"DUB"}`, ""},
		{"قسمت ۳ با زیرنویس کی پخش شد؟", `{"episodeNumber":3,"track":"DUB"}`, ""},
	} {
		var result struct {
			Items []struct {
				Evidence []struct {
					Field                 string
					ConfirmedEpisodeDates []store.CatalogConfirmedEpisodeDate
					EpisodeFacts          []json.RawMessage
				}
			}
		}
		selector := `"topics":["confirmedReleases"]`
		if tc.question != "" {
			raw, _ := json.Marshal(tc.question)
			selector = `"question":` + string(raw)
		}
		body := `{` + selector + `,"animeIds":["` + animeID("2") + `"]`
		if tc.scope != "" {
			body += `,"releaseScope":` + tc.scope
		}
		call("POST", "/analysis/catalog", body+`}`, &result)
		if len(result.Items) != 1 || len(result.Items[0].Evidence) != 1 || result.Items[0].Evidence[0].Field != "confirmedReleases" {
			t.Fatalf("missing release evidence topic for %q: %+v", tc.question, result)
		}
		evidence := result.Items[0].Evidence[0]
		if len(evidence.EpisodeFacts) != 0 || (tc.day == "" && len(evidence.ConfirmedEpisodeDates) != 0) ||
			(tc.day != "" && (len(evidence.ConfirmedEpisodeDates) != 1 || evidence.ConfirmedEpisodeDates[0].Date != tc.day)) {
			t.Errorf("wrong release analysis scope: %q %s %+v", tc.question, tc.scope, evidence)
		}
	}
	for i, token := range tokens {
		repo := db.Repository(token)
		entries, err := repo.Library(ctx)
		if err != nil || !reflect.DeepEqual(saved[i], entries) {
			t.Fatal("existing watch history changed")
		}
		follows, err := repo.Follows(ctx)
		if err != nil || len(follows) != 1 || follows[0].AnimeID != animeID("1") {
			t.Fatal("existing follow changed")
		}
	}
	var effects int
	if err := admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM airing_schedule)+(SELECT count(*) FROM domain_events)+
  (SELECT count(*) FROM notifications)+(SELECT count(*) FROM release_email_jobs)`).Scan(&effects); err != nil || effects != 0 {
		t.Fatalf("historical observations generated a schedule or alert: %d %v", effects, err)
	}
}
