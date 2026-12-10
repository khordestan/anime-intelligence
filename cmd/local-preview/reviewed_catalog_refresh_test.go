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
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/platform/postgres"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

func TestReviewedCatalogRefreshRequiresExclusiveExistingRehearsal(t *testing.T) {
	for i := range 4 {
		choices := [5]bool{4: true}
		choices[i] = true
		if _, err := selectedPreviewUpgrade(choices[0], choices[1], choices[2], choices[3], choices[4], false, false); err == nil {
			t.Fatalf("refresh accepted an additional catalog flag: %d", i)
		}
	}
	selection, err := selectedPreviewUpgrade(false, false, false, false, true, false, false)
	if err != nil || selection != refreshPreviewUpgrade {
		t.Fatalf("incorrect selection: %q %v", selection, err)
	}
	if err := run(context.Background(), nil, io.Discard, "", defaultAPIPort, defaultDashboardPort, selection, npmInstall{}); err == nil {
		t.Fatal("refresh must reject a missing rehearsal path")
	}
}

func TestReviewedCatalogRefreshIsAtomicAndPreservesRetainedOwners(t *testing.T) {
	if os.Getenv("LOCAL_PREVIEW_INTEGRATION") != "1" {
		t.Skip("set LOCAL_PREVIEW_INTEGRATION=1 with disposable PostgreSQL 17 tools")
	}
	t.Chdir("../..")
	ctx := context.Background()
	parent := t.TempDir()
	path := filepath.Join(parent, "state")
	now := time.Now().UTC().Add(-5 * time.Minute).Truncate(time.Microsecond)
	start := func(existing bool) (rehearsalState, *pgx.Conn, *pgx.Conn, *postgres.DB, func()) {
		t.Helper()
		state, err := openRehearsalState(parent, path, existing)
		if err != nil || state.fresh == existing {
			t.Fatalf("unexpected retained rehearsal: %v", err)
		}
		admin, curator, db, stop, err := startDatabase(ctx, parent, cleanEnv(parent, "127.0.0.1:8080"), state)
		if err != nil {
			state.close()
			t.Fatal(err)
		}
		return state, admin, curator, db, func() { db.Close(); curator.Close(ctx); admin.Close(ctx); stop(); state.close() }
	}
	type ownerSnapshot struct {
		entry  store.Entry
		note   postgres.TrackerNotes
		follow postgres.Follow
	}
	snapshot := func(repo *postgres.Repository) ownerSnapshot {
		t.Helper()
		entries, err := repo.Library(ctx)
		if err != nil || len(entries) != 1 {
			t.Fatal("owner library mismatch")
		}
		note, ok, err := repo.TrackerNotes(ctx, entries[0].ID)
		if err != nil || !ok {
			t.Fatal("owner note mismatch")
		}
		follows, err := repo.Follows(ctx)
		if err != nil || len(follows) != 1 {
			t.Fatal("owner follow mismatch")
		}
		return ownerSnapshot{entries[0], note, follows[0]}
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
	// An existing exact film pack from the old command must not be reimported.
	if added, err := addPreviewFilms(ctx, admin, now); !added || err != nil {
		t.Fatalf("old film install failed: %v", err)
	}
	accounts := []string{previewEmail, secondEmail}
	secrets := []string{state.keys.First, state.keys.Second}
	owner := func(db *postgres.DB, i int) *postgres.Repository {
		t.Helper()
		session, err := db.Login(ctx, accounts[i], secrets[i])
		if err != nil {
			t.Fatal("synthetic login failed")
		}
		return db.Repository(session.Token)
	}
	var saved [2]ownerSnapshot
	for i, email := range accounts {
		if err := createSyntheticAccount(ctx, db, email, secrets[i]); err != nil {
			t.Fatal(err)
		}
		repo := owner(db, i)
		anime := previewProgression[0].id
		entry, err := repo.Add(ctx, anime, "WATCHING", i+1)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok, err := repo.Rate(ctx, anime, 3+i); err != nil || !ok {
			t.Fatal("could not save rating")
		}
		notes, ok, err := repo.TrackerNotes(ctx, entry.ID)
		if err != nil || !ok {
			t.Fatal("could not read note version")
		}
		if _, ok, err := repo.SetTrackerNotes(ctx, entry.ID, []string{"synthetic first owner", "synthetic second owner"}[i], notes.UpdatedAt); err != nil || !ok {
			t.Fatal("could not save note")
		}
		if ok, err := repo.FollowScope(ctx, anime, []string{"SUB", "DUB"}[i], []string{"FRANCHISE", "ANIME"}[i]); err != nil || !ok {
			t.Fatal("could not save follow")
		}
		saved[i] = snapshot(repo)
	}
	if err := state.finish(); err != nil {
		t.Fatal(err)
	}
	closeOld()
	closeOld = nil
	_, admin, _, db, closeNew := start(true)
	defer closeNew()
	exist := func(provider string, want int) {
		t.Helper()
		var count int
		if err := admin.QueryRow(ctx, "SELECT count(*) FROM anime_external_ids WHERE provider=$1", provider).Scan(&count); err != nil || count != want {
			t.Fatalf("unexpected mapping count for %s: %d %v", provider, count, err)
		}
	}
	const conflict = "Kaiju No 8 Season 2"
	if _, err := admin.Exec(ctx, "INSERT INTO anime(canonical_title) VALUES($1)", conflict); err != nil {
		t.Fatal(err)
	}
	if added, err := refreshPreviewCatalog(ctx, admin, now.Add(time.Minute)); added != 0 || !errors.Is(err, errPreviewRefresh) {
		t.Fatalf("late conflict did not refuse the full batch: %d %v", added, err)
	}
	for _, p := range []string{frierenPreviewProvider, blackCloverProvider, demonSlayerProvider, reviewedTVNumberingProvider} {
		exist(p, 0)
	}
	exist(previewFilmProvider, 10)
	if _, err := admin.Exec(ctx, "DELETE FROM anime WHERE canonical_title=$1", conflict); err != nil {
		t.Fatal(err)
	}
	if added, err := refreshPreviewCatalog(ctx, admin, now.Add(time.Minute)); added != 17 || err != nil {
		t.Fatalf("refresh missing packs: %d %v", added, err)
	}
	if added, err := refreshPreviewCatalog(ctx, admin, now.Add(2*time.Minute)); added != 0 || err != nil {
		t.Fatalf("refresh was not idempotent: %d %v", added, err)
	}
	exist(frierenPreviewProvider, 3)
	exist(blackCloverProvider, 2)
	exist(demonSlayerProvider, 6)
	exist(reviewedTVNumberingProvider, 6)
	exist(previewFilmProvider, 10)
	var oldFilmTime time.Time
	if err := admin.QueryRow(ctx, `SELECT s.observed_at FROM catalog_sync_state s JOIN data_sources d ON d.id=s.source_id WHERE d.provider_key=$1`, previewFilmProvider).Scan(&oldFilmTime); err != nil || !oldFilmTime.Equal(now) {
		t.Fatalf("already installed source was rewritten: %v", err)
	}
	h := httpapi.NewLocalPreviewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db, 3000)
	for _, tc := range []struct {
		provider, key, format string
		total, dates          int
	}{
		{frierenPreviewProvider, "frieren-s2", "TV", 10, 10}, {blackCloverProvider, "original-tv-2017", "TV", 170, 1},
		{previewFilmProvider, "chihiro", "MOVIE", 0, 0}, {demonSlayerProvider, "mugen-train-tv", "TV", 7, 0}, {demonSlayerProvider, "mugen-train-film", "MOVIE", 0, 0},
		{reviewedTVNumberingProvider, "classroom-2017-tv", "TV", 12, 0},
		{reviewedTVNumberingProvider, "classroom-2022-tv", "TV", 13, 0},
		{reviewedTVNumberingProvider, "classroom-2024-tv", "TV", 13, 0},
		{reviewedTVNumberingProvider, "eighty-six-original-tv", "TV", 23, 0},
		{reviewedTVNumberingProvider, "kaiju-no-8-2024-tv", "TV", 12, 0},
		{reviewedTVNumberingProvider, "kaiju-no-8-2025-tv", "TV", 11, 0},
	} {
		id := previewTitleID(tc.provider, tc.key).String()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/anime/"+id+"/details", nil))
		var d store.CatalogDetails
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &d) != nil || d.Provider != tc.provider || d.Anime.MediaType != tc.format ||
			d.Anime.EpisodeCount != tc.total || len(d.ConfirmedEpisodeDates) != tc.dates || len(d.Episodes) != 0 {
			t.Fatalf("unexpected restricted catalog result: %s (%d)", tc.key, w.Code)
		}
	}
	for i := range accounts {
		if got := snapshot(owner(db, i)); !reflect.DeepEqual(got, saved[i]) {
			t.Fatalf("retained owner %d changed during refresh", i)
		}
	}
	var effects int
	if err := admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM airing_schedule)+(SELECT count(*) FROM domain_events)+
  (SELECT count(*) FROM notifications)+(SELECT count(*) FROM release_email_jobs)`).Scan(&effects); err != nil || effects != 0 {
		t.Fatalf("refresh created release side effects: %d %v", effects, err)
	}
	// An existing partial source must also refuse, never refill by guessing.
	if _, err := admin.Exec(ctx, "DELETE FROM anime_external_ids WHERE provider=$1 AND external_id='kaiju-no-8-2025-tv'", reviewedTVNumberingProvider); err != nil {
		t.Fatal(err)
	}
	if added, err := refreshPreviewCatalog(ctx, admin, now.Add(3*time.Minute)); added != 0 || !errors.Is(err, errPreviewRefresh) {
		t.Fatalf("partial source did not refuse refresh: %d %v", added, err)
	}
	exist(reviewedTVNumberingProvider, 5)
}

func TestReviewedCatalogRefreshInstallsAllMissingPacks(t *testing.T) {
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
	now := time.Now().UTC()
	if added, err := refreshPreviewCatalog(ctx, admin, now); added != 27 || err != nil {
		t.Fatalf("expected 27 exact added records: %d %v", added, err)
	}
	if added, err := refreshPreviewCatalog(ctx, admin, now.Add(time.Second)); added != 0 || err != nil {
		t.Fatalf("refresh replay: %d %v", added, err)
	}
	kaiju := previewTitleID("offline-preview-reviewed-tv-numbering", "kaiju-no-8-2025-tv").String()
	details, found, err := db.Repository("").CatalogDetails(ctx, kaiju)
	if err != nil || !found || !details.Anime.EpisodeCountKnown || details.Anime.EpisodeCount != 11 ||
		len(details.ConfirmedEpisodeDates) != 0 || len(details.Episodes) != 0 || len(details.Genres) != 0 {
		t.Fatal("retained refresh changed the metadata-only season numbering pack")
	}
}
