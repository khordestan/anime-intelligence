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

func TestBroadcasterUpgradeRequiresOneExistingRehearsal(t *testing.T) {
	got, err := selectedPreviewUpgrade(false, false, false, false, false, false, true)
	if err != nil || got != broadcasterUpgrade {
		t.Fatalf("broadcaster upgrade selection = %q, %v", got, err)
	}
	for i := range 6 {
		flags := [7]bool{6: true}
		flags[i] = true
		if _, err := selectedPreviewUpgrade(flags[0], flags[1], flags[2], flags[3], flags[4], flags[5], flags[6]); err == nil {
			t.Fatalf("accepted both broadcaster upgrade and option %d", i)
		}
	}
	if err := run(context.Background(), nil, io.Discard, "", defaultAPIPort, defaultDashboardPort, got, npmInstall{}); err == nil {
		t.Fatal("broadcaster upgrade accepted a missing rehearsal path")
	}
}

func TestRetainedBroadcasterUpgradeIsAddOnly(t *testing.T) {
	if os.Getenv("LOCAL_PREVIEW_INTEGRATION") != "1" {
		t.Skip("requires disposable PostgreSQL 17 tools")
	}
	t.Chdir("../..")
	ctx := context.Background()
	parent := t.TempDir()
	path := filepath.Join(parent, "state")
	now := time.Now().UTC().Truncate(time.Microsecond)
	connect := func(existing bool) (rehearsalState, *pgx.Conn, *postgres.DB, func()) {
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
		return state, admin, db, func() { db.Close(); curator.Close(ctx); admin.Close(ctx); stop(); state.close() }
	}
	state, admin, db, closeOld := connect(false)
	defer func() {
		if closeOld != nil {
			closeOld()
		}
	}()
	// Load the exact initial nine-title source, not a subset of the new one.
	if err := seedNewPreviewSnapshot(ctx, admin, broadcasterSnapshot(now.Add(-time.Hour), broadcasterEditions),
		now, broadcasterName, broadcasterReview, 1); err != nil {
		t.Fatal(err)
	}
	accounts := []string{previewEmail, secondEmail}
	secrets := []string{state.keys.First, state.keys.Second}
	owner := func(db *postgres.DB, index int) *postgres.Repository {
		t.Helper()
		session, err := db.Login(ctx, accounts[index], secrets[index])
		if err != nil {
			t.Fatal("could not log in the synthetic retained owner")
		}
		return db.Repository(session.Token)
	}
	type saved struct {
		entry  store.Entry
		follow postgres.Follow
	}
	read := func(repo *postgres.Repository) saved {
		t.Helper()
		entries, err := repo.Library(ctx)
		if err != nil || len(entries) != 1 {
			t.Fatal("expected one exact retained owner entry")
		}
		follows, err := repo.Follows(ctx)
		if err != nil || len(follows) != 1 {
			t.Fatal("expected one exact retained owner follow")
		}
		return saved{entries[0], follows[0]}
	}
	original := previewTitleID(broadcasterProvider, "ippo-original-tv").String()
	var before [2]saved
	for i, email := range accounts {
		if err := createSyntheticAccount(ctx, db, email, secrets[i]); err != nil {
			t.Fatal(err)
		}
		repo := owner(db, i)
		if _, err := repo.Add(ctx, original, "WATCHING", i+2); err != nil {
			t.Fatal(err)
		}
		if _, ok, err := repo.Rate(ctx, original, i+3); err != nil || !ok {
			t.Fatal("could not save reviewed owner's synthetic rating")
		}
		if ok, err := repo.FollowScope(ctx, original, "SUB", []string{"FRANCHISE", "ANIME"}[i]); err != nil || !ok {
			t.Fatal("could not save reviewed owner's synthetic follow")
		}
		before[i] = read(repo)
	}
	if err := state.finish(); err != nil {
		t.Fatal(err)
	}
	closeOld()
	closeOld = nil
	_, admin, db, closeNew := connect(true)
	defer closeNew()
	stamp := func() (observed, originalObserved time.Time, count int) {
		t.Helper()
		err := admin.QueryRow(ctx, `SELECT s.observed_at, m.observed_at,
		    (SELECT count(*) FROM anime_external_ids WHERE provider=$1)
		  FROM data_sources d JOIN catalog_sync_state s ON s.source_id=d.id
		  JOIN catalog_metadata m ON m.source_id=d.id AND m.anime_id=$2
		  WHERE d.provider_key=$1`, broadcasterProvider, original).Scan(&observed, &originalObserved, &count)
		if err != nil {
			t.Fatal(err)
		}
		return observed, originalObserved, count
	}
	legacyStamp, originalObserved, count := stamp()
	if count != 9 {
		t.Fatalf("initial cohort = %d, want nine", count)
	}
	var lookalike string
	if err := admin.QueryRow(ctx, "INSERT INTO anime(canonical_title) VALUES('Clannad After Story') RETURNING id::text").Scan(&lookalike); err != nil {
		t.Fatal(err)
	}
	if added, err := addPreviewBroadcasterEditions(ctx, admin, now); added != 0 || !errors.Is(err, errPreviewBroadcaster) {
		t.Fatalf("lookalike did not reject whole upgrade: %d %v", added, err)
	}
	if observed, originalStamp, count := stamp(); count != 9 || !observed.Equal(legacyStamp) || !originalStamp.Equal(originalObserved) {
		t.Fatal("conflict left mutated or partial source data")
	}
	if _, err := admin.Exec(ctx, "DELETE FROM anime WHERE id=$1", lookalike); err != nil {
		t.Fatal(err)
	}
	if added, err := addPreviewBroadcasterEditions(ctx, admin, now); added != 4 || err != nil {
		t.Fatalf("compatible legacy upgrade = %d %v, want four", added, err)
	}
	currentStamp, unchanged, count := stamp()
	if count != 13 || !currentStamp.Equal(now) || !unchanged.Equal(originalObserved) {
		t.Fatal("upgrade did not keep original title metadata date")
	}
	if added, err := addPreviewBroadcasterEditions(ctx, admin, now.Add(time.Second)); added != 0 || err != nil {
		t.Fatalf("exact replay = %d %v, want zero", added, err)
	}
	if observed, originalStamp, count := stamp(); count != 13 || !observed.Equal(currentStamp) || !originalStamp.Equal(originalObserved) {
		t.Fatal("exact replay rewrote source or title observations")
	}
	for i := range accounts {
		if got := read(owner(db, i)); !reflect.DeepEqual(got, before[i]) {
			t.Fatalf("upgrade changed synthetic owner %d progress, rating or follow", i+1)
		}
	}
	var sideEffects int
	if err := admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM airing_schedule)+(SELECT count(*) FROM domain_events)
	    +(SELECT count(*) FROM notifications)+(SELECT count(*) FROM release_email_jobs)
	    +(SELECT count(*) FROM catalog_fetch_jobs)`).Scan(&sideEffects); err != nil || sideEffects != 0 {
		t.Fatal("upgrade created a release or outbound effect")
	}
}

func TestRetainedBroadcasterUpgradeInstallsMissingPack(t *testing.T) {
	if os.Getenv("LOCAL_PREVIEW_INTEGRATION") != "1" {
		t.Skip("requires disposable PostgreSQL 17 tools")
	}
	t.Chdir("../..")
	ctx := context.Background()
	temp := t.TempDir()
	state, err := openRehearsal(temp, "")
	if err != nil {
		t.Fatal(err)
	}
	defer state.close()
	admin, curator, db, stop, err := startDatabase(ctx, temp, cleanEnv(temp, "127.0.0.1:8080"), state)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	defer admin.Close(ctx)
	defer curator.Close(ctx)
	defer db.Close()
	now := time.Now().UTC()
	if added, err := addPreviewBroadcasterEditions(ctx, admin, now); err != nil || added != 13 {
		t.Fatalf("absent broadcaster pack = %d %v", added, err)
	}
	if added, err := addPreviewBroadcasterEditions(ctx, admin, now.Add(time.Second)); err != nil || added != 0 {
		t.Fatalf("exact broadcaster replay = %d %v", added, err)
	}
}
