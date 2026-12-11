package postgres_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
	"github.com/khordestan/anime-intelligence/internal/platform/catalogsync"
	"github.com/khordestan/anime-intelligence/internal/platform/postgres"
)

func TestConfirmedMovieNoticeRequiresFollowAndReleaseEvidence(t *testing.T) {
	db, owner, _, _ := testDB(t)
	ctx := context.Background()
	const provider = "movie-notice-fixture"
	if _, err := owner.Exec(ctx, `INSERT INTO data_sources(provider_key,display_name,enabled,policy_url)
		VALUES ($1,'Synthetic movie source',true,'https://example.test/policy')`, provider); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	release := now.Add(-30 * time.Minute)
	snapshot := feed.Snapshot{Version: 1, Provider: provider, ObservedAt: now.Add(-2 * time.Hour), Titles: []feed.Title{
		{ExternalID: "movie", Title: "Synthetic Film", MediaType: "MOVIE", Status: "ANNOUNCED", Episodes: []feed.Episode{
			{Number: 1, Track: "SUB", ScheduledAt: &release},
		}},
	}}
	if result, err := catalogsync.Import(ctx, owner, snapshot, now); err != nil || result.ReleaseEvents != 0 {
		t.Fatalf("schedule import: %+v, %v", result, err)
	}
	var animeID string
	if err := owner.QueryRow(ctx, `SELECT anime_id::text FROM anime_external_ids WHERE provider=$1`, provider).Scan(&animeID); err != nil {
		t.Fatal(err)
	}
	account, err := db.Register(ctx, "movie-follower@example.test", "synthetic-movie-password")
	if err != nil {
		t.Fatal(err)
	}
	verifyAccount(t, db, account.Token)
	repository := db.Repository(account.Token)
	if ok, err := repository.Follow(ctx, animeID, "SUB"); !ok || err != nil {
		t.Fatalf("follow movie: %t, %v", ok, err)
	}
	if _, err := owner.Exec(ctx, `UPDATE user_follows SET created_at=$1 WHERE user_id=$2`, now.Add(-time.Hour), account.User.ID); err != nil {
		t.Fatal(err)
	}
	if notices, err := repository.Notifications(ctx); err != nil || len(notices) != 0 {
		t.Fatalf("elapsed schedule produced notices: %+v, %v", notices, err)
	}

	snapshot.ObservedAt = now.Add(-20 * time.Minute)
	snapshot.Titles[0].Status = "FINISHED"
	snapshot.Titles[0].Episodes[0].ReleasedAt = &release
	if result, err := catalogsync.Import(ctx, owner, snapshot, now); err != nil || result.ReleaseEvents != 1 {
		t.Fatalf("confirmed release import: %+v, %v", result, err)
	}
	// Reclassifying display metadata after the event cannot relabel its notice.
	snapshot.ObservedAt = now.Add(-10 * time.Minute)
	snapshot.Titles[0].MediaType = "SPECIAL"
	if result, err := catalogsync.Import(ctx, owner, snapshot, now); err != nil || result.ReleaseEvents != 0 {
		t.Fatalf("refresh reapplied event: %+v, %v", result, err)
	}
	notices, err := repository.Notifications(ctx)
	if err != nil || len(notices) != 1 || notices[0].Title != "Movie released" ||
		!strings.Contains(notices[0].Body, "Synthetic Film · Release confirmed (SUB)") {
		t.Fatalf("confirmed movie notice: %+v, %v", notices, err)
	}
}

