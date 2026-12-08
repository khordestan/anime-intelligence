package postgres_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
	"github.com/khordestan/anime-intelligence/internal/platform/catalogsync"
	"github.com/khordestan/anime-intelligence/internal/platform/postgres"
)

func TestDorohedoroRegularPremiereNotifications(t *testing.T) {
	db, owner, _, _ := testDB(t)
	ctx := context.Background()
	const provider = "synthetic-premiere"
	const root = "30000000-0000-4000-8000-000000000294"
	queueExec(t, owner, `INSERT INTO data_sources(provider_key,display_name,enabled,policy_url) VALUES($1,'Synthetic premiere',true,'https://example.test/policy')`, provider)
	queueExec(t, owner, `INSERT INTO anime(id,canonical_title) VALUES($1,'Dorohedoro')`, root)
	queueExec(t, owner, `INSERT INTO anime_external_ids(anime_id,provider,external_id) VALUES($1,$2,'one')`, root, provider)
	follow := func(scope string) string {
		t.Helper()
		session, err := db.Register(ctx, scope+"@example.test", "synthetic-premiere-password")
		if err != nil {
			t.Fatal(err)
		}
		verifyAccount(t, db, session.Token)
		if ok, err := db.Repository(session.Token).FollowScope(ctx, root, "SUB", scope); err != nil || !ok {
			t.Fatalf("%s follow: %v, %v", scope, ok, err)
		}
		return session.Token
	}
	franchise, season := follow("FRANCHISE"), follow("ANIME")
	queueExec(t, owner, `UPDATE user_follows SET created_at='2026-03-01T00:00:00Z' WHERE anime_id=$1`, root)
	handler := httpapi.NewPostgresRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db)
	poll := func(token string, created, total int) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/notifications", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, req)
		var page postgres.NotificationPage
		if recorder.Code != 200 || json.Unmarshal(recorder.Body.Bytes(), &page) != nil || page.Materialization == nil || page.Materialization.Created != created || page.Materialization.HasMore || len(page.Items) != total {
			t.Fatalf("want %d new, %d total: %d %s", created, total, recorder.Code, recorder.Body.String())
		}
		bodies := map[string]bool{}
		for _, item := range page.Items {
			if item.Title != "New episode released" {
				t.Fatal(item)
			}
			bodies[item.Body] = true
		}
		for n := 1; n <= total; n++ {
			if !bodies[fmt.Sprintf("Dorohedoro Season 2 · Episode %d (SUB)", n)] {
				t.Fatalf("missing episode %d: %v", n, bodies)
			}
		}
	}
	one := feed.Title{ExternalID: "one", Title: "Dorohedoro", MediaType: "TV", Status: "FINISHED"}
	two := feed.Title{ExternalID: "two", Title: "Dorohedoro Season 2", MediaType: "TV", Status: "ANNOUNCED", Relations: []feed.Relation{{ExternalID: "one", Type: "PREQUEL"}}}
	observe := func(at time.Time, want int, titles ...feed.Title) {
		t.Helper()
		snap := feed.Snapshot{Version: 1, Provider: provider, ObservedAt: at, Titles: titles}
		result, err := catalogsync.Import(ctx, owner, snap, at)
		if err != nil || result.ReleaseEvents != want {
			t.Fatalf("observation %s: %+v, %v", at, result, err)
		}
	}
	// The March 22 theatrical screening has no regular episode row in this feed.
	// https://dorohedoro.net/news/news_20260308_03.html
	screening := time.Date(2026, 3, 22, 12, 0, 0, 0, time.UTC)
	observe(screening.AddDate(0, 0, -2), 0, one, two)
	observe(screening, 0, two)
	poll(franchise, 0, 0)
	poll(season, 0, 0)
	// March 25 announced April 1 episodes 1–3. All clock times and SUB
	// confirmations below are synthetic test inputs.
	// https://dorohedoro.net/news/news_20260325_01.html
	premiere := time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)
	for n := 1; n <= 3; n++ {
		two.Episodes = append(two.Episodes, feed.Episode{Number: n, Track: "SUB", ScheduledAt: &premiere})
	}
	observe(screening.AddDate(0, 0, 3), 0, two)
	for n := 1; n <= 3; n++ {
		two.ConfirmedEpisodeDates = append(two.ConfirmedEpisodeDates, feed.ConfirmedEpisodeDate{Number: n, Date: "2026-04-01", Reference: "https://example.test/synthetic-date-only"})
	}
	observe(premiere.Add(-time.Hour), 0, two)
	poll(franchise, 0, 0)
	poll(season, 0, 0)
	two.Status = "RELEASING"
	for i := range two.Episodes {
		two.Episodes[i].ReleasedAt = &premiere
	}
	observe(premiere.Add(time.Minute), 3, two)
	poll(franchise, 3, 3)
	poll(season, 0, 0)
	observe(premiere.Add(2*time.Minute), 0, two)
	poll(franchise, 0, 3)
	poll(season, 0, 0)
}
