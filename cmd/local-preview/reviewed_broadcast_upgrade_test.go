package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/platform/catalogsync"
	"github.com/khordestan/anime-intelligence/internal/platform/postgres"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

func TestBroadcastCatalogRequiresExistingExclusiveRehearsal(t *testing.T) {
	if _, err := selectedPreviewUpgrade(false, false, true, true, false, false, false); err == nil {
		t.Fatal("cannot combine broadcast and films updates")
	}
	selected, err := selectedPreviewUpgrade(false, false, false, true, false, false, false)
	if err != nil || selected != broadcastPreviewUpgrade {
		t.Fatalf("wrong upgrade selection: %q %v", selected, err)
	}
	if err := run(context.Background(), nil, io.Discard, "", defaultAPIPort, defaultDashboardPort, selected, npmInstall{}); err == nil {
		t.Fatal("missing rehearsal path accepted")
	}
	parent := t.TempDir()
	missing := filepath.Join(parent, "missing")
	if state, err := openRehearsalState(parent, missing, true); err == nil {
		state.close()
		t.Fatal("nonexistent rehearsal accepted")
	}
	if _, err := os.Stat(missing); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("upgrade created a directory: %v", err)
	}
}

func TestRetainedBroadcastCatalogUpgrade(t *testing.T) {
	if os.Getenv("LOCAL_PREVIEW_INTEGRATION") != "1" {
		t.Skip("set LOCAL_PREVIEW_INTEGRATION=1 with disposable PostgreSQL 17 tools")
	}
	t.Chdir("../..")
	ctx := context.Background()
	parent := t.TempDir()
	path := filepath.Join(parent, "state")
	now := time.Now().UTC()
	type ownerSnapshot struct {
		Entry    store.Entry
		Note     postgres.TrackerNotes
		Progress postgres.EpisodeProgress
		Follow   postgres.Follow
	}
	read := func(repo *postgres.Repository, entryID string) ownerSnapshot {
		t.Helper()
		entries, err := repo.Library(ctx)
		if err != nil || len(entries) != 1 || entries[0].ID != entryID {
			t.Fatal("private library mismatch")
		}
		note, ok, err := repo.TrackerNotes(ctx, entryID)
		if err != nil || !ok {
			t.Fatal("missing private note")
		}
		progress, ok, err := repo.EpisodeProgress(ctx, entryID)
		if err != nil || !ok {
			t.Fatal("missing exact private progress")
		}
		follows, err := repo.Follows(ctx)
		if err != nil || len(follows) != 1 {
			t.Fatal("private follows mismatch")
		}
		return ownerSnapshot{entries[0], note, progress, follows[0]}
	}
	start := func(existing bool) (rehearsalState, *pgx.Conn, *pgx.Conn, *postgres.DB, func()) {
		t.Helper()
		state, err := openRehearsalState(parent, path, existing)
		if err != nil || state.fresh == existing {
			t.Fatalf("could not open expected rehearsal: %v", err)
		}
		admin, curator, db, stop, err := startDatabase(ctx, parent, cleanEnv(parent, "127.0.0.1:8080"), state)
		if err != nil {
			state.close()
			t.Fatal(err)
		}
		return state, admin, curator, db, func() { db.Close(); curator.Close(ctx); admin.Close(ctx); stop(); state.close() }
	}
	var saved [2]ownerSnapshot
	emails := [2]string{previewEmail, secondEmail}
	signIn := func(db *postgres.DB, i int, secret string) *postgres.Repository {
		t.Helper()
		login, err := db.Login(ctx, emails[i], secret)
		if err != nil {
			t.Fatal("could not sign in synthetic owner")
		}
		return db.Repository(login.Token)
	}
	state, admin, curator, db, closeOld := start(false)
	defer func() {
		if closeOld != nil {
			closeOld()
		}
	}()
	if err := seedPreviewProgression(ctx, admin, curator, now); err != nil {
		t.Fatal(err)
	}
	secrets := [2]string{state.keys.First, state.keys.Second}
	for i, scope := range []string{"FRANCHISE", "ANIME"} {
		if err := createSyntheticAccount(ctx, db, emails[i], secrets[i]); err != nil {
			t.Fatal(err)
		}
		repo := signIn(db, i, secrets[i])
		anime := previewProgression[i].id
		entry, err := repo.Add(ctx, anime, "WATCHING", 0)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok, err := repo.SetEpisodeProgress(ctx, entry.ID, []int32{int32(i + 1), int32(i + 4)}); err != nil || !ok {
			t.Fatal("could not save exact progress")
		}
		if _, ok, err := repo.Rate(ctx, anime, i+3); err != nil || !ok {
			t.Fatal("could not save rating")
		}
		note, ok, err := repo.TrackerNotes(ctx, entry.ID)
		if err != nil || !ok {
			t.Fatal("could not read note version")
		}
		if _, ok, err := repo.SetTrackerNotes(ctx, entry.ID, []string{"synthetic first owner", "synthetic second owner"}[i], note.UpdatedAt); err != nil || !ok {
			t.Fatal("could not save notes")
		}
		if ok, err := repo.FollowScope(ctx, anime, []string{"SUB", "DUB"}[i], scope); err != nil || !ok {
			t.Fatal("could not save release follow")
		}
		saved[i] = read(repo, entry.ID)
	}
	if err := state.finish(); err != nil {
		t.Fatal(err)
	}
	closeOld()
	closeOld = nil
	_, admin, _, db, closeNew := start(true)
	defer closeNew()
	count := func(want int, sql string, args ...any) {
		t.Helper()
		var got int
		if err := admin.QueryRow(ctx, sql, args...).Scan(&got); err != nil || got != want {
			t.Fatalf("count=%d wanted %d: %v", got, want, err)
		}
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := admin.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	assertAbsent := func() {
		t.Helper()
		count(0, "SELECT count(*) FROM data_sources WHERE provider_key=ANY($1)", []string{frierenPreviewProvider, blackCloverProvider})
		count(0, "SELECT count(*) FROM anime_external_ids WHERE provider=ANY($1)", []string{frierenPreviewProvider, blackCloverProvider})
		count(0, "SELECT count(*) FROM anime WHERE canonical_title LIKE 'Frieren:%'")
	}
	refusal := func() {
		t.Helper()
		if added, err := addPreviewBroadcastCatalog(ctx, admin, now); added != 0 || !errors.Is(err, errPreviewBroadcast) {
			t.Fatalf("expected all-or-nothing refusal: %d %v", added, err)
		}
		assertAbsent()
	}
	// Conflict is in the second source after the first source was processed.
	exec("INSERT INTO anime(canonical_title) VALUES ('ブラッククローバー 2nd Season')")
	refusal()
	count(1, "SELECT count(*) FROM anime WHERE canonical_title='ブラッククローバー 2nd Season'")
	exec("DELETE FROM anime WHERE canonical_title='ブラッククローバー 2nd Season'")
	exec("ALTER TABLE anime ADD CONSTRAINT synthetic_block_broadcast_last CHECK(canonical_title<>'Black Clover Season 2')")
	refusal()
	exec("ALTER TABLE anime DROP CONSTRAINT synthetic_block_broadcast_last")
	if added, err := addPreviewBroadcastCatalog(ctx, admin, now); added != 5 || err != nil {
		t.Fatalf("additive update: %d %v", added, err)
	}
	if added, err := addPreviewBroadcastCatalog(ctx, admin, now.Add(time.Second)); added != 0 || err != nil {
		t.Fatalf("exact replay: %d %v", added, err)
	}
	count(2, `SELECT count(*) FROM data_sources d JOIN catalog_sync_state s ON s.source_id=d.id
  WHERE provider_key=ANY($1) AND s.observed_at=$2`, []string{frierenPreviewProvider, blackCloverProvider}, now.Truncate(time.Microsecond))
	count(0, `SELECT (SELECT count(*) FROM airing_schedule)+(SELECT count(*) FROM domain_events)+
  (SELECT count(*) FROM notifications)+(SELECT count(*) FROM release_email_jobs)`)
	h := httpapi.NewLocalPreviewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db, 3000)
	for _, tc := range []struct {
		provider, key   string
		episodes, dates int
		known           bool
	}{
		{frierenPreviewProvider, "frieren-s1", 28, 5, true}, {frierenPreviewProvider, "frieren-s2", 10, 10, true},
		{frierenPreviewProvider, "frieren-s3", 0, 0, false}, {blackCloverProvider, "original-tv-2017", 170, 1, true},
		{blackCloverProvider, "second-tv-2026", 0, 10, false},
	} {
		id := previewTitleID(tc.provider, tc.key).String()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/anime/"+id+"/details", nil))
		var d store.CatalogDetails
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &d) != nil || d.Anime.ID != id ||
			d.Anime.EpisodeCountKnown != tc.known || d.Anime.EpisodeCount != tc.episodes || len(d.ConfirmedEpisodeDates) != tc.dates ||
			len(d.Episodes) != 0 || !slices.Contains(d.ExternalIDs, store.CatalogExternalID{Provider: tc.provider, ExternalID: tc.key}) {
			t.Fatalf("wrong updated installment %s: %d %+v", tc.key, w.Code, d)
		}
	}
	for i, secret := range secrets {
		if got := read(signIn(db, i, secret), saved[i].Entry.ID); !reflect.DeepEqual(got, saved[i]) {
			t.Fatalf("synthetic owner %d changed", i)
		}
	}
	// Recognizing the source is not sufficient if a canonical edge is missing.
	exec("DELETE FROM anime_relations WHERE source_anime_id=$1", previewTitleID(frierenPreviewProvider, "frieren-s3"))
	if added, err := addPreviewBroadcastCatalog(ctx, admin, now.Add(time.Second)); added != 0 || !errors.Is(err, errPreviewBroadcast) {
		t.Fatalf("partially modified source should not be repaired: %d %v", added, err)
	}
}

