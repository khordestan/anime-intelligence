package postgres_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/platform/postgres"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

func TestPlanningRelinkRequiresOwnedReviewedEmptyEntry(t *testing.T) {
	testFirstPassRelink(t, "PLANNING", "relink-planning", "")
}

func TestWatchingRelinkPreservesReviewedFirstPass(t *testing.T) {
	testFirstPassRelink(t, "WATCHING", "relink-watching", "2026-01-02")
}

func TestCompletedRelinkPreservesReviewedFirstPass(t *testing.T) {
	testFirstPassRelink(t, "COMPLETED", "relink-completed", "2026-01-02")
}

func TestInactiveRelinksPreserveReviewedFirstPass(t *testing.T) {
	t.Run("on hold", func(t *testing.T) { testFirstPassRelink(t, "ON_HOLD", "relink-on-hold", "2026-01-02") })
	t.Run("dropped", func(t *testing.T) { testFirstPassRelink(t, "DROPPED", "relink-dropped", "2026-01-02") })
}

func testFirstPassRelink(t *testing.T, status, endpoint, startedAt string) {
	t.Helper()
	db, admin, _, _ := testDB(t)
	ctx := context.Background()
	register := func(email string) postgres.Session {
		t.Helper()
		session, err := db.Register(ctx, email, "synthetic-planning-relink-password")
		if err != nil {
			t.Fatal(err)
		}
		return session
	}
	owner, other := register("planning-first@example.test"), register("planning-other@example.test")
	verifyAccount(t, db, owner.Token)
	const source = "10000000-0000-4000-8000-000000000001"
	const target = "10000000-0000-4000-8000-000000000002"
	repo := db.Repository(owner.Token)
	entry, err := repo.Add(ctx, source, status, 0)
	if err != nil {
		t.Fatal(err)
	}
	if startedAt != "" {
		queueExec(t, admin, "UPDATE user_anime SET started_at=$1::date WHERE id=$2", startedAt, entry.ID)
	}
	if status == "COMPLETED" {
		queueExec(t, admin, "UPDATE user_anime SET completed_at=DATE '2026-01-03' WHERE id=$1", entry.ID)
	}
	h := httpapi.NewPostgresRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db)
	move := func(token, destination string, expected time.Time, want int, options ...string) store.Entry {
		t.Helper()
		payload := map[string]any{"targetAnimeId": destination, "expectedUpdatedAt": expected}
		for _, option := range options {
			payload[option] = true
		}
		body, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		request := httptest.NewRequest("POST", "/api/v1/tracker/"+entry.ID+"/"+endpoint, bytes.NewReader(body))
		if token != "" {
			request.Header.Set("Authorization", "Bearer "+token)
		}
		recorder := httptest.NewRecorder()
		h.ServeHTTP(recorder, request)
		if recorder.Code != want || recorder.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("move status=%d, want=%d: %s", recorder.Code, want, recorder.Body)
		}
		var out store.Entry
		if want == 200 && json.Unmarshal(recorder.Body.Bytes(), &out) != nil {
			t.Fatalf("invalid planning response: %s", recorder.Body)
		}
		return out
	}
	move("", target, entry.UpdatedAt, 401)
	move(other.Token, target, entry.UpdatedAt, 403)
	verifyAccount(t, db, other.Token)
	otherRepo := db.Repository(other.Token)
	otherEntry, err := otherRepo.Add(ctx, target, "WATCHING", 3)
	if err != nil {
		t.Fatal(err)
	}
	move(other.Token, target, entry.UpdatedAt, 404)
	move(owner.Token, "10000000-0000-4000-8000-000000009999", entry.UpdatedAt, 404)
	move(owner.Token, source, entry.UpdatedAt, 409)
	if status == "WATCHING" {
		queueExec(t, admin, "UPDATE user_anime SET watch_cycle=2 WHERE id=$1", entry.ID)
		move(owner.Token, target, entry.UpdatedAt, 409)
		queueExec(t, admin, "UPDATE user_anime SET watch_cycle=1 WHERE id=$1", entry.ID)
	}
	if used, err := repo.Add(ctx, target, "PLANNING", 0); err != nil {
		t.Fatal(err)
	} else {
		move(owner.Token, target, entry.UpdatedAt, 409)
		if removed, err := repo.Remove(ctx, used.ID); err != nil || !removed {
			t.Fatal("remove fixture destination", err)
		}
	}
	note, found, err := repo.SetTrackerNotes(ctx, entry.ID, "Synthetic private note", entry.UpdatedAt)
	if err != nil || !found {
		t.Fatal("note fixture", err)
	}
	move(owner.Token, target, note.UpdatedAt, 409)
	move(owner.Token, target, entry.UpdatedAt, 409, "keepNote")
	if _, found, err := repo.SetEpisodeProgress(ctx, entry.ID, []int32{2, 11}); err != nil || !found {
		t.Fatal("exact progress fixture", err)
	}
	library, err := repo.Library(ctx)
	if err != nil || len(library) != 1 {
		t.Fatal("read updated source", err)
	}
	queueExec(t, admin, "UPDATE watch_progress SET total_episodes=11 WHERE user_id=$1 AND anime_id=$2", owner.User.ID, source)
	version := library[0].UpdatedAt
	move(owner.Token, target, version, 409, "keepNote")
	queueExec(t, admin, "UPDATE anime SET episode_count=10 WHERE id=$1", target)
	move(owner.Token, target, version, 409, "keepNote", "keepProgress")
	queueExec(t, admin, "UPDATE anime SET episode_count=NULL WHERE id=$1", target)
	move(owner.Token, target, version, 409, "keepNote", "keepProgress")
	queueExec(t, admin, "UPDATE anime SET episode_count=12 WHERE id=$1", target)
	move(owner.Token, target, version, 409, "keepNote", "keepProgress")
	queueExec(t, admin, "UPDATE anime SET episode_count=11 WHERE id=$1", target)
	rated, found, err := repo.Rate(ctx, source, 4)
	if err != nil || !found {
		t.Fatal("rating fixture", err)
	}
	var ratedAt time.Time
	if err := admin.QueryRow(ctx, "SELECT rated_at FROM user_ratings WHERE user_id=$1 AND anime_id=$2", owner.User.ID, source).Scan(&ratedAt); err != nil {
		t.Fatal(err)
	}
	move(owner.Token, target, rated.UpdatedAt, 409, "keepNote", "keepProgress")
	queueExec(t, admin, `INSERT INTO user_ratings(user_id,anime_id,scope,season_key,score)
		VALUES($1,$2,'SEASON','S1',3)`, owner.User.ID, source)
	move(owner.Token, target, rated.UpdatedAt, 409, "keepNote", "keepProgress", "keepSeriesRating")
	queueExec(t, admin, "DELETE FROM user_ratings WHERE user_id=$1 AND anime_id=$2 AND scope='SEASON'", owner.User.ID, source)
	relinked := move(owner.Token, target, rated.UpdatedAt, 200, "keepNote", "keepProgress", "keepSeriesRating")
	var movedRatedAt time.Time
	if err := admin.QueryRow(ctx, "SELECT rated_at FROM user_ratings WHERE user_id=$1 AND anime_id=$2", owner.User.ID, target).Scan(&movedRatedAt); err != nil || !movedRatedAt.Equal(ratedAt) || relinked.Rating != 4 {
		t.Fatalf("replacement lost original series rating: %d %v %v", relinked.Rating, movedRatedAt, err)
	}
	var storedTotal int
	if err := admin.QueryRow(ctx, "SELECT total_episodes FROM watch_progress WHERE user_id=$1 AND anime_id=$2", owner.User.ID, target).Scan(&storedTotal); err != nil || storedTotal != 11 {
		t.Fatalf("replacement lost stored episode total: %d %v", storedTotal, err)
	}
	progress, found, err := repo.EpisodeProgress(ctx, relinked.ID)
	if err != nil || !found || progress.Mode != "EXACT" || len(progress.Numbers) != 2 || progress.Numbers[0] != 2 || progress.Numbers[1] != 11 {
		t.Fatalf("replacement lost exact progress: %+v %v", progress, err)
	}
	kept, found, err := repo.TrackerNotes(ctx, relinked.ID)
	if err != nil || !found || kept.Notes != note.Notes {
		t.Fatal("replacement did not preserve the reviewed note", err)
	}
	if relinked.ID == "" || relinked.ID == entry.ID || relinked.AnimeID != target ||
		relinked.WatchStatus != status || relinked.EpisodesWatched != 2 ||
		relinked.StoredEpisodeTotal == nil || *relinked.StoredEpisodeTotal != 11 {
		t.Fatalf("invalid replacement: %+v", relinked)
	}
	var movedStart string
	if err := admin.QueryRow(ctx, "SELECT COALESCE(started_at::text,'') FROM user_anime WHERE id=$1", relinked.ID).Scan(&movedStart); err != nil || movedStart != startedAt {
		t.Fatalf("replacement changed the start date: %q %v", movedStart, err)
	}
	if status == "COMPLETED" {
		var movedCompletion string
		if err := admin.QueryRow(ctx, "SELECT completed_at::text FROM user_anime WHERE id=$1", relinked.ID).Scan(&movedCompletion); err != nil || movedCompletion != "2026-01-03" {
			t.Fatalf("replacement changed the completion date: %q %v", movedCompletion, err)
		}
	}
	move(owner.Token, target, note.UpdatedAt, 404)
	if _, found, err := repo.UpdateCycle(ctx, entry.ID, nil, nil, 1); err != nil || found {
		t.Fatal("stale tracker ID resolved after replacement", err)
	}
	ours, err := repo.Library(ctx)
	if err != nil || len(ours) != 1 || ours[0].ID != relinked.ID {
		t.Fatal("replacement did not leave one owned entry", err)
	}
	theirs, err := otherRepo.Library(ctx)
	if err != nil || len(theirs) != 1 || theirs[0].ID != otherEntry.ID || theirs[0].EpisodesWatched != 3 {
		t.Fatal("replacement affected another owner's planning data", err)
	}
}
