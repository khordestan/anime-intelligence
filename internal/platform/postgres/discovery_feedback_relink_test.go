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

func TestReviewedDiscoveryFeedbackCorrectionPreservesOwnerAndTimestamp(t *testing.T) {
	db, admin, _, _ := testDB(t)
	ctx := context.Background()
	owner, err := db.Register(ctx, "feedback-relink@example.test", "synthetic-feedback-relink-password")
	if err != nil {
		t.Fatal(err)
	}
	other, err := db.Register(ctx, "feedback-other@example.test", "synthetic-feedback-relink-password")
	if err != nil {
		t.Fatal(err)
	}
	verifyAccount(t, db, owner.Token)
	verifyAccount(t, db, other.Token)
	const source = "10000000-0000-4000-8000-000000000001"
	const target = "10000000-0000-4000-8000-000000000002"
	original := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	queueExec(t, admin, "INSERT INTO discovery_title_feedback(user_id,anime_id,direction,updated_at) VALUES($1,$2,-1,$3),($4,$5,1,$3)",
		owner.User.ID, source, original, other.User.ID, target)
	repo := db.Repository(owner.Token)
	page, err := repo.DiscoveryTitleFeedback(ctx, "")
	if err != nil || len(page.Items) != 1 || !page.Items[0].UpdatedAt.Equal(original) {
		t.Fatalf("review metadata: %+v %v", page, err)
	}
	router := httpapi.NewPostgresRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db)
	call := func(token string, stamp time.Time, expected int, targetReview ...map[string]time.Time) {
		t.Helper()
		fields := map[string]any{"targetAnimeId": target, "direction": -1, "expectedUpdatedAt": stamp}
		for _, review := range targetReview {
			for key, value := range review {
				fields[key] = value
			}
		}
		body, err := json.Marshal(fields)
		if err != nil {
			t.Fatal(err)
		}
		request := httptest.NewRequest(http.MethodPost, "/api/v1/recommendations/discovery/feedback/"+source+"/relink", bytes.NewReader(body))
		request.Header.Set("Authorization", "Bearer "+token)
		request.Header.Set("Content-Type", "application/json")
		reply := httptest.NewRecorder()
		router.ServeHTTP(reply, request)
		if reply.Code != expected {
			t.Fatalf("correction status %d, want %d: %s", reply.Code, expected, reply.Body.String())
		}
	}
	call(other.Token, original, http.StatusConflict)
	call(owner.Token, original.Add(-time.Second), http.StatusConflict)
	queueExec(t, admin, "INSERT INTO discovery_title_feedback(user_id,anime_id,direction) VALUES($1,$2,1)", owner.User.ID, target)
	call(owner.Token, original, http.StatusConflict)
	queueExec(t, admin, "DELETE FROM discovery_title_feedback WHERE user_id=$1 AND anime_id=$2", owner.User.ID, target)
	call(owner.Token, original, http.StatusNoContent)
	call(owner.Token, original, http.StatusConflict)
	page, err = repo.DiscoveryTitleFeedback(ctx, "")
	if err != nil || len(page.Items) != 1 || page.Items[0].AnimeID != target || page.Items[0].Direction != -1 || !page.Items[0].UpdatedAt.Equal(original) {
		t.Fatalf("correction changed reviewed reaction: %+v %v", page, err)
	}
	newer := original.Add(time.Hour)
	queueExec(t, admin, "INSERT INTO discovery_title_feedback(user_id,anime_id,direction,updated_at) VALUES($1,$2,-1,$3)", owner.User.ID, source, newer)
	call(owner.Token, newer, http.StatusConflict)
	call(owner.Token, newer, http.StatusConflict, map[string]time.Time{"expectedMatchingTargetUpdatedAt": original.Add(time.Second)})
	call(other.Token, newer, http.StatusConflict, map[string]time.Time{"expectedMatchingTargetUpdatedAt": original})
	call(owner.Token, newer, http.StatusNoContent, map[string]time.Time{"expectedMatchingTargetUpdatedAt": original})
	call(owner.Token, newer, http.StatusConflict, map[string]time.Time{"expectedMatchingTargetUpdatedAt": original})
	page, err = repo.DiscoveryTitleFeedback(ctx, "")
	if err != nil || len(page.Items) != 1 || page.Items[0].AnimeID != target || page.Items[0].Direction != -1 || !page.Items[0].UpdatedAt.Equal(original) {
		t.Fatalf("deduplication changed the retained reaction: %+v %v", page, err)
	}
	queueExec(t, admin, "INSERT INTO discovery_title_feedback(user_id,anime_id,direction,updated_at) VALUES($1,$2,-1,$3)", owner.User.ID, source, newer)
	queueExec(t, admin, "UPDATE discovery_title_feedback SET direction=1 WHERE user_id=$1 AND anime_id=$2", owner.User.ID, target)
	call(owner.Token, newer, http.StatusConflict, map[string]time.Time{"expectedMatchingTargetUpdatedAt": original})
	call(owner.Token, newer, http.StatusBadRequest, map[string]time.Time{"expectedMatchingTargetUpdatedAt": original, "expectedOpposingTargetUpdatedAt": original})
	call(owner.Token, newer, http.StatusNoContent, map[string]time.Time{"expectedOpposingTargetUpdatedAt": original})
	page, err = repo.DiscoveryTitleFeedback(ctx, "")
	if err != nil || len(page.Items) != 1 || page.Items[0].AnimeID != target || page.Items[0].Direction != 1 || !page.Items[0].UpdatedAt.Equal(original) {
		t.Fatalf("correction changed the retained opposing reaction: %+v %v", page, err)
	}
	others, err := db.Repository(other.Token).DiscoveryTitleFeedback(ctx, "")
	if err != nil || len(others.Items) != 1 || others.Items[0].AnimeID != target || others.Items[0].Direction != 1 {
		t.Fatalf("correction changed another owner's reaction: %+v %v", others, err)
	}
}
