package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/platform/postgres"
)

func TestPreviewTitleIDCompatibility(t *testing.T) {
	const pinned = "46f43baf-3936-8267-b0cc-c13ae95ccd23"
	if id := previewTitleID("offline-preview-black-clover", "second-tv-2026"); id.String() != pinned {
		t.Fatalf("changed portable identity: %v", id)
	}
	if previewTitleID("review-a", "season-1") == previewTitleID("review-b", "season-1") ||
		previewTitleID("review-a", "season-1") == previewTitleID("review-a", "season-2") {
		t.Fatal("provider and exact installment must both namespace the ID")
	}
}

func TestFreshPreviewWatchListPortability(t *testing.T) {
	if os.Getenv("LOCAL_PREVIEW_INTEGRATION") != "1" {
		t.Skip("set LOCAL_PREVIEW_INTEGRATION=1 with disposable PostgreSQL 17 binaries on PATH")
	}
	t.Chdir("../..")
	ctx := context.Background()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	start := func(now time.Time) (*postgres.DB, http.Handler, string, string, map[string]string) {
		t.Helper()
		dir := t.TempDir()
		state, err := openRehearsal(dir, "")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(state.close)
		admin, curator, db, stop, err := startDatabase(ctx, dir, cleanEnv(dir, "127.0.0.1:8080"), state)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(stop)
		t.Cleanup(func() { _ = admin.Close(ctx); _ = curator.Close(ctx); db.Close() })
		if err := seedPreviewCatalog(ctx, admin, curator, now); err != nil {
			t.Fatal(err)
		}
		token := func(email, password string) string {
			t.Helper()
			if err := createSyntheticAccount(ctx, db, email, password); err != nil {
				t.Fatal(err)
			}
			login, err := db.Login(ctx, email, password)
			if err != nil {
				t.Fatal(err)
			}
			return login.Token
		}
		rows, err := admin.Query(ctx, "SELECT canonical_title, id::text FROM anime ORDER BY canonical_title")
		if err != nil {
			t.Fatal(err)
		}
		ids := map[string]string{}
		for rows.Next() {
			var key, id string
			if err := rows.Scan(&key, &id); err != nil {
				rows.Close()
				t.Fatal(err)
			}
			if ids[key] != "" {
				rows.Close()
				t.Fatalf("ambiguous preview title: %s", key)
			}
			ids[key] = id
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		return db, httpapi.NewLocalPreviewRouter(logger, db, 3000), token(previewEmail, state.keys.First), token(secondEmail, state.keys.Second), ids
	}
	request := func(h http.Handler, token, method, path string, body []byte, status int, into any) []byte {
		t.Helper()
		r := httptest.NewRequest(method, path, bytes.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status || (into != nil && json.Unmarshal(w.Body.Bytes(), into) != nil) {
			t.Fatalf("%s %s: got %d %s, expected %d", method, path, w.Code, w.Body, status)
		}
		return w.Body.Bytes()
	}
	first, source, sourceToken, otherSource, sourceIDs := start(time.Now().UTC())
	destDB, dest, destToken, otherDest, destIDs := start(time.Now().UTC())

	repo := first.Repository(sourceToken)
	// Exercise starter, two later editorial batches and a date-only TV sequel.
	for _, name := range []string{"Solo Leveling", "Naruto Shippuden", "Bleach: Thousand-Year Blood War", "Black Clover Season 2"} {
		id := sourceIDs[name]
		if id == "" {
			t.Fatalf("missing source title %q", name)
		}
		entry, err := repo.Add(ctx, id, "WATCHING", 0)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok, err := repo.SetEpisodeProgress(ctx, entry.ID, []int32{1, 3}); err != nil || !ok {
			t.Fatalf("could not save exact progress for %q: %v", name, err)
		}
		if _, ok, err := repo.Rate(ctx, id, 4); err != nil || !ok {
			t.Fatalf("could not save series rating for %q: %v", name, err)
		}
		if name == "Black Clover Season 2" {
			if _, ok, err := repo.SetSeasonRating(ctx, entry.ID, 1, new(2)); err != nil || !ok {
				t.Fatalf("could not save a separate season rating: %v", err)
			}
		}
	}
	legacy := request(source, sourceToken, "GET", "/api/v1/tracker/export", nil, 200, nil)
	if bytes.Contains(legacy, []byte(`"seasonRating"`)) || !bytes.Contains(legacy, []byte(`"version":1`)) {
		t.Fatal("the legacy export changed")
	}
	blob := request(source, sourceToken, "GET", "/api/v1/tracker/export?version=2", nil, 200, nil)
	var v2 struct {
		Version int
		Entries []struct {
			AnimeID      string
			Rating       int
			SeasonRating *struct {
				Score, SeasonNumber int
				MediaType           string
			}
		}
	}
	if err := json.Unmarshal(blob, &v2); err != nil || v2.Version != 2 {
		t.Fatal("expected a version-two watch list")
	}
	var target int
	for i, entry := range v2.Entries {
		if entry.AnimeID != sourceIDs["Black Clover Season 2"] {
			if entry.SeasonRating != nil {
				t.Fatalf("unrated season acquired a score: %+v", entry)
			}
			continue
		}
		target = i + 1
		if entry.Rating != 4 || entry.SeasonRating == nil || entry.SeasonRating.Score != 2 ||
			entry.SeasonRating.SeasonNumber != 2 || entry.SeasonRating.MediaType != "TV" {
			t.Fatalf("exact season and series rating were not exported separately: %+v", entry)
		}
	}
	if target == 0 {
		t.Fatal("missing rated season")
	}
	badPart := bytes.Replace(blob, []byte(`"seasonNumber":2`), []byte(`"seasonNumber":2,"partNumber":1`), 1)
	badVersion := bytes.Replace(blob, []byte(`"version":2`), []byte(`"version":1`), 1)
	request(dest, destToken, "POST", "/api/v1/tracker/import", badVersion, 400, nil)
	for _, suffix := range []string{"/preview", ""} {
		var errorBody struct {
			EntryNumber int
			Reason      string
		}
		request(dest, destToken, "POST", "/api/v1/tracker/import"+suffix, badPart, 422, &errorBody)
		if errorBody.EntryNumber != target || errorBody.Reason != "invalid_season_rating_scope" {
			t.Fatalf("wrong fixed scope issue: %+v", errorBody)
		}
	}
	var p postgres.WatchListImportResult
	request(dest, destToken, "POST", "/api/v1/tracker/import/preview", blob, 200, &p)
	if p.Added != 4 || p.Skipped != 0 || p.Redirected != 0 {
		t.Fatalf("wrong transfer preview: %+v", p)
	}
	if !reflect.DeepEqual(sourceIDs, destIDs) {
		t.Fatal("fresh local preview catalog identities must survive rebuilding its database")
	}
	if n, err := destDB.Repository(destToken).Library(ctx); err != nil || len(n) != 0 {
		t.Fatalf("dry run wrote state: count=%d, error=%v", len(n), err)
	}
	request(dest, destToken, "POST", "/api/v1/tracker/import", blob, 200, &p)
	if p.Added != 4 || p.Skipped != 0 || p.Redirected != 0 {
		t.Fatalf("wrong transfer result: %+v", p)
	}
	got := request(dest, destToken, "GET", "/api/v1/tracker/export?version=2", nil, 200, nil)
	if !bytes.Equal(blob, got) {
		t.Fatal("transfer changed the exact titles, episode numbers, status or series ratings")
	}
	request(dest, destToken, "POST", "/api/v1/tracker/import", blob, 200, &p)
	if p.Added != 0 || p.Skipped != 4 {
		t.Fatalf("replayed transfer rewrote entries: %+v", p)
	}
	for i, owner := range []struct {
		h     http.Handler
		token string
	}{{source, otherSource}, {dest, otherDest}} {
		var out postgres.WatchListExport
		request(owner.h, owner.token, "GET", "/api/v1/tracker/export?version=2", nil, 200, &out)
		if len(out.Entries) != 0 {
			t.Fatalf("transfer affected second owner %d", i)
		}
	}
}
