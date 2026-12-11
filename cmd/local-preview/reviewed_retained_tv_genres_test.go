package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/platform/postgres"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

func TestReviewedCatalogRefreshRetainedTVGenresRequiresDedicatedFlag(t *testing.T) {
	flag := previewUpgradeFlag{true, tvGenreUpgrade}
	got, err := selectedPreviewUpgrade(false, false, false, false, false, false, false, flag)
	if err != nil || got != tvGenreUpgrade {
		t.Fatal("the explicit genre update was not recognized")
	}
	if _, err := selectedPreviewUpgrade(false, false, false, false, true, false, false, flag); err == nil {
		t.Fatal("a genre update was combined with ordinary refresh")
	}
	if err := run(t.Context(), nil, io.Discard, "", defaultAPIPort, defaultDashboardPort, got, npmInstall{}); err == nil {
		t.Fatal("a genre update accepted no retained state")
	}
}

func TestReviewedCatalogRefreshRetainedTVGenresPreservesOwnersAndScope(t *testing.T) {
	if os.Getenv("LOCAL_PREVIEW_INTEGRATION") != "1" {
		t.Skip("set LOCAL_PREVIEW_INTEGRATION=1 with disposable PostgreSQL 17 tools")
	}
	t.Chdir("../..")
	ctx := t.Context()
	parent := t.TempDir()
	path := filepath.Join(parent, "state")
	now := time.Now().UTC().Truncate(time.Microsecond)
	start := func(requireExisting bool) (rehearsalState, *pgx.Conn, *pgx.Conn, *postgres.DB, func()) {
		t.Helper()
		s, err := openRehearsalState(parent, path, requireExisting)
		if err != nil || requireExisting == s.fresh {
			t.Fatalf("unexpected retained rehearsal state: %v", err)
		}
		admin, curator, db, stop, err := startDatabase(ctx, parent, cleanEnv(parent, "127.0.0.1:8080"), s)
		if err != nil {
			s.close()
			t.Fatal(err)
		}
		return s, admin, curator, db, func() {
			db.Close()
			curator.Close(context.Background())
			admin.Close(context.Background())
			stop()
			s.close()
		}
	}
	state, admin, curator, db, closeDB := start(false)
	defer func() { closeDB() }()
	if err := seedPreviewCatalog(ctx, admin, curator, now); err != nil {
		t.Fatal(err)
	}
	for i, email := range []string{previewEmail, secondEmail} {
		key := []string{state.keys.First, state.keys.Second}[i]
		if err := createSyntheticAccount(ctx, db, email, key); err != nil {
			t.Fatal(err)
		}
	}
	loggedIn := func(db *postgres.DB, email, key string) *postgres.Repository {
		t.Helper()
		session, err := db.Login(ctx, email, key)
		if err != nil {
			t.Fatal("could not authenticate one of the synthetic owners")
		}
		return db.Repository(session.Token)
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
			t.Fatal("synthetic owner's library changed")
		}
		note, ok, err := repo.TrackerNotes(ctx, entries[0].ID)
		if err != nil || !ok {
			t.Fatal("synthetic owner's note is missing")
		}
		follows, err := repo.Follows(ctx)
		if err != nil || len(follows) != 1 {
			t.Fatal("synthetic owner's follow changed")
		}
		return ownerSnapshot{entries[0], note, follows[0]}
	}
	details := func(db *postgres.DB, id string) store.CatalogDetails {
		t.Helper()
		d, ok, err := db.Repository("").CatalogDetails(ctx, id)
		if err != nil || !ok || d.Anime.ID != id {
			t.Fatal("could not read exact public edition")
		}
		return d
	}
	// Recreate the prior supported bundle by removing precisely the thirteen
	// new arrays from a disposable fixture, not from an actual saved catalog.
	predecessor := map[string]store.CatalogDetails{}
	for provider, group := range continuationGenreReviews {
		for key, review := range group {
			id := previewTitleID(provider, key).String()
			d := details(db, id)
			if !slices.Equal(d.Genres, review.labels) {
				t.Fatal("the current fixture lacks its expected genre review")
			}
			d.Genres = nil
			predecessor[id] = d
		}
	}
	editFixture := func(statements func(pgx.Tx) error) {
		t.Helper()
		if err := pgx.BeginFunc(ctx, admin, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, "SELECT set_config('app.catalog_metadata_projection','1',true)"); err != nil {
				return err
			}
			return statements(tx)
		}); err != nil {
			t.Fatal(err)
		}
	}
	editFixture(func(tx pgx.Tx) error {
		for id := range predecessor {
			if _, err := tx.Exec(ctx, "UPDATE catalog_base_metadata SET payload=payload-'genres' WHERE anime_id=$1", id); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, "UPDATE catalog_metadata SET payload=payload-'genres' WHERE anime_id=$1", id); err != nil {
				return err
			}
		}
		return nil
	})
	anime := previewTitleID(drStonePreviewProvider, "season-4").String()
	owners := []struct{ email, key, track string }{
		{previewEmail, state.keys.First, "SUB"},
		{secondEmail, state.keys.Second, "DUB"},
	}
	var saved [2]ownerSnapshot
	for i, owner := range owners {
		repo := loggedIn(db, owner.email, owner.key)
		entry, err := repo.Add(ctx, anime, "WATCHING", i+2)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok, err := repo.Rate(ctx, anime, i+3); err != nil || !ok {
			t.Fatal("could not set the fixture rating")
		}
		n, ok, err := repo.TrackerNotes(ctx, entry.ID)
		if err != nil || !ok {
			t.Fatal("could not read note version")
		}
		if _, ok, err := repo.SetTrackerNotes(ctx, entry.ID, owner.track+" synthetic fixture note", n.UpdatedAt); err != nil || !ok {
			t.Fatal("could not set fixture note")
		}
		if ok, err := repo.FollowScope(ctx, anime, owner.track, "FRANCHISE"); err != nil || !ok {
			t.Fatal("could not set fixture follow")
		}
		saved[i] = snapshot(repo)
	}
	if err := state.finish(); err != nil {
		t.Fatal(err)
	}
	closeDB()
	closeDB = func() {}
	_, admin, _, db, closeDB = start(true)
	bad := func(conflict bool) {
		editFixture(func(tx pgx.Tx) error {
			sql := "UPDATE catalog_metadata SET payload=payload-'unexpected' WHERE anime_id=$1"
			if conflict {
				sql = "UPDATE catalog_metadata SET payload=payload || jsonb_build_object('unexpected',true) WHERE anime_id=$1"
			}
			_, err := tx.Exec(ctx, sql, anime)
			return err
		})
	}
	bad(true) // The final pack conflicts after earlier packs have staged changes.
	if count, err := addRetainedPreviewTVGenres(ctx, admin, now.Add(time.Second)); count != 0 || !errors.Is(err, errRetainedTVGenres) {
		t.Fatal("conflicting last pack did not roll back preceding changes")
	}
	bad(false)
	for id := range predecessor {
		if len(details(db, id).Genres) != 0 {
			t.Fatal("failed upgrade left a partial genre update")
		}
	}
	if count, err := addRetainedPreviewTVGenres(ctx, admin, now.Add(time.Second)); count != 13 || err != nil {
		t.Fatalf("expected 13 reviewed updates, got %d: %v", count, err)
	}
	if count, err := addRetainedPreviewTVGenres(ctx, admin, now.Add(2*time.Second)); count != 0 || err != nil {
		t.Fatal("replaying the upgrade was not a no-op")
	}
	if count, err := refreshPreviewCatalog(ctx, admin, now.Add(3*time.Second)); count != 0 || err != nil {
		t.Fatal("normal catalog refresh did not recognize the retained enrichment")
	}
	for provider, group := range continuationGenreReviews {
		for key, review := range group {
			id := previewTitleID(provider, key).String()
			d := details(db, id)
			if !slices.Equal(d.Genres, review.labels) {
				t.Fatal("retained public catalog did not expose a reviewed label")
			}
			d.Genres = nil
			if !reflect.DeepEqual(d, predecessor[id]) {
				t.Fatal("retained upgrade changed more than genres, including date or provenance")
			}
		}
	}
	for i, owner := range owners {
		if got := snapshot(loggedIn(db, owner.email, owner.key)); !reflect.DeepEqual(got, saved[i]) {
			t.Fatal("retained upgrade changed private progress, score, note or follow scope")
		}
	}
	var work int
	if err := admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM airing_schedule)+(SELECT count(*) FROM domain_events)
	    +(SELECT count(*) FROM notifications)+(SELECT count(*) FROM release_email_jobs)+(SELECT count(*) FROM catalog_fetch_jobs)`).Scan(&work); err != nil || work != 0 {
		t.Fatal("retained upgrade generated schedule, release, delivery or provider work")
	}
	t.Log("retained 13-edition genre upgrade rolled back on a late conflict, preserved two private owners and dates, and safely replayed")
}
