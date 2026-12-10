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

func TestReviewedContinuationFlagRequiresExclusiveRetainedUpdate(t *testing.T) {
	if _, err := selectedPreviewUpgrade(true, true, false, false, false, false, false); err == nil {
		t.Fatal("two explicit update flags were accepted")
	}
	entry, err := selectedPreviewUpgrade(false, true, false, false, false, false, false)
	if err != nil || entry != continuationUpgrade {
		t.Fatal("wrong continuation upgrade")
	}
	err = run(context.Background(), nil, io.Discard, "", defaultAPIPort, defaultDashboardPort, entry, npmInstall{})
	if err == nil || err.Error() != "-add-reviewed-continuations requires -rehearsal-state" {
		t.Fatalf("unexpected result: %v", err)
	}
}

// Owns a new synthetic database and preserves two exact owners across
// restart. It doesn't inspect any preexisting preview data.
func TestReviewedContinuationUpgradeKeepsOwnersAndIsAddOnly(t *testing.T) {
	if os.Getenv("LOCAL_PREVIEW_INTEGRATION") != "1" {
		t.Skip("set LOCAL_PREVIEW_INTEGRATION=1 with disposable PostgreSQL 17 binaries on PATH")
	}
	t.Chdir("../..")
	ctx := context.Background()
	parent, scratch := t.TempDir(), t.TempDir()
	path := filepath.Join(parent, "rehearsal")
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
	if err := seedPreviewProgression(ctx, admin, curator, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	emails := [2]string{previewEmail, secondEmail}
	keys := [2]string{state.keys.First, state.keys.Second}
	for i := range emails {
		if err := createSyntheticAccount(ctx, db, emails[i], keys[i]); err != nil {
			t.Fatal(err)
		}
	}
	if err := state.finish(); err != nil {
		t.Fatal(err)
	}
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
			t.Fatal("wrong library or unexpected extra entry")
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
	original := previewProgression[0].id
	var saved [2]ownerState
	for i, scope := range []string{"FRANCHISE", "ANIME"} {
		repo := signIn(db, i)
		entry, err := repo.Add(ctx, original, "WATCHING", 0)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok, err := repo.SetEpisodeProgress(ctx, entry.ID, []int32{int32(i + 1), int32(i + 4)}); err != nil || !ok {
			t.Fatal("could not set exact episode progress")
		}
		if _, ok, err := repo.Rate(ctx, original, i+3); err != nil || !ok {
			t.Fatal("could not set series rating")
		}
		notes, ok, err := repo.TrackerNotes(ctx, entry.ID)
		if err != nil || !ok {
			t.Fatal("could not read initial note version")
		}
		if _, ok, err := repo.SetTrackerNotes(ctx, entry.ID, []string{"synthetic first owner note", "synthetic second owner note"}[i], notes.UpdatedAt); err != nil || !ok {
			t.Fatal("could not save isolated notes")
		}
		if ok, err := repo.FollowScope(ctx, original, []string{"SUB", "DUB"}[i], scope); err != nil || !ok {
			t.Fatal("could not set isolated follow")
		}
		saved[i] = read(repo, entry.ID)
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
		var value int
		if err := admin.QueryRow(ctx, q, args...).Scan(&value); err != nil || value != want {
			t.Fatalf("expected count %d, got %d: %v", want, value, err)
		}
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	// Fail the last insert after earlier records/anchors were prepared. The
	// same rehearsal must remain intact and be eligible for a later retry.
	exec("ALTER TABLE anime ADD CONSTRAINT synthetic_block_last_continuation CHECK (canonical_title <> 'One-Punch Man Season 2')")
	if added, err := addProgressionContinuations(ctx, admin, now); added || !errors.Is(err, errPreviewContinuations) {
		t.Fatalf("unexpected failed-batch result: %v %v", added, err)
	}
	count("SELECT count(*) FROM data_sources WHERE provider_key=$1", 0, progressionContinuationsProvider)
	count("SELECT count(*) FROM anime_external_ids WHERE provider=$1", 0, progressionContinuationsProvider)
	count("SELECT count(*) FROM anime WHERE canonical_title LIKE 'Solo Leveling Season 2%'", 0)
	exec("ALTER TABLE anime DROP CONSTRAINT synthetic_block_last_continuation")
	if added, err := addProgressionContinuations(ctx, admin, now); !added || err != nil {
		t.Fatalf("continuation upgrade did not commit: %v %v", added, err)
	}
	if added, err := addProgressionContinuations(ctx, admin, now.Add(time.Second)); added || err != nil {
		t.Fatalf("committed bundle should be acknowledged without changes: %v %v", added, err)
	}
	count(`SELECT count(*) FROM catalog_sync_state s JOIN data_sources d ON d.id=s.source_id
		WHERE d.provider_key=$1 AND s.observed_at=$2`, 1, progressionContinuationsProvider, now)
	for i, owner := range saved {
		r := signIn(db, i)
		if got := read(r, owner.entry.ID); !reflect.DeepEqual(got, owner) {
			t.Fatalf("existing tracker, note, episode selection, rating or follow changed for owner %d", i+1)
		}
		if _, found, err := r.TrackerNotes(ctx, saved[1-i].entry.ID); found || err != nil {
			t.Fatalf("foreign owner note is not isolated: found=%v err=%v", found, err)
		}
	}
	count(`SELECT (SELECT count(*) FROM airing_schedule)+(SELECT count(*) FROM domain_events)+
		(SELECT count(*) FROM notifications)+(SELECT count(*) FROM release_email_jobs)`, 0)
	// An existing provider key is not enough to bless changed content.
	exec(`DELETE FROM anime_relations WHERE source_anime_id=$1 AND relation_type='PREQUEL'`,
		previewTitleID(progressionContinuationsProvider, "solo-leveling-s2"))
	if added, err := addProgressionContinuations(ctx, admin, now.Add(2*time.Second)); added || !errors.Is(err, errPreviewContinuations) {
		t.Fatalf("partial bundle was wrongly acknowledged or repaired: %v %v", added, err)
	}
	count(`SELECT count(*) FROM anime_relations r JOIN data_sources d ON d.id=r.source_id WHERE d.provider_key=$1`,
		5, progressionContinuationsProvider)
}
