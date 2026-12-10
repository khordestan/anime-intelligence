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

func TestReviewedDanmachiUpgradeRequiresExclusiveRetainedState(t *testing.T) {
	flag := previewUpgradeFlag{true, danmachiUpgrade}
	for i := range 7 {
		var choices [7]bool
		choices[i] = true
		if _, err := selectedPreviewUpgrade(choices[0], choices[1], choices[2], choices[3], choices[4], choices[5], choices[6], flag); err == nil {
			t.Fatal("DanMachi update accepted a second catalog flag")
		}
	}
	selected, err := selectedPreviewUpgrade(false, false, false, false, false, false, false, flag)
	if err != nil || selected != danmachiUpgrade {
		t.Fatal("wrong catalog upgrade selection")
	}
	if err = run(context.Background(), nil, io.Discard, "", defaultAPIPort, defaultDashboardPort, selected, npmInstall{}); err == nil ||
		err.Error() != "-add-reviewed-danmachi requires -rehearsal-state" {
		t.Fatal("DanMachi update did not reject missing retained path")
	}
}

func TestRetainedDanmachiUpgradeKeepsOwners(t *testing.T) {
	if os.Getenv("LOCAL_PREVIEW_INTEGRATION") != "1" {
		t.Skip("requires disposable PostgreSQL 17 tools")
	}
	t.Chdir("../..")
	ctx := context.Background()
	scratch := t.TempDir()
	path := filepath.Join(t.TempDir(), "rehearsal")
	start := func(existing bool) (rehearsalState, *pgx.Conn, *pgx.Conn, *postgres.DB, func()) {
		t.Helper()
		state, err := openRehearsalState(scratch, path, existing)
		if err != nil || state.fresh == existing {
			t.Fatalf("unexpected retained rehearsal: %v", err)
		}
		admin, curator, db, stop, err := startDatabase(ctx, scratch, cleanEnv(scratch, "127.0.0.1:8080"), state)
		if err != nil {
			state.close()
			t.Fatal(err)
		}
		return state, admin, curator, db, func() { db.Close(); curator.Close(ctx); admin.Close(ctx); stop(); state.close() }
	}
	state, admin, curator, db, stop := start(false)
	defer func() {
		if stop != nil {
			stop()
		}
	}()
	// Keep every offset in the past; the importer also checks wall time.
	now := time.Now().UTC().Add(-time.Minute).Truncate(time.Microsecond)
	if err := seedAcademyPreview(ctx, admin, curator, now); err != nil {
		t.Fatal("could not initialize the old-style catalog", err)
	}
	emails := [2]string{previewEmail, secondEmail}
	keys := [2]string{state.keys.First, state.keys.Second}
	signIn := func(instance *postgres.DB, i int) *postgres.Repository {
		t.Helper()
		session, err := instance.Login(ctx, emails[i], keys[i])
		if err != nil || !session.User.EmailVerified {
			t.Fatal("could not sign into synthetic rehearsal")
		}
		return instance.Repository(session.Token)
	}
	type ownerSnapshot struct {
		entry    store.Entry
		episodes postgres.EpisodeProgress
		note     postgres.TrackerNotes
		follow   postgres.Follow
	}
	read := func(repo *postgres.Repository) ownerSnapshot {
		t.Helper()
		entries, err := repo.Library(ctx)
		if err != nil || len(entries) != 1 || entries[0].AnimeID != danmachiOriginalID {
			t.Fatal("unexpected retained library")
		}
		note, ok, err := repo.TrackerNotes(ctx, entries[0].ID)
		if !ok || err != nil {
			t.Fatal("could not read retained note")
		}
		progress, ok, err := repo.EpisodeProgress(ctx, entries[0].ID)
		if !ok || err != nil {
			t.Fatal("could not read retained episodes")
		}
		follows, err := repo.Follows(ctx)
		if err != nil || len(follows) != 1 {
			t.Fatal("could not read distinct owner follow")
		}
		return ownerSnapshot{entries[0], progress, note, follows[0]}
	}
	var saved [2]ownerSnapshot
	for i, scope := range []string{"FRANCHISE", "ANIME"} {
		if err := createSyntheticAccount(ctx, db, emails[i], keys[i]); err != nil {
			t.Fatal(err)
		}
		repo := signIn(db, i)
		entry, err := repo.Add(ctx, danmachiOriginalID, "WATCHING", 0)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok, err := repo.SetEpisodeProgress(ctx, entry.ID, []int32{int32(i + 1), int32(i + 4)}); !ok || err != nil {
			t.Fatal("could not save different exact watched episodes", err)
		}
		if _, ok, err := repo.Rate(ctx, danmachiOriginalID, i+3); !ok || err != nil {
			t.Fatal("could not save owner rating", err)
		}
		note, ok, err := repo.TrackerNotes(ctx, entry.ID)
		if !ok || err != nil {
			t.Fatal("could not load new note state")
		}
		if _, ok, err := repo.SetTrackerNotes(ctx, entry.ID, []string{"synthetic first note", "synthetic second note"}[i], note.UpdatedAt); !ok || err != nil {
			t.Fatal("could not save private note", err)
		}
		if ok, err := repo.FollowScope(ctx, danmachiOriginalID, []string{"SUB", "DUB"}[i], scope); !ok || err != nil {
			t.Fatal("could not save independent follow", err)
		}
		saved[i] = read(repo)
	}
	readOriginal := func(connection *pgx.Conn) string {
		t.Helper()
		var value string
		if err := connection.QueryRow(ctx, `SELECT m.payload::text FROM catalog_metadata m
		    JOIN data_sources d ON d.id=m.source_id
		    WHERE m.anime_id=$1 AND d.provider_key='editorial-setting-s1'`, danmachiOriginalID).Scan(&value); err != nil {
			t.Fatal("could not load exact original metadata", err)
		}
		return value
	}
	originalBefore := readOriginal(admin)
	if err := state.finish(); err != nil {
		t.Fatal(err)
	}
	stop()
	stop = nil

	_, admin, _, db, closeUpgraded := start(true)
	defer closeUpgraded()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := admin.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	effectCount := func(want int) {
		t.Helper()
		var n int
		if err := admin.QueryRow(ctx, `SELECT
		    (SELECT count(*) FROM airing_schedule) + (SELECT count(*) FROM domain_events)
		    + (SELECT count(*) FROM notifications) + (SELECT count(*) FROM release_email_jobs)
		    + (SELECT count(*) FROM release_push_subscriptions) + (SELECT count(*) FROM catalog_fetch_jobs)
		    + (SELECT count(*) FROM anime_external_ids WHERE provider=$1)`, danmachiProvider).Scan(&n); err != nil || n != want {
			t.Fatalf("expected %d pack mappings and zero release work, got combined %d: %v", want, n, err)
		}
	}
	// Fail the last record after earlier new IDs and the anchor have been
	// staged. This forces actual transaction cleanup, not just input refusal.
	exec("ALTER TABLE anime ADD CONSTRAINT synthetic_block_side_story CHECK (canonical_title NOT LIKE 'Sword Oratoria:%')")
	if added, err := addPreviewDanmachi(ctx, admin, now); added || !errors.Is(err, errPreviewDanmachi) {
		t.Fatal("late side-story failure did not roll back the pack")
	}
	effectCount(0)
	var sources int
	if err := admin.QueryRow(ctx, "SELECT count(*) FROM data_sources WHERE provider_key=$1", danmachiProvider).Scan(&sources); err != nil || sources != 0 {
		t.Fatal("failed upgrade left partial source state")
	}
	exec("ALTER TABLE anime DROP CONSTRAINT synthetic_block_side_story")

	installedAt := now.Add(time.Second)
	if added, err := addPreviewDanmachi(ctx, admin, installedAt); !added || err != nil {
		t.Fatalf("exact reviewed pack did not install: %v", err)
	}
	if added, err := addPreviewDanmachi(ctx, admin, installedAt.Add(time.Second)); added || err != nil {
		t.Fatalf("exact replay was not read-only: %v", err)
	}
	effectCount(7)
	var observed time.Time
	if err := admin.QueryRow(ctx, `SELECT s.observed_at FROM catalog_sync_state s JOIN data_sources d ON d.id=s.source_id
	    WHERE d.provider_key=$1`, danmachiProvider).Scan(&observed); err != nil || !observed.Equal(installedAt) || originalBefore != readOriginal(admin) {
		t.Fatal("replay rewrote source metadata or the old season")
	}
	for i := range emails {
		if !reflect.DeepEqual(read(signIn(db, i)), saved[i]) {
			t.Fatalf("upgrade changed retained owner %d", i+1)
		}
	}
	router := httpapi.NewLocalPreviewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db, 3000)
	for _, key := range []string{"season-4", "season-6", "sword-oratoria-tv"} {
		id := previewTitleID(danmachiProvider, key).String()
		out := httptest.NewRecorder()
		router.ServeHTTP(out, httptest.NewRequest("GET", "/api/v1/anime/"+id+"/details", nil))
		var d store.CatalogDetails
		if out.Code != 200 || json.Unmarshal(out.Body.Bytes(), &d) != nil || d.Anime.ID != id ||
			d.Provider != danmachiProvider || len(d.Episodes) > 0 || len(d.ConfirmedEpisodeDates) > 0 || d.PremierePlan != nil {
			t.Fatalf("retained public catalog did not expose exact silent edition %s", key)
		}
	}
	// A partial installed pack must stay untouched, even if its missing
	// row could be reconstructed.
	exec("DELETE FROM anime_external_ids WHERE provider=$1 AND external_id='season-6'", danmachiProvider)
	if added, err := addPreviewDanmachi(ctx, admin, installedAt.Add(2*time.Second)); added || !errors.Is(err, errPreviewDanmachi) {
		t.Fatal("partial pack was silently repaired")
	}
	effectCount(6)
	t.Log("retained DanMachi: late failure rolled back; exact replay was read-only; both synthetic owners unchanged; no release or provider work")
}
