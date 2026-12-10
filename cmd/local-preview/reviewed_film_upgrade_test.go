package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/platform/postgres"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

func TestReviewedFilmFlagRequiresExclusiveRetainedUpdate(t *testing.T) {
	for _, combo := range [][2]bool{{true, false}, {false, true}, {true, true}} {
		if _, err := selectedPreviewUpgrade(combo[0], combo[1], true, false, false, false, false); err == nil {
			t.Fatal("two explicit updates were accepted")
		}
	}
	upgrade, err := selectedPreviewUpgrade(false, false, true, false, false, false, false)
	if err != nil || upgrade != filmPreviewUpgrade {
		t.Fatalf("wrong film upgrade: %q %v", upgrade, err)
	}
	err = run(context.Background(), nil, io.Discard, "", defaultAPIPort, defaultDashboardPort, upgrade, npmInstall{})
	if err == nil || err.Error() != "-add-reviewed-films requires -rehearsal-state" {
		t.Fatalf("unexpected result: %v", err)
	}
}

func TestReviewedFilmUpgradeKeepsOwnersAndIsAddOnly(t *testing.T) {
	if os.Getenv("LOCAL_PREVIEW_INTEGRATION") != "1" {
		t.Skip("set LOCAL_PREVIEW_INTEGRATION=1 with disposable PostgreSQL 17 tools")
	}
	t.Chdir("../..")
	ctx := context.Background()
	scratch := t.TempDir()
	path := filepath.Join(t.TempDir(), "rehearsal")
	start := func(state rehearsalState) (*pgx.Conn, *pgx.Conn, *postgres.DB, func()) {
		t.Helper()
		admin, curator, db, stop, err := startDatabase(ctx, scratch, cleanEnv(scratch, "127.0.0.1:8080"), state)
		if err != nil {
			t.Fatal(err)
		}
		return admin, curator, db, func() {
			db.Close()
			_ = curator.Close(ctx)
			_ = admin.Close(ctx)
			stop()
			state.close()
		}
	}
	state, err := openRehearsal(scratch, path)
	if err != nil {
		t.Fatal(err)
	}
	admin, curator, db, closeOld := start(state)
	t.Cleanup(func() {
		if closeOld != nil {
			closeOld()
		}
	})
	now := time.Now().UTC().Truncate(time.Microsecond)
	if err := seedPreviewProgression(ctx, admin, curator, now); err != nil {
		t.Fatal(err)
	}
	emails := [2]string{previewEmail, secondEmail}
	keys := [2]string{state.keys.First, state.keys.Second}
	signIn := func(instance *postgres.DB, i int) *postgres.Repository {
		t.Helper()
		login, err := instance.Login(ctx, emails[i], keys[i])
		if err != nil || !login.User.EmailVerified {
			t.Fatalf("fixture account %d failed verified login", i+1)
		}
		return instance.Repository(login.Token)
	}
	type ownerState struct {
		entry   store.Entry
		proof   postgres.TrackerNotes
		episode postgres.EpisodeProgress
		follow  postgres.Follow
	}
	read := func(repo *postgres.Repository, id string) ownerState {
		t.Helper()
		lib, err := repo.Library(ctx)
		if err != nil || len(lib) != 1 || lib[0].ID != id {
			t.Fatal("unexpected library entry")
		}
		note, ok, err := repo.TrackerNotes(ctx, id)
		if err != nil || !ok {
			t.Fatal("could not read fixture notes")
		}
		progress, ok, err := repo.EpisodeProgress(ctx, id)
		if err != nil || !ok {
			t.Fatal("could not read fixture episodes")
		}
		follows, err := repo.Follows(ctx)
		if err != nil || len(follows) != 1 {
			t.Fatal("could not read fixture follow")
		}
		return ownerState{lib[0], note, progress, follows[0]}
	}
	var saved [2]ownerState
	for i, scope := range []string{"FRANCHISE", "ANIME"} {
		if err := createSyntheticAccount(ctx, db, emails[i], keys[i]); err != nil {
			t.Fatal(err)
		}
		r := signIn(db, i)
		original := previewProgression[i].id
		entry, err := r.Add(ctx, original, "WATCHING", 0)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok, err := r.SetEpisodeProgress(ctx, entry.ID, []int32{int32(i + 1), int32(i + 4)}); err != nil || !ok {
			t.Fatal("could not set exact episode progress")
		}
		if _, ok, err := r.Rate(ctx, original, i+3); err != nil || !ok {
			t.Fatal("could not set series rating")
		}
		notes, ok, err := r.TrackerNotes(ctx, entry.ID)
		if err != nil || !ok {
			t.Fatal("could not read initial note version")
		}
		if _, ok, err := r.SetTrackerNotes(ctx, entry.ID, []string{"synthetic first owner note", "synthetic second owner note"}[i], notes.UpdatedAt); err != nil || !ok {
			t.Fatal("could not save isolated notes")
		}
		if ok, err := r.FollowScope(ctx, original, []string{"SUB", "DUB"}[i], scope); err != nil || !ok {
			t.Fatal("could not set isolated follow")
		}
		saved[i] = read(r, entry.ID)
	}
	if err := state.finish(); err != nil {
		t.Fatal(err)
	}
	closeOld()
	closeOld = nil
	retained, err := openRehearsal(scratch, path)
	if err != nil || retained.fresh {
		t.Fatalf("could not reopen retained rehearsal: %v", err)
	}
	admin, _, db, closeNew := start(retained)
	defer closeNew()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := admin.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	count := func(q string, want int, args ...any) {
		t.Helper()
		var n int
		if err := admin.QueryRow(ctx, q, args...).Scan(&n); err != nil || n != want {
			t.Fatalf("expected count %d, got %d: %v", want, n, err)
		}
	}
	expectRefusal := func() {
		t.Helper()
		if added, err := addPreviewFilms(ctx, admin, now); added || !errors.Is(err, errPreviewFilms) {
			t.Fatalf("expected no changes and a refusal, got %v %v", added, err)
		}
	}
	absent := func() {
		t.Helper()
		count("SELECT count(*) FROM data_sources WHERE provider_key=$1", 0, previewFilmProvider)
		count("SELECT count(*) FROM anime_external_ids WHERE provider=$1", 0, previewFilmProvider)
		count("SELECT count(*) FROM anime WHERE canonical_title='Castle in the Sky'", 0)
	}
	// The conflicting record uses only an alternate English title and a
	// different ID. Do not adopt it or silently create a second result.
	exec("INSERT INTO anime(canonical_title) VALUES('Ponyo on the Cliff by the Sea')")
	expectRefusal()
	absent()
	count("SELECT count(*) FROM anime WHERE canonical_title='Ponyo on the Cliff by the Sea'", 1)
	exec("DELETE FROM anime WHERE canonical_title='Ponyo on the Cliff by the Sea'")
	// Fail the last insert after earlier records and mappings were written.
	exec("ALTER TABLE anime ADD CONSTRAINT synthetic_block_last_film CHECK (canonical_title <> 'The Boy and the Heron')")
	expectRefusal()
	absent()
	exec("ALTER TABLE anime DROP CONSTRAINT synthetic_block_last_film")
	if added, err := addPreviewFilms(ctx, admin, now); !added || err != nil {
		t.Fatalf("film upgrade did not commit: %v %v", added, err)
	}
	if added, err := addPreviewFilms(ctx, admin, now.Add(time.Second)); added || err != nil {
		t.Fatalf("committed films should be acknowledged without changes: %v %v", added, err)
	}
	count("SELECT count(*) FROM anime_external_ids WHERE provider=$1", 10, previewFilmProvider)
	count(`SELECT count(*) FROM catalog_sync_state s JOIN data_sources d ON d.id=s.source_id
		WHERE d.provider_key=$1 AND s.observed_at=$2`, 1, previewFilmProvider, now)
	for i, owner := range saved {
		r := signIn(db, i)
		if got := read(r, owner.entry.ID); !reflect.DeepEqual(got, owner) {
			t.Fatalf("existing tracker, note, episode selection, rating or follow changed for owner %d", i+1)
		}
		if _, found, err := r.TrackerNotes(ctx, saved[1-i].entry.ID); found || err != nil {
			t.Fatal("foreign owner note is not isolated")
		}
	}
	count(`SELECT (SELECT count(*) FROM airing_schedule)+(SELECT count(*) FROM domain_events)+
		(SELECT count(*) FROM notifications)+(SELECT count(*) FROM release_email_jobs)`, 0)
	// A partial cohort is not repaired or overwritten on retry.
	exec("DELETE FROM anime_external_ids WHERE provider=$1 AND external_id='ponyo'", previewFilmProvider)
	expectRefusal()
	count("SELECT count(*) FROM anime_external_ids WHERE provider=$1", 9, previewFilmProvider)
}
