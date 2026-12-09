package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

func TestFreshPreviewFrierenScopesSeasonsAndBroadcasts(t *testing.T) {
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
	var titles struct{ Items []store.Anime }
	call("GET", "/api/v1/anime?q=Frieren&limit=100", nil, &titles)
	if len(titles.Items) != 3 {
		t.Fatalf("expected three exact Frieren seasons, got %d", len(titles.Items))
	}
	expectations := []struct {
		key, name, status string
		year, total       int
		episodes          []int
		dates             []string
	}{
		{"frieren-s1", "Frieren: Beyond Journey's End", "FINISHED", 2023, 28,
			[]int{1, 2, 3, 4, 28}, []string{"2023-09-29", "2023-09-29", "2023-09-29", "2023-09-29", "2024-03-22"}},
		{"frieren-s2", "Frieren: Beyond Journey's End Season 2", "FINISHED", 2026, 10,
			[]int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}, []string{"2026-01-16", "2026-01-23", "2026-01-30", "2026-02-06", "2026-02-13", "2026-02-27", "2026-03-06", "2026-03-13", "2026-03-20", "2026-03-27"}},
		{"frieren-s3", "Frieren: Beyond Journey's End Season 3", "ANNOUNCED", 2027, 0, nil, nil},
	}
	var ids [3]string
	for i, want := range expectations {
		id := previewTitleID("offline-preview-reviewed-frieren", want.key).String()
		ids[i] = id
		if !slices.ContainsFunc(titles.Items, func(a store.Anime) bool { return a.ID == id && a.Title == want.name }) {
			t.Fatalf("missing exact installment %s", want.name)
		}
		var d store.CatalogDetails
		call("GET", "/api/v1/anime/"+id+"/details", nil, &d)
		if d.Provider != frierenPreviewProvider || d.SeasonNumber != int32(i+1) || d.Anime.Status != want.status ||
			d.Anime.ReleaseYear != want.year || d.Anime.EpisodeCountKnown != (i < 2) ||
			d.Anime.EpisodeCount != want.total || len(d.Episodes) != 0 || len(d.ConfirmedEpisodeDates) != len(want.episodes) {
			t.Fatalf("wrong identity, total or schedule for %s", want.name)
		}
		for j, date := range d.ConfirmedEpisodeDates {
			if date.Number != want.episodes[j] || date.Date != want.dates[j] ||
				!strings.HasPrefix(date.Reference, "https://frieren-anime.jp/") {
				t.Fatalf("wrong season-local day or missing citation: %+v", date)
			}
		}
		expectedEdges := 1
		if i == 1 {
			expectedEdges = 2
		}
		if len(d.Relations) != expectedEdges || (i > 0 && !slices.ContainsFunc(d.Relations, func(r store.CatalogRelation) bool {
			return r.AnimeID == ids[i-1] && r.Type == "PREQUEL"
		})) {
			t.Fatalf("wrong continuity for %s", want.name)
		}
		if i == 2 && !strings.Contains(d.Anime.Synopsis, "October 2027") {
			t.Fatal("announced season lost the month-only plan")
		}
	}
	for _, tc := range []struct {
		index, episode int
		track, day     string
	}{
		{0, 28, "", "2024-03-22"}, {1, 1, "", "2026-01-16"}, {1, 10, "", "2026-03-27"},
		{1, 29, "", ""}, {1, 10, "DUB", ""}, {1, 10, "SUB", ""}, {2, 1, "", ""},
	} {
		scope := map[string]any{"episodeNumber": tc.episode}
		if tc.track != "" {
			scope["track"] = tc.track
		}
		var result struct {
			Items []struct {
				Evidence []struct {
					Field                 string
					ConfirmedEpisodeDates []store.CatalogConfirmedEpisodeDate
					EpisodeFacts          []json.RawMessage
				}
			}
		}
		call("POST", "/api/v1/analysis/catalog", map[string]any{
			"topics": []string{"confirmedReleases"}, "animeIds": []string{ids[tc.index]}, "releaseScope": scope,
		}, &result)
		if len(result.Items) != 1 || len(result.Items[0].Evidence) != 1 {
			t.Fatal("missing exact scoped analysis")
		}
		fact := result.Items[0].Evidence[0]
		var days []string
		for _, x := range fact.ConfirmedEpisodeDates {
			if x.Number != tc.episode {
				t.Fatal("used the broadcaster's cumulative number rather than the season-local number")
			}
			days = append(days, x.Date)
		}
		var expected []string
		if tc.day != "" {
			expected = []string{tc.day}
		}
		if fact.Field != "confirmedReleases" || len(fact.EpisodeFacts) != 0 || !slices.Equal(days, expected) {
			t.Fatalf("inferred the wrong time, track or day: %+v", fact)
		}
	}
	for i, email := range []string{previewEmail, secondEmail} {
		password := []string{state.keys.First, state.keys.Second}[i]
		if err := createSyntheticAccount(ctx, db, email, password); err != nil {
			t.Fatal(err)
		}
		login, err := db.Login(ctx, email, password)
		if err != nil {
			t.Fatal(err)
		}
		repo := db.Repository(login.Token)
		want := expectations[i]
		if _, err := repo.Add(ctx, ids[i], "COMPLETED", want.total); err != nil {
			t.Fatal(err)
		}
		if found, err := repo.FollowScope(ctx, ids[i], []string{"SUB", "DUB"}[i], []string{"FRANCHISE", "ANIME"}[i]); err != nil || !found {
			t.Fatal("could not save scoped synthetic follow")
		}
		entries, err := repo.Library(ctx)
		if err != nil || len(entries) != 1 || entries[0].AnimeID != ids[i] || entries[0].EpisodesWatched != want.total {
			t.Fatalf("season progress crossed title or owner %d", i+1)
		}
	}
	var effects int
	if err := admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM airing_schedule)+(SELECT count(*) FROM domain_events)+
		(SELECT count(*) FROM notifications)+(SELECT count(*) FROM release_email_jobs)`).Scan(&effects); err != nil || effects != 0 {
		t.Fatalf("offline Frieren evidence generated release side effects: %d %v", effects, err)
	}
}
