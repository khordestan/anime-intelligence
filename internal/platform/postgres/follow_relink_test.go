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
	"time"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
)

func TestVerifiedOwnerCanCorrectReviewedReleaseFollow(t *testing.T) {
	db, admin, _, _ := testDB(t)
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
	call := func(token, track string, expected int, destinationReview ...any) {
		t.Helper()
		payload := map[string]any{
			"targetAnimeId": target, "expectedCreatedAt": follow.CreatedAt,
			"track": track, "scope": follow.Scope, "scheduleNotices": follow.ScheduleNotices,
		}
		if len(destinationReview) > 0 {
			switch value := destinationReview[0].(type) {
			case time.Time:
				payload["keepDestinationCreatedAt"] = value
			case map[string]any:
				payload["keepDestination"] = value
			}
		}
		body, err := json.Marshal(payload)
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
	if ok, err := repo.FollowWithSettings(ctx, source, "DUB", "FRANCHISE", &optIn); err != nil || !ok {
		t.Fatalf("restore source follow: %t %v", ok, err)
	}
	follow, found, err = repo.FollowForTitle(ctx, source)
	if err != nil || !found {
		t.Fatalf("read restored source follow: %t %v", found, err)
	}
	call(owner.Token, follow.Track, http.StatusConflict)
	call(owner.Token, follow.Track, http.StatusConflict, moved.CreatedAt.Add(-time.Second))
	optOut := false
	if ok, err := repo.FollowWithSettings(ctx, target, "DUB", "FRANCHISE", &optOut); err != nil || !ok {
		t.Fatalf("change destination consent: %t %v", ok, err)
	}
	call(owner.Token, follow.Track, http.StatusConflict, moved.CreatedAt)
	if ok, err := repo.FollowWithSettings(ctx, target, "DUB", "FRANCHISE", &optIn); err != nil || !ok {
		t.Fatalf("restore destination consent: %t %v", ok, err)
	}
	destinationRow := func() string {
		t.Helper()
		var row string
		err := admin.QueryRow(ctx, "SELECT to_jsonb(f)::text FROM user_follows f WHERE user_id=$1 AND anime_id=$2", owner.User.ID, target).Scan(&row)
		if err != nil {
			t.Fatal(err)
		}
		return row
	}
	original := destinationRow()
	call(owner.Token, follow.Track, http.StatusNoContent, moved.CreatedAt)
	if destinationRow() != original {
		t.Fatal("reconciliation changed the destination follow")
	}
	if _, found, err := repo.FollowForTitle(ctx, source); err != nil || found {
		t.Fatalf("reconciled source follow remains: %t %v", found, err)
	}
	if ok, err := repo.FollowWithSettings(ctx, source, "SUB", "ANIME", &optOut); err != nil || !ok {
		t.Fatalf("restore differing source follow: %t %v", ok, err)
	}
	follow, found, err = repo.FollowForTitle(ctx, source)
	if err != nil || !found {
		t.Fatalf("read differing source: %t %v", found, err)
	}
	review := map[string]any{"createdAt": moved.CreatedAt, "scope": "FRANCHISE", "track": "DUB", "scheduleNotices": false}
	call(owner.Token, follow.Track, http.StatusConflict, review)
	review["scheduleNotices"] = true
	call(owner.Token, follow.Track, http.StatusNoContent, review)
	if destinationRow() != original {
		t.Fatal("reviewed reconciliation changed the differing destination follow")
	}
	if _, found, err := repo.FollowForTitle(ctx, source); err != nil || found {
		t.Fatalf("differing source follow remains: %t %v", found, err)
	}

}
