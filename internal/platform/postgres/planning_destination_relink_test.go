package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/platform/postgres"
)

func TestReviewedCorrectionReplacesOnlyEmptyPlanningDestination(t *testing.T) {
	db, admin, _, _ := testDB(t)
	ctx := context.Background()
	owner, err := db.Register(ctx, "empty-planning-destination@example.test", "synthetic-planning-correction-password")
	if err != nil {
		t.Fatal(err)
	}
	verifyAccount(t, db, owner.Token)
	repo := db.Repository(owner.Token)
	const source = "10000000-0000-4000-8000-000000000001"
	const target = "10000000-0000-4000-8000-000000000002"
	from, err := repo.Add(ctx, source, "WATCHING", 2)
	if err != nil {
		t.Fatal(err)
	}
	to, err := repo.Add(ctx, target, "PLANNING", 0)
	if err != nil {
		t.Fatal(err)
	}
	consent := postgres.ViewingRelinkOptions{KeepProgress: true}
	if _, _, err := repo.RelinkWatching(ctx, from.ID, target, from.UpdatedAt, consent); !errors.Is(err, postgres.ErrPlanningRelinkConflict) {
		t.Fatalf("occupied destination accepted without consent: %v", err)
	}
	stale := to.UpdatedAt.Add(-time.Second)
	consent.ReplacePlanningUpdatedAt = &stale
	if _, _, err := repo.RelinkWatching(ctx, from.ID, target, from.UpdatedAt, consent); !errors.Is(err, postgres.ErrPlanningRelinkConflict) {
		t.Fatalf("stale review accepted: %v", err)
	}
	consent.ReplacePlanningUpdatedAt = &to.UpdatedAt
	queueExec(t, admin, "UPDATE user_anime SET notes='Synthetic destination note' WHERE id=$1", to.ID)
	if _, _, err := repo.RelinkWatching(ctx, from.ID, target, from.UpdatedAt, consent); !errors.Is(err, postgres.ErrPlanningRelinkConflict) {
		t.Fatalf("destination with a note accepted: %v", err)
	}
	queueExec(t, admin, "UPDATE user_anime SET notes=NULL WHERE id=$1", to.ID)
	queueExec(t, admin, "UPDATE anime SET episode_count=1 WHERE id=$1", target)
	if _, _, err := repo.RelinkWatching(ctx, from.ID, target, from.UpdatedAt, consent); !errors.Is(err, postgres.ErrPlanningRelinkProgress) {
		t.Fatalf("incompatible progress accepted: %v", err)
	}
	before, err := repo.Library(ctx)
	if err != nil || len(before) != 2 {
		t.Fatalf("failed correction lost an entry: %+v %v", before, err)
	}
	queueExec(t, admin, "UPDATE anime SET episode_count=2 WHERE id=$1", target)
	resolved, found, err := repo.RelinkWatching(ctx, from.ID, target, from.UpdatedAt, consent)
	if err != nil || !found || resolved.ID == from.ID || resolved.ID == to.ID || resolved.AnimeID != target ||
		resolved.WatchStatus != "WATCHING" || resolved.EpisodesWatched != 2 {
		t.Fatalf("replacement changed the reviewed state: %+v %t %v", resolved, found, err)
	}
	after, err := repo.Library(ctx)
	if err != nil || len(after) != 1 || after[0].ID != resolved.ID {
		t.Fatalf("reviewed entries were not replaced: %+v %v", after, err)
	}
}
