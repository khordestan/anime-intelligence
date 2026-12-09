package postgres_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/platform/postgres"
)

func TestWatchListRestoreThroughReviewedRedirect(t *testing.T) {
	db, owner, _, runtimeDSN := testDB(t)
	ctx := context.Background()
	reviewer := connectMergeReviewer(t, owner, runtimeDSN)
	const retired = "30000000-0000-4000-8000-000000000841"
	const survivor = "30000000-0000-4000-8000-000000000842"
	const second = "30000000-0000-4000-8000-000000000843"
	const unmapped = "30000000-0000-4000-8000-000000000844"
	queueExec(t, owner, `INSERT INTO anime(id,canonical_title,episode_count) VALUES
		($1,'Synthetic duplicate',12),($2,'Synthetic duplicate',12),($3,'Synthetic second entry',10)`, retired, survivor, second)

	handler := httpapi.NewPostgresRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db)
	call := func(method, path, token string, payload []byte, status int) []byte {
		t.Helper()
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, "/api/v1/tracker/"+path, bytes.NewReader(payload))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		handler.ServeHTTP(w, req)
		if w.Code != status || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s %s: got %d (want %d): %s", method, path, w.Code, status, w.Body)
		}
		return w.Body.Bytes()
	}
	fixtureAccount := func(email string) string {
		t.Helper()
		session, err := db.Register(ctx, email, "synthetic-restore-password")
		if err != nil {
			t.Fatal(err)
		}
		verifyAccount(t, db, session.Token)
		return session.Token
	}
	u := fixtureAccount("watchlist-restore-one@example.test")
	v := fixtureAccount("watchlist-restore-two@example.test")
	score := 4
	seed := postgres.WatchListExport{Version: 1, Entries: []postgres.WatchListExportEntry{
		{AnimeID: retired, WatchStatus: "WATCHING", EpisodesWatched: 2, WatchedEpisodeNumbers: []int32{2, 7}, Rating: &score},
	}}
	if _, err := db.Repository(u).ImportWatchList(ctx, seed); err != nil {
		t.Fatal(err)
	}
	stored := call(http.MethodGet, "export", u, nil, http.StatusOK)
	var original postgres.WatchListExport
	if err := json.Unmarshal(stored, &original); err != nil || len(original.Entries) != 1 || original.Entries[0].AnimeID != retired {
		t.Fatalf("expected legacy export, got %s: %v", stored, err)
	}

	// Remove only the synthetic current row before the reviewed merge. The
	// previous downloaded bytes remain unchanged while the catalog moves on.
	var entryID string
	if err := owner.QueryRow(ctx, "SELECT id::text FROM user_anime WHERE anime_id=$1", retired).Scan(&entryID); err != nil {
		t.Fatal(err)
	}
	if ok, err := db.Repository(u).Remove(ctx, entryID); err != nil || !ok {
		t.Fatalf("remove fixture tracker: %v %v", ok, err)
	}
	queueExec(t, reviewer, `SELECT public.review_catalog_placeholder_merge(
		$1,$2,ARRAY[]::uuid[],'https://example.test/restore-review',true)`, retired, survivor)

	otherRepo := db.Repository(v)
	if _, err := otherRepo.Add(ctx, survivor, "COMPLETED", 12); err != nil {
		t.Fatal(err)
	}
	otherBefore := call(http.MethodGet, "export", v, nil, http.StatusOK)
	assertCounts := func(path, token string, payload []byte, want [3]int) {
		t.Helper()
		var result struct{ Added, Skipped, Redirected int }
		value := call(http.MethodPost, path, token, payload, http.StatusOK)
		if err := json.Unmarshal(value, &result); err != nil || [3]int{result.Added, result.Skipped, result.Redirected} != want {
			t.Fatalf("%s: got %s, want counts %v: %v", path, value, want, err)
		}
	}
	assertEmpty := func() {
		t.Helper()
		var list postgres.WatchListExport
		if err := json.Unmarshal(call(http.MethodGet, "export", u, nil, http.StatusOK), &list); err != nil || len(list.Entries) != 0 {
			t.Fatalf("expected empty destination, got %+v: %v", list, err)
		}
	}
	assertCounts("import/preview", u, stored, [3]int{1, 0, 1})
	assertEmpty()
	for _, fail := range []struct {
		name, reason string
		row          int
		rows         []postgres.WatchListExportEntry
	}{
		{"duplicate after resolution", "duplicate_destination", 2, []postgres.WatchListExportEntry{
			original.Entries[0], {AnimeID: survivor, WatchStatus: "DROPPED"},
		}},
		{"same name but unmapped", "missing_catalog_title", 2, []postgres.WatchListExportEntry{
			original.Entries[0], {AnimeID: unmapped, Title: "Synthetic duplicate", WatchStatus: "PLANNING"},
		}},
		{"stale exact progress", "invalid_episode_selection", 1, []postgres.WatchListExportEntry{
			{AnimeID: retired, WatchStatus: "WATCHING", EpisodesWatched: 1, WatchedEpisodeNumbers: []int32{13}},
			{AnimeID: survivor, WatchStatus: "COMPLETED"},
		}},
	} {
		failed := postgres.WatchListExport{Version: 1, Entries: append(fail.rows, postgres.WatchListExportEntry{AnimeID: second, WatchStatus: "PLANNING"})}
		payload, err := json.Marshal(failed)
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range []string{"import/preview", "import"} {
			message := call(http.MethodPost, path, u, payload, http.StatusUnprocessableEntity)
			var body map[string]any
			if err := json.Unmarshal(message, &body); err != nil || len(body) != 3 ||
				body["error"] != "watch_list_catalog_mismatch" || body["entryNumber"] != float64(fail.row) || body["reason"] != fail.reason {
				t.Fatalf("%s %s: expected only first offending row and reason, got %s", fail.name, path, message)
			}
			assertEmpty()
		}
	}

	assertCounts("import", u, stored, [3]int{1, 0, 1})
	assertCounts("import", u, stored, [3]int{0, 1, 1})
	assertCounts("import", v, stored, [3]int{0, 1, 1})
	if after := call(http.MethodGet, "export", v, nil, http.StatusOK); !bytes.Equal(otherBefore, after) {
		t.Fatal("import changed the second owner's existing entry")
	}
	var restored postgres.WatchListExport
	data := call(http.MethodGet, "export", u, nil, http.StatusOK)
	if err := json.Unmarshal(data, &restored); err != nil || len(restored.Entries) != 1 {
		t.Fatalf("restored export: %s %v", data, err)
	}
	entry := restored.Entries[0]
	if entry.AnimeID != survivor || entry.WatchStatus != "WATCHING" || entry.EpisodesWatched != 2 ||
		!slices.Equal(entry.WatchedEpisodeNumbers, []int32{2, 7}) || entry.Rating == nil || *entry.Rating != score {
		t.Fatalf("restore did not preserve the canonical entry: %+v", entry)
	}
	var follows int
	if err := owner.QueryRow(ctx, "SELECT count(*) FROM user_follows").Scan(&follows); err != nil || follows != 0 {
		t.Fatalf("restore created a release follow: %d %v", follows, err)
	}
}
