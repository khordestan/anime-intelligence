package postgres_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
)

func TestVerifiedOwnerCanCorrectReviewedReleaseFollow(t *testing.T) {
	db, _, _, _ := testDB(t)
	ctx := context.Background()
	const source = "10000000-0000-4000-8000-000000000001"
	const target = "10000000-0000-4000-8000-000000000002"
	owner, err := db.Register(ctx, "follow-relink@example.test", "synthetic-owner-password")
	if err != nil {
		t.Fatal(err)
	}
	other, err := db.Register(ctx, "follow-other@example.test", "synthetic-other-password")
	if err != nil {
		t.Fatal(err)
	}
	verifyAccount(t, db, owner.Token)
	verifyAccount(t, db, other.Token)
	repo := db.Repository(owner.Token)
	optIn := true
	if ok, err := repo.FollowWithSettings(ctx, source, "DUB", "FRANCHISE", &optIn); err != nil || !ok {
		t.Fatalf("create source follow: %v %v", ok, err)
	}
	follow, found, err := repo.FollowForTitle(ctx, source)
	if err != nil || !found {
		t.Fatalf("read source follow: %v %v", found, err)
	}
	router := httpapi.NewPostgresRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db)
	call := func(token, track string, expected int) {
		t.Helper()
		body, err := json.Marshal(map[string]any{
			"targetAnimeId": target, "expectedCreatedAt": follow.CreatedAt,
			"track": track, "scope": follow.Scope, "scheduleNotices": follow.ScheduleNotices,
		})
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/v1/follows/"+source+"/relink", bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		reply := httptest.NewRecorder()
		router.ServeHTTP(reply, req)
		if reply.Code != expected {
			t.Fatalf("relink status %d, want %d: %s", reply.Code, expected, reply.Body.String())
		}
	}
	call(other.Token, follow.Track, http.StatusConflict)
	call(owner.Token, "SUB", http.StatusConflict)
	if ok, err := repo.Follow(ctx, target, "RAW"); err != nil || !ok {
		t.Fatalf("create destination conflict: %v %v", ok, err)
	}
	call(owner.Token, follow.Track, http.StatusConflict)
	if ok, err := repo.Unfollow(ctx, target); err != nil || !ok {
		t.Fatalf("remove destination conflict: %v %v", ok, err)
	}
	call(owner.Token, follow.Track, http.StatusNoContent)
	call(owner.Token, follow.Track, http.StatusConflict)
	moved, found, err := repo.FollowForTitle(ctx, target)
	if err != nil || !found || moved.Scope != follow.Scope || moved.Track != follow.Track ||
		!moved.ScheduleNotices || !moved.CreatedAt.After(follow.CreatedAt) {
		t.Fatalf("corrected follow: %+v %v %v", moved, found, err)
	}
	if _, found, err := repo.FollowForTitle(ctx, source); err != nil || found {
		t.Fatalf("source follow remains: %v %v", found, err)
	}
}