// The two named events are distinct. A publisher announcing a theatrical
// continuation cannot tell a follower that a new TV season has been announced.
func TestLinkedMovieAnnouncementIsNotASeasonOrRelease(t *testing.T) {
	db, owner, _, _ := testDB(t)
	ctx := t.Context()
	const provider = "movie-announcement-fixture"
	queueExec(t, owner, `INSERT INTO data_sources(provider_key,display_name,enabled,policy_url)
  VALUES ($1,'Synthetic theatrical continuation source',true,'https://example.test/policy')`, provider)
	now := time.Now().UTC().Truncate(time.Microsecond)
	root := feed.Title{ExternalID: "tv-two", Title: "Synthetic TV Season Two", MediaType: "TV", Status: "FINISHED"}
	movie := feed.Title{ExternalID: "film", Title: "Synthetic Sequel Film", MediaType: "MOVIE", Status: "ANNOUNCED",
		Relations: []feed.Relation{{ExternalID: root.ExternalID, Type: "PREQUEL"}}}
	recap := feed.Title{ExternalID: "summary", Title: "Synthetic Recap Film", MediaType: "MOVIE", Status: "ANNOUNCED",
		Relations: []feed.Relation{{ExternalID: root.ExternalID, Type: "SUMMARY"}}}
	observe := func(offset time.Duration, wantAnnouncements, wantReleases int, titles ...feed.Title) {
		t.Helper()
		result, err := catalogsync.Import(ctx, owner, feed.Snapshot{Version: 1, Provider: provider,
			ObservedAt: now.Add(offset), Titles: titles}, now)
		if err != nil || result.SeasonAnnouncements != wantAnnouncements || result.ReleaseEvents != wantReleases {
			t.Fatalf("observe: %+v, %v", result, err)
		}
	}
	id := func(key string) string {
		t.Helper()
		var id string
		if err := owner.QueryRow(ctx, `SELECT anime_id::text FROM anime_external_ids WHERE provider=$1 AND external_id=$2`,
			provider, key).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	observe(-3*time.Hour, 0, 0, root)
	rootID := id(root.ExternalID)
	handler := httpapi.NewPostgresRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db)
	call := func(token, method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		return w
	}
	follow := func(name, scope string) string {
		t.Helper()
		session, err := db.Register(ctx, name+"@example.test", "synthetic-film-announcement-password")
		if err != nil {
			t.Fatal(err)
		}
		verifyAccount(t, db, session.Token)
		w := call(session.Token, http.MethodPut, "/follows/"+rootID, `{"track":"SUB","scope":"`+scope+`"}`)
		if w.Code != http.StatusNoContent {
			t.Fatalf("follow: %d %s", w.Code, w.Body)
		}
		return session.Token
	}
	poll := func(token, query string, created, count int) []postgres.Notification {
		t.Helper()
		w := call(token, http.MethodGet, "/notifications"+query, "")
		var page postgres.NotificationPage
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &page) != nil ||
			page.Materialization == nil || page.Materialization.Created != created || page.Materialization.HasMore || len(page.Items) != count {
			t.Fatalf("poll %s (wanted %d new/%d total): %d %s", query, created, count, w.Code, w.Body)
		}
		return page.Items
	}

	franchise, season := follow("movie-franchise", "FRANCHISE"), follow("movie-season", "ANIME")
	queueExec(t, owner, `UPDATE user_follows SET created_at=$1 WHERE anime_id=$2`, now.Add(-2*time.Hour), rootID)
	// Both films are announced, but a SUMMARY edge must never count as a sequel.
	observe(-time.Hour, 2, 0, movie, recap)
	movieID := id(movie.ExternalID)
	// Merely changing the current catalog format before the first read cannot
	// turn an already recorded film announcement into a season announcement.
	movie.MediaType = "SPECIAL"
	observe(-50*time.Minute, 0, 0, movie)
	announcement := poll(franchise, "?kind=announcement", 1, 1)[0]
	if announcement.AnimeID != movieID || announcement.Title != "New movie announced" ||
		announcement.Body != "Synthetic Sequel Film · A new linked movie has been announced." {
		t.Fatalf("expected a movie announcement for the exact continuation: %+v", announcement)
	}
	if replay := poll(franchise, "?kind=announcement", 0, 1)[0]; replay.ID != announcement.ID {
		t.Fatal("repeat poll replaced notice")
	}
	poll(franchise, "?kind=release", 0, 0)
	poll(season, "", 0, 0)

	// Synthetic confirmed release: only this separate observation can produce
	// a second event. Keep the same movie ID, follow scope and track.
	at := now.Add(-30 * time.Minute)
	movie.MediaType, movie.Status = "MOVIE", "FINISHED"
	movie.Episodes = []feed.Episode{{Number: 1, Track: "SUB", ReleasedAt: &at}}
	observe(-20*time.Minute, 0, 1, movie)
	release := poll(franchise, "?kind=release", 1, 1)[0]
	if release.AnimeID != movieID || release.ID == announcement.ID || release.Title != "Movie released" {
		t.Fatalf("expected a distinct release notice for the same movie: %+v", release)
	}
	poll(franchise, "", 0, 2)
	poll(season, "", 0, 0)
}
