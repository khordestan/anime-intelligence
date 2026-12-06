package postgres_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/platform/postgres"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

func TestOwnerCombinesReviewedWatchHistories(t *testing.T) {
	db, admin, _, runtimeDSN := testDB(t)
	ctx := context.Background()
	account, err := db.Register(ctx, "combine-viewing@example.test", "synthetic-combine-viewing-password")
	if err != nil {
		t.Fatal(err)
	}
	verifyAccount(t, db, account.Token)
	repo := db.Repository(account.Token)
	const source = "30000000-0000-4000-8000-000000000311"
	const target = "30000000-0000-4000-8000-000000000312"
	const mapping = "30000000-0000-4000-8000-000000000313"
	queueExec(t, admin, `INSERT INTO anime(id,canonical_title,episode_count)
		VALUES($1,'Synthetic duplicate',12),($2,'Synthetic duplicate',12)`, source, target)
	queueExec(t, admin, `INSERT INTO anime_external_ids(id,anime_id,provider,external_id)
		VALUES($1,$2,'synthetic-owner-reconciliation','original')`, mapping, source)
	reviewer := connectMergeReviewer(t, admin, runtimeDSN)
	merge := func(apply bool) ([]string, error) {
		t.Helper()
		var mappings []string
		err := reviewer.QueryRow(ctx, `SELECT ARRAY(SELECT unnest(public.review_catalog_placeholder_merge(
			$1,$2,ARRAY[$3::text::uuid],'https://example.test/review/owner-reconciliation',$4))::text)`,
			source, target, mapping, apply).Scan(&mappings)
		return mappings, err
	}
	from, err := repo.Add(ctx, source, "WATCHING", 2)
	if err != nil {
		t.Fatal(err)
	}
	to, err := repo.Add(ctx, target, "ON_HOLD", 2)
	if err != nil {
		t.Fatal(err)
	}
	queueExec(t, admin, `UPDATE user_anime SET notes=CASE WHEN anime_id=$2 THEN 'Source note' ELSE 'Destination note' END,watch_cycle=2
		WHERE user_id=$1 AND anime_id IN ($2,$3)`, account.User.ID, source, target)
	queueExec(t, admin, `UPDATE watch_progress SET watched_episode_numbers=CASE WHEN anime_id=$2 THEN ARRAY[1,3] ELSE ARRAY[2,3] END
		WHERE user_id=$1 AND anime_id IN ($2,$3)`, account.User.ID, source, target)
	queueExec(t, admin, `INSERT INTO watch_cycles(user_id,anime_id,cycle_number,episodes_watched,total_episodes,rating)
		VALUES($1,$2,1,12,12,5),($1,$3,1,12,12,3)`, account.User.ID, source, target)
	queueExec(t, admin, `INSERT INTO user_ratings(user_id,anime_id,score) VALUES($1,$2,5),($1,$3,3)`, account.User.ID, source, target)
	if _, err := merge(false); err == nil || !strings.Contains(err.Error(), "dependent records") {
		t.Fatalf("unreconciled owner history did not block catalog merge: %v", err)
	}

	opts := postgres.CombineViewingOptions{SourceUpdatedAt: from.UpdatedAt, DestinationUpdatedAt: to.UpdatedAt.Add(-time.Second)}
	if _, _, err := repo.CombineViewing(ctx, from.ID, target, opts); !errors.Is(err, postgres.ErrPlanningRelinkConflict) {
		t.Fatalf("stale destination accepted: %v", err)
	}
	opts.DestinationUpdatedAt = to.UpdatedAt
	if _, _, err := repo.CombineViewing(ctx, from.ID, target, opts); !errors.Is(err, postgres.ErrCombineRatings) {
		t.Fatalf("conflicting ratings accepted without choice: %v", err)
	}
	before, err := repo.Library(ctx)
	if err != nil || len(before) != 2 {
		t.Fatalf("failed combination changed library: %+v %v", before, err)
	}
	opts.RatingPreference = "source"
	handler := httpapi.NewPostgresRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db)
	payload, err := json.Marshal(map[string]any{
		"targetAnimeId": target, "expectedUpdatedAt": opts.SourceUpdatedAt,
		"destinationUpdatedAt": opts.DestinationUpdatedAt, "ratingPreference": opts.RatingPreference,
	})
	if err != nil {
		t.Fatal(err)
	}
	submit := func(token string, want int) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest("POST", "/api/v1/tracker/"+from.ID+"/combine", bytes.NewReader(payload))
		if token != "" {
			request.Header.Set("Authorization", "Bearer "+token)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != want || response.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("combine status=%d, want=%d: %s", response.Code, want, response.Body)
		}
		return response
	}
	submit("", 401)
	other, err := db.Register(ctx, "combine-other@example.test", "synthetic-combine-other-password")
	if err != nil {
		t.Fatal(err)
	}
	submit(other.Token, 403)
	verifyAccount(t, db, other.Token)
	submit(other.Token, 404)
	response := submit(account.Token, 200)
	var combined store.Entry
	if err := json.Unmarshal(response.Body.Bytes(), &combined); err != nil || combined.ID == from.ID || combined.ID == to.ID ||
		combined.AnimeID != target || combined.WatchStatus != "ON_HOLD" || combined.WatchCycle != 3 ||
		combined.EpisodesWatched != 3 || combined.Rating != 5 {
		t.Fatalf("combined history: %+v err=%v", combined, err)
	}

	for _, apply := range []bool{false, true, true} {
		mappings, err := merge(apply)
		if err != nil || !slices.Equal(mappings, []string{mapping}) {
			t.Fatalf("catalog merge after owner combination (apply=%t): mappings=%v err=%v", apply, mappings, err)
		}
	}
	var redirectTarget string
	if err := admin.QueryRow(ctx, `SELECT anime_id::text FROM anime_redirects WHERE retired_id=$1`, source).
		Scan(&redirectTarget); err != nil || redirectTarget != target {
		t.Fatalf("reviewed redirect: target=%q err=%v", redirectTarget, err)
	}
	after, err := repo.Library(ctx)
	if err != nil || len(after) != 1 || after[0].ID != combined.ID || after[0].Rating != combined.Rating {
		t.Fatalf("catalog merge changed the combined library entry: %+v err=%v", after, err)
	}

	var note string
	var numbers []int32
	var archive []int32
	err = admin.QueryRow(ctx, `SELECT ua.notes,p.watched_episode_numbers,
		ARRAY(SELECT rating::integer FROM watch_cycles c WHERE c.user_id=$1 AND c.anime_id=$2 ORDER BY cycle_number)
		FROM user_anime ua JOIN watch_progress p USING(user_id,anime_id) WHERE ua.user_id=$1 AND ua.anime_id=$2`,
		account.User.ID, target).Scan(&note, &numbers, &archive)
	if err != nil || note != "Destination note\n\nSource note" || !slices.Equal(numbers, []int32{1, 2, 3}) || !slices.Equal(archive, []int32{3, 5}) {
		t.Fatalf("note=%q episodes=%v archived ratings=%v err=%v", note, numbers, archive, err)
	}
	if _, found, err := repo.CombineViewing(ctx, from.ID, target, opts); err != nil || found {
		t.Fatalf("stale source still usable: found=%t err=%v", found, err)
	}
}
