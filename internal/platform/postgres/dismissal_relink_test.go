package postgres_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
)

func TestReviewedHiddenTitleCorrectionIsOwnerScoped(t *testing.T) {
	db, _, _, _ := testDB(t)
	ctx := context.Background()
	owner, err := db.Register(ctx, "hidden-relink@example.test", "synthetic-hidden-relink-password")
	if err != nil {
		t.Fatal(err)
	}
	other, err := db.Register(ctx, "hidden-other@example.test", "synthetic-hidden-other-password")
	if err != nil {
		t.Fatal(err)
	}
	verifyAccount(t, db, owner.Token)
	verifyAccount(t, db, other.Token)
	const source = "10000000-0000-4000-8000-000000000001"
	const target = "10000000-0000-4000-8000-000000000002"
	const missing = "10000000-0000-4000-8000-000000000099"
	repo := db.Repository(owner.Token)
	otherRepo := db.Repository(other.Token)
	if found, err := repo.SetPersonalMatchDismissed(ctx, source, true); err != nil || !found {
		t.Fatalf("hide source: %t %v", found, err)
	}
	router := httpapi.NewPostgresRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db)
	move := func(token, destination string, expected int) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/recommendations/dismissals/"+source+"/relink",
			strings.NewReader(`{"targetAnimeId":"`+destination+`"}`))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		reply := httptest.NewRecorder()
		router.ServeHTTP(reply, req)
		if reply.Code != expected {
			t.Fatalf("relink status %d, want %d: %s", reply.Code, expected, reply.Body.String())
		}
	}
	move(other.Token, target, http.StatusConflict)
	move(owner.Token, missing, http.StatusConflict)
	move(owner.Token, source, http.StatusConflict)
	if found, err := otherRepo.SetPersonalMatchDismissed(ctx, source, true); err != nil || !found {
		t.Fatalf("hide another owner's title: %t %v", found, err)
	}
	move(owner.Token, target, http.StatusNoContent)
	move(owner.Token, target, http.StatusConflict)
	if found, err := repo.SetPersonalMatchDismissed(ctx, source, true); err != nil || !found {
		t.Fatalf("hide duplicate title: %t %v", found, err)
	}
	move(owner.Token, target, http.StatusNoContent)
	ours, err := repo.PersonalMatchDismissals(ctx, "")
	if err != nil || len(ours.Items) != 1 || ours.Items[0].AnimeID != target {
		t.Fatalf("owner preferences: %+v %v", ours, err)
	}
	theirs, err := otherRepo.PersonalMatchDismissals(ctx, "")
	if err != nil || len(theirs.Items) != 1 || theirs.Items[0].AnimeID != source {
		t.Fatalf("another owner's preferences changed: %+v %v", theirs, err)
	}
}