func TestRetainedBroadcastCatalogCanAddOnlyMissingSource(t *testing.T) {
	if os.Getenv("LOCAL_PREVIEW_INTEGRATION") != "1" {
		t.Skip("set LOCAL_PREVIEW_INTEGRATION=1 with disposable PostgreSQL 17 tools")
	}
	t.Chdir("../..")
	ctx := context.Background()
	dir := t.TempDir()
	state, err := openRehearsal(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	defer state.close()
	admin, curator, db, stop, err := startDatabase(ctx, dir, cleanEnv(dir, "127.0.0.1:8080"), state)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	defer admin.Close(ctx)
	defer curator.Close(ctx)
	defer db.Close()
	now := time.Now().UTC().Truncate(time.Microsecond)
	before := now.Add(-time.Minute)
	if err := seedBlackClover(ctx, admin, before); err != nil {
		t.Fatal(err)
	}
	if added, err := addPreviewBroadcastCatalog(ctx, admin, now); added != 3 || err != nil {
		t.Fatalf("should only add missing Frieren source: %d %v", added, err)
	}
	var at time.Time
	if err := admin.QueryRow(ctx, `SELECT s.observed_at FROM data_sources d JOIN catalog_sync_state s
  ON s.source_id=d.id WHERE d.provider_key=$1`, blackCloverProvider).Scan(&at); err != nil || !at.Equal(before) {
		t.Fatal("existing exact source was rewritten", err)
	}
}

func TestRetainedBroadcastCatalogKeepsLegacyBlackCloverIDs(t *testing.T) {
	if os.Getenv("LOCAL_PREVIEW_INTEGRATION") != "1" {
		t.Skip("set LOCAL_PREVIEW_INTEGRATION=1 with disposable PostgreSQL 17 tools")
	}
	t.Chdir("../..")
	ctx := context.Background()
	dir := t.TempDir()
	state, err := openRehearsal(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	defer state.close()
	admin, curator, db, stop, err := startDatabase(ctx, dir, cleanEnv(dir, "127.0.0.1:8080"), state)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	defer admin.Close(ctx)
	defer curator.Close(ctx)
	defer db.Close()
	before := time.Now().UTC().Truncate(time.Microsecond).Add(-time.Minute)
	// Match the first released Black Clover importer: source registered,
	// no prebound titles, so PostgreSQL assigns legacy v4 UUIDs.
	if _, err := admin.Exec(ctx, "INSERT INTO data_sources(provider_key,display_name,enabled,policy_url) VALUES($1,$2,true,$3)",
		blackCloverProvider, blackCloverName, blackCloverReview); err != nil {
		t.Fatal(err)
	}
	if _, err := catalogsync.Import(ctx, admin, blackCloverOriginalBundle(before), before); err != nil {
		t.Fatal(err)
	}
	var oldID string
	if err := admin.QueryRow(ctx, "SELECT anime_id::text FROM anime_external_ids WHERE provider=$1 AND external_id='original-tv-2017'",
		blackCloverProvider).Scan(&oldID); err != nil || oldID[14] != '4' {
		t.Fatalf("missing legacy ID: %v", err)
	}
	if err := createSyntheticAccount(ctx, db, previewEmail, state.keys.First); err != nil {
		t.Fatal(err)
	}
	login, err := db.Login(ctx, previewEmail, state.keys.First)
	if err != nil {
		t.Fatal(err)
	}
	repo := db.Repository(login.Token)
	entry, err := repo.Add(ctx, oldID, "WATCHING", 42)
	if err != nil {
		t.Fatal(err)
	}
	if added, err := addPreviewBroadcastCatalog(ctx, admin, time.Now().UTC()); added != 3 || err != nil {
		t.Fatalf("existing exact legacy source refused: %d %v", added, err)
	}
	if added, err := addPreviewBroadcastCatalog(ctx, admin, time.Now().UTC()); added != 0 || err != nil {
		t.Fatalf("legacy replay should be read-only: %d %v", added, err)
	}
	rows, err := repo.Library(ctx)
	if err != nil || len(rows) != 1 || !reflect.DeepEqual(rows[0], entry) {
		t.Fatalf("legacy track state changed: %v", err)
	}
	var at time.Time
	if err := admin.QueryRow(ctx, `SELECT s.observed_at FROM data_sources d JOIN catalog_sync_state s
  ON s.source_id=d.id WHERE d.provider_key=$1`, blackCloverProvider).Scan(&at); err != nil || !at.Equal(before) {
		t.Fatal("legacy source was rewritten", err)
	}
}
