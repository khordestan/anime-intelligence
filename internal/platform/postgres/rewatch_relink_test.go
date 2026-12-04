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

	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

func TestReviewedRewatchCorrectionPreservesArchive(t *testing.T) {
	testReviewedArchiveCorrection(t, "rewatch", "WATCHING")
}

func TestReviewedCompletedCorrectionPreservesArchive(t *testing.T) {
	testReviewedArchiveCorrection(t, "completed", "COMPLETED")
}

func TestReviewedInactiveCorrectionsPreserveArchive(t *testing.T) {
	t.Run("on hold", func(t *testing.T) { testReviewedArchiveCorrection(t, "on-hold", "ON_HOLD") })
	t.Run("dropped", func(t *testing.T) { testReviewedArchiveCorrection(t, "dropped", "DROPPED") })
}

func testReviewedArchiveCorrection(t *testing.T, endpoint, status string) {
	t.Helper()
	db, admin, _, _ := testDB(t)
	ctx := context.Background()
	owner, err := db.Register(ctx, "rewatch-relink@example.test", "synthetic-rewatch-relink-password")
	if err != nil {
		t.Fatal(err)
	}
	verifyAccount(t, db, owner.Token)
	repo := db.Repository(owner.Token)
	const source = "10000000-0000-4000-8000-000000000001"
	const target = "10000000-0000-4000-8000-000000000002"
	entry, err := repo.Add(ctx, source, "COMPLETED", 2)
	if err != nil {
		t.Fatal(err)
	}
	if _, found, err := repo.SetEpisodeProgress(ctx, entry.ID, []int32{1, 7}); err != nil || !found {
		t.Fatalf("set archived progress: %t %v", found, err)
	}
	if _, found, err := repo.Rate(ctx, source, 5); err != nil || !found {
		t.Fatalf("set archive rating: %t %v", found, err)
	}
	current, found, err := repo.StartRewatch(ctx, entry.ID, 1)
	if err != nil || !found {
		t.Fatalf("start rewatch: %t %v", found, err)
	}
	noConsent := http.StatusBadRequest
	if status != "WATCHING" {
		noConsent = http.StatusConflict
		current, found, err = repo.UpdateCycle(ctx, entry.ID, &status, nil, 2)
		if err != nil || !found {
			t.Fatalf("set rewatch status: %t %v", found, err)
		}
		queueExec(t, admin, "UPDATE user_anime SET completed_at=DATE '2026-01-03' WHERE id=$1", entry.ID)
	}
	archive := func(anime string) string {
		t.Helper()
		var result string
		err := admin.QueryRow(ctx, `SELECT jsonb_agg(to_jsonb(w)-'anime_id' ORDER BY cycle_number)::text
			FROM watch_cycles w WHERE user_id=$1 AND anime_id=$2`, owner.User.ID, anime).Scan(&result)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	original := archive(source)
	router := httpapi.NewPostgresRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db)
	relink := func(consent bool, expected int, progressConflict bool) store.Entry {
		t.Helper()
		body, err := json.Marshal(map[string]any{"targetAnimeId": target, "expectedUpdatedAt": current.UpdatedAt,
			"keepHistory": consent, "keepSeriesRating": true})
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/v1/tracker/"+entry.ID+"/relink-"+endpoint, strings.NewReader(string(body)))
		req.Header.Set("Authorization", "Bearer "+owner.Token)
		req.Header.Set("Content-Type", "application/json")
		reply := httptest.NewRecorder()
		router.ServeHTTP(reply, req)
		if reply.Code != expected {
			t.Fatalf("relink status %d, want %d: %s", reply.Code, expected, reply.Body.String())
		}
		if progressConflict && !strings.Contains(reply.Body.String(), strings.ReplaceAll(endpoint, "-", "_")+"_destination_progress_incompatible") {
			t.Fatalf("unexpected progress error: %s", reply.Body.String())
		}
		var moved store.Entry
		if expected == http.StatusOK && json.Unmarshal(reply.Body.Bytes(), &moved) != nil {
			t.Fatalf("invalid response: %s", reply.Body.String())
		}
		return moved
	}
	relink(false, noConsent, false)
	queueExec(t, admin, "UPDATE anime SET episode_count=6 WHERE id=$1", target)
	relink(true, http.StatusConflict, true)
	if archive(source) != original {
		t.Fatal("incompatible destination changed the archive")
	}
	queueExec(t, admin, "UPDATE anime SET episode_count=7 WHERE id=$1", target)
	queueExec(t, admin, `CREATE FUNCTION refuse_synthetic_archive_restore() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN RAISE EXCEPTION 'synthetic archive restore failure'; END $$;
		CREATE TRIGGER refuse_synthetic_archive_restore BEFORE INSERT ON watch_cycles
		FOR EACH ROW EXECUTE FUNCTION refuse_synthetic_archive_restore()`)
	relink(true, http.StatusInternalServerError, false)
	if archive(source) != original {
		t.Fatal("failed archive restoration lost the original snapshot")
	}
	queueExec(t, admin, "DROP TRIGGER refuse_synthetic_archive_restore ON watch_cycles")
	moved := relink(true, http.StatusOK, false)
	if moved.ID == entry.ID || moved.AnimeID != target || moved.WatchCycle != 2 || moved.Rating != 5 || archive(target) != original {
		t.Fatalf("replacement lost original rewatch state: %+v", moved)
	}
	if moved.WatchStatus != current.WatchStatus {
		t.Fatalf("watch status changed: %q", moved.WatchStatus)
	}
	if status != "WATCHING" {
		var completion string
		if err := admin.QueryRow(ctx, "SELECT completed_at::text FROM user_anime WHERE id=$1", moved.ID).Scan(&completion); err != nil || completion != "2026-01-03" {
			t.Fatalf("completion date changed: %q %v", completion, err)
		}
	}
	history, found, err := repo.WatchHistory(ctx, moved.ID, 0)
	if err != nil || !found || len(history.Items) != 1 || history.Items[0].Total == nil || *history.Items[0].Total != 12 {
		t.Fatalf("archived totals changed: %+v %t %v", history, found, err)
	}
	relink(true, http.StatusNotFound, false)
}
