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

func TestReviewedTitanFlagRequiresRetainedState(t *testing.T) {
	err := run(context.Background(), nil, io.Discard, "", defaultAPIPort, defaultDashboardPort, titanPreviewUpgrade, npmInstall{})
	if err == nil || err.Error() != "-add-reviewed-titan requires -rehearsal-state" {
		t.Fatalf("unexpected result: %v", err)
	}
}

func TestReviewedTitanFinalFlagRequiresRetainedState(t *testing.T) {
	if _, err := selectedPreviewUpgrade(true, false, false, false, false, true, false); err == nil {
		t.Fatal("both retained flags were accepted together")
	}
	if got, err := selectedPreviewUpgrade(false, false, false, false, false, true, false); err != nil || got != titanFinalUpgrade {
		t.Fatalf("incorrect finale upgrade selection: %q, %v", got, err)
	}
	err := run(context.Background(), nil, io.Discard, "", defaultAPIPort, defaultDashboardPort, titanFinalUpgrade, npmInstall{})
	if err == nil || err.Error() != "-add-reviewed-titan-finale requires -rehearsal-state" {
		t.Fatalf("unexpected result: %v", err)
	}
}

// Owns a new PostgreSQL 17 cluster and never reads an existing rehearsal.
func TestReviewedTitanUpgradeKeepsRetainedAccounts(t *testing.T) {
	if os.Getenv("LOCAL_PREVIEW_INTEGRATION") != "1" {
		t.Skip("set LOCAL_PREVIEW_INTEGRATION=1 with disposable PostgreSQL 17 binaries on PATH")
	}
	t.Chdir("../..")
	ctx := context.Background()
	parent, scratch := t.TempDir(), t.TempDir()
	path := filepath.Join(parent, "rehearsal")
	start := func(state rehearsalState) (*pgx.Conn, *postgres.DB, func()) {
		t.Helper()
		admin, curator, db, stop, err := startDatabase(ctx, scratch, cleanEnv(scratch, "127.0.0.1:8080"), state)
		if err != nil {
			t.Fatal(err)
		}
		return admin, db, func() {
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
	admin, db, closeOld := start(state)
	t.Cleanup(func() {
		if closeOld != nil {
			closeOld()
		}
	})
	if err := createSyntheticAccount(ctx, db, previewEmail, state.keys.First); err != nil {
		t.Fatal(err)
	}
	if err := createSyntheticAccount(ctx, db, secondEmail, state.keys.Second); err != nil {
		t.Fatal(err)
	}
	if err := state.finish(); err != nil {
		t.Fatal(err)
	}

	signedIn := func(d *postgres.DB, i int) *postgres.Repository {
		t.Helper()
		email, password := previewEmail, state.keys.First
		if i == 1 {
			email, password = secondEmail, state.keys.Second
		}
		session, err := d.Login(ctx, email, password)
		if err != nil || !session.User.EmailVerified {
			t.Fatalf("fixture account %d failed verified login", i+1)
		}
		return d.Repository(session.Token)
	}
	type ownerState struct {
		entries []store.Entry
		follows []postgres.Follow
	}
	read := func(repo *postgres.Repository) ownerState {
		t.Helper()
		entries, err := repo.Library(ctx)
		if err != nil {
			t.Fatal("could not read fixture library")
		}
		follows, err := repo.Follows(ctx)
		if err != nil {
			t.Fatal("could not read fixture follows")
		}
		return ownerState{entries, follows}
	}
	var saved [2]ownerState
	for i, track := range []string{"SUB", "DUB"} {
		repo := signedIn(db, i)
		if _, err := repo.Add(ctx, titanOriginalID, "WATCHING", i+3); err != nil {
			t.Fatal("could not set fixture progress")
		}
		if _, ok, err := repo.Rate(ctx, titanOriginalID, i+4); err != nil || !ok {
			t.Fatal("could not set fixture series rating")
		}
		if ok, err := repo.FollowScope(ctx, titanOriginalID, track, "ANIME"); err != nil || !ok {
			t.Fatal("could not set fixture follow")
		}
		saved[i] = read(repo)
	}
	closeOld()
	closeOld = nil
	retained, err := openRehearsal(scratch, path)
	if err != nil || retained.fresh {
		t.Fatalf("could not reopen retained rehearsal: %v", err)
	}
	admin, db, closeNew := start(retained)
	defer closeNew()

	now := time.Now().UTC().Truncate(time.Microsecond)
	exec := func(sql string) {
		t.Helper()
		if _, err := admin.Exec(ctx, sql); err != nil {
			t.Fatal("could not prepare disposable regression")
		}
	}
	count := func(sql string, want int) {
		t.Helper()
		var value int
		if err := admin.QueryRow(ctx, sql).Scan(&value); err != nil || value != want {
			t.Fatalf("expected count %d, got %d: %v", want, value, err)
		}
	}
	refuses := func() {
		t.Helper()
		if added, err := seedTitanSeasons(ctx, admin, now); added || !errors.Is(err, errTitan) {
			t.Fatal("unsafe or failed catalog setup was not refused")
		}
		count("SELECT count(*) FROM data_sources WHERE provider_key='offline-preview-titan'", 0)
		count("SELECT count(*) FROM anime_external_ids WHERE provider='offline-preview-titan'", 0)
	}
	if added, err := seedTitanFinalSeasons(ctx, admin, now); added || !errors.Is(err, errTitanFinal) {
		t.Fatal("finale pack accepted a missing original-season anchor")
	}
	count("SELECT count(*) FROM data_sources WHERE provider_key='offline-preview-titan-final'", 0)
	// A lookalike without reviewed identity is never silently adopted.
	exec("INSERT INTO anime(canonical_title) VALUES ('Attack on Titan Season 2')")
	refuses()
	exec("DELETE FROM anime WHERE canonical_title='Attack on Titan Season 2'")
	// Force a database failure after entering import; initial provider setup
	// and earlier writes must roll back, and the same request can be retried.
	exec("ALTER TABLE anime ADD CONSTRAINT synthetic_block_titan_season CHECK (canonical_title <> 'Attack on Titan Season 3')")
	refuses()
	count("SELECT count(*) FROM anime WHERE canonical_title IN ('Attack on Titan Season 2','Attack on Titan Season 3')", 0)
	exec("ALTER TABLE anime DROP CONSTRAINT synthetic_block_titan_season")
	if added, err := seedTitanSeasons(ctx, admin, now); err != nil || !added {
		t.Fatalf("could not add the reviewed bundle: %v", err)
	}
	if added, err := seedTitanSeasons(ctx, admin, now.Add(time.Second)); err != nil || added {
		t.Fatalf("reviewed bundle replay did not become a read-only no-op: %v", err)
	}
	count("SELECT count(*) FROM anime_external_ids WHERE provider='offline-preview-titan'", 3)
	count("SELECT count(*) FROM anime_relations WHERE source_id=(SELECT id FROM data_sources WHERE provider_key='offline-preview-titan')", 2)
	count("SELECT count(*) FROM catalog_base_metadata WHERE source_id=(SELECT id FROM data_sources WHERE provider_key='offline-preview-titan')", 3)
	var appliedAt time.Time
	err = admin.QueryRow(ctx, `SELECT s.observed_at FROM catalog_sync_state s JOIN data_sources d
		ON d.id=s.source_id WHERE d.provider_key='offline-preview-titan'`).Scan(&appliedAt)
	if err != nil || !appliedAt.Equal(now) {
		t.Fatal("the replay changed the recorded catalog observation")
	}

	finalRefuses := func() {
		t.Helper()
		if added, err := seedTitanFinalSeasons(ctx, admin, now); added || !errors.Is(err, errTitanFinal) {
			t.Fatal("conflicting finale pack was not refused")
		}
		count("SELECT count(*) FROM data_sources WHERE provider_key='offline-preview-titan-final'", 0)
		count("SELECT count(*) FROM anime_external_ids WHERE provider='offline-preview-titan-final'", 0)
	}
	exec("INSERT INTO anime(canonical_title) VALUES ('Attack on Titan Season 4 Part 2')")
	finalRefuses()
	exec("DELETE FROM anime WHERE canonical_title='Attack on Titan Season 4 Part 2'")
	exec("ALTER TABLE anime ADD CONSTRAINT synthetic_block_titan_final CHECK (canonical_title <> 'Attack on Titan: The Last Attack')")
	finalRefuses()
	count("SELECT count(*) FROM anime WHERE canonical_title='Attack on Titan The Final Season Part 1'", 0)
	exec("ALTER TABLE anime DROP CONSTRAINT synthetic_block_titan_final")
	if added, err := seedTitanFinalSeasons(ctx, admin, now); err != nil || !added {
		t.Fatalf("could not add the reviewed finale bundle: %v", err)
	}
	if added, err := seedTitanFinalSeasons(ctx, admin, now.Add(time.Second)); err != nil || added {
		t.Fatalf("reviewed finale replay did not become a read-only no-op: %v", err)
	}
	count("SELECT count(*) FROM anime_external_ids WHERE provider='offline-preview-titan-final'", 5)
	count("SELECT count(*) FROM anime_relations WHERE source_id=(SELECT id FROM data_sources WHERE provider_key='offline-preview-titan-final')", 5)
	count("SELECT count(*) FROM catalog_base_metadata WHERE source_id=(SELECT id FROM data_sources WHERE provider_key='offline-preview-titan-final')", 4)
	err = admin.QueryRow(ctx, `SELECT s.observed_at FROM catalog_sync_state s JOIN data_sources d
		ON d.id=s.source_id WHERE d.provider_key='offline-preview-titan-final'`).Scan(&appliedAt)
	if err != nil || !appliedAt.Equal(now) {
		t.Fatal("the finale replay rewrote the catalog")
	}

	count("SELECT count(*) FROM airing_schedule", 0)
	count("SELECT count(*) FROM domain_events", 0)
	count("SELECT count(*) FROM notifications", 0)
	count("SELECT count(*) FROM release_email_jobs", 0)
	for i, want := range saved {
		got := read(signedIn(db, i))
		// The catalog now identifies Season 1, so the derived UI permission
		// to give a separate season rating is expected to become available.
		if len(want.entries) != 1 || want.entries[0].SeasonRatingAvailable {
			t.Fatalf("unexpected owner %d starter catalog projection", i+1)
		}
		want.entries[0].SeasonRatingAvailable = true
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("owner %d's library or follows changed", i+1)
		}
	}
}
