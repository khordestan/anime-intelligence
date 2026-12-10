package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/platform/catalogsync"
	"github.com/khordestan/anime-intelligence/internal/platform/postgres"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

func TestFreshPreviewEdgerunnersHistoricalBatchesStaySilent(t *testing.T) {
	if os.Getenv("LOCAL_PREVIEW_INTEGRATION") != "1" {
		t.Skip("requires disposable PostgreSQL 17 tools")
	}
	t.Chdir("../..")
	ctx, root := context.Background(), t.TempDir()
	state, err := openRehearsal(root, "")
	if err != nil {
		t.Fatal(err)
	}
	defer state.close()
	admin, curator, db, stop, err := startDatabase(ctx, root, cleanEnv(root, "127.0.0.1:8080"), state)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	defer admin.Close(ctx)
	defer curator.Close(ctx)
	defer db.Close()

	now := time.Now().UTC().Truncate(time.Microsecond)
	batch := reviewedEdgerunnersBatch(now)
	baseline := batch.snapshot
	baseline.ObservedAt = now.Add(-time.Minute)
	baseline.Titles = slices.Clone(baseline.Titles)
	for i := range baseline.Titles {
		baseline.Titles[i].ConfirmedEpisodeDates = nil
	}
	if err := seedNewPreviewSnapshot(ctx, admin, baseline, now, batch.name, batch.review, 0); err != nil {
		t.Fatal(err)
	}

	router := httpapi.NewLocalPreviewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db, 3000)
	call := func(method, path, token string, input, out any) {
		t.Helper()
		raw, err := json.Marshal(input)
		if err != nil {
			t.Fatal("could not encode fixture")
		}
		req := httptest.NewRequest(method, "/api/v1"+path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), out) != nil {
			t.Fatalf("unexpected status for %s: %d", path, w.Code)
		}
	}

	original := previewTitleID(edgerunnersPreviewProvider, "original-2022").String()
	followup := previewTitleID(edgerunnersPreviewProvider, "followup-2026").String()
	type owner struct {
		token   string
		repo    *postgres.Repository
		saved   []store.Entry
		follows []postgres.Follow
	}
	var viewers [2]owner
	for i, email := range []string{previewEmail, secondEmail} {
		pass := []string{state.keys.First, state.keys.Second}[i]
		if err := createSyntheticAccount(ctx, db, email, pass); err != nil {
			t.Fatal(err)
		}
		session, err := db.Login(ctx, email, pass)
		if err != nil {
			t.Fatal("synthetic login refused")
		}
		repo := db.Repository(session.Token)
		if _, err := repo.Add(ctx, original, "COMPLETED", 10); err != nil {
			t.Fatal(err)
		}
		if ok, err := repo.FollowScope(ctx, original, "SUB", []string{"FRANCHISE", "ANIME"}[i]); err != nil || !ok {
			t.Fatal("synthetic follow refused")
		}
		saved, err := repo.Library(ctx)
		if err != nil || len(saved) != 1 {
			t.Fatal("synthetic progress is missing")
		}
		follows, err := repo.Follows(ctx)
		if err != nil || len(follows) != 1 {
			t.Fatal("synthetic follow is missing")
		}
		viewers[i] = owner{session.Token, repo, saved, follows}
	}
	for i := 0; i < 2; i++ {
		record := batch.snapshot
		record.ObservedAt = now.Add(time.Duration(i) * time.Microsecond)
		out, err := catalogsync.Import(ctx, admin, record, record.ObservedAt)
		if err != nil || out.ConfirmedEpisodeDateRows != 20 || out.ReleaseEvents != 0 ||
			out.ScheduleRevisions != 0 || out.SeasonAnnouncements != 0 {
			t.Fatalf("historical batch generated timed activity: %+v %v", out, err)
		}
	}

	var results struct{ Items []store.Anime }
	call("GET", "/anime?mediaType=ONA&genre=Sci-Fi&q=Cyberpunk", "", nil, &results)
	if len(results.Items) != 2 || !slices.ContainsFunc(results.Items, func(a store.Anime) bool { return a.ID == original }) ||
		!slices.ContainsFunc(results.Items, func(a store.Anime) bool { return a.ID == followup }) {
		t.Fatal("the Sci-Fi online-series filter did not surface exactly both installments")
	}
	for i, want := range []struct {
		id, title, day, source string
		year                   int
	}{
		{original, "Cyberpunk: Edgerunners", "2022-09-13", edgerunnersOriginalDaySource, 2022},
		{followup, "Cyberpunk: Edgerunners 2", "2026-10-20", edgerunnersFollowupDaySource, 2026},
	} {
		var d store.CatalogDetails
		call("GET", "/anime/"+want.id+"/details", "", nil, &d)
		if d.Provider != edgerunnersPreviewProvider || d.Anime.ID != want.id || d.Anime.Title != want.title ||
			d.Anime.MediaType != "ONA" || d.Anime.Status != "FINISHED" || d.Anime.ReleaseYear != want.year ||
			!d.Anime.EpisodeCountKnown || d.Anime.EpisodeCount != 10 || !slices.Equal(d.Genres, []string{"Action", "Sci-Fi"}) ||
			d.SeasonNumber != 0 || d.PartNumber != 0 || len(d.Episodes) != 0 || d.PremierePlan != nil || len(d.ConfirmedEpisodeDates) != 10 {
			t.Fatalf("unexpected metadata or delivery scope for %s", want.title)
		}
		if i == 1 && (len(d.Relations) != 1 || d.Relations[0].Type != "PREQUEL" || d.Relations[0].AnimeID != original) {
			t.Fatal("follow-up lacks exact earlier edition, or was mislabeled as an alternate")
		}
		for j, date := range d.ConfirmedEpisodeDates {
			if date.Number != j+1 || date.Date != want.day || date.Reference != want.source {
				t.Fatalf("wrong historical batch or citation for %d episode %d", i+1, j+1)
			}
		}
		var analysis struct {
			Items []struct {
				Evidence []struct {
					ConfirmedEpisodeDates []store.CatalogConfirmedEpisodeDate
					EpisodeFacts          []json.RawMessage
				}
			}
		}
		call("POST", "/analysis/catalog", "", map[string]any{
			"animeIds": []string{want.id}, "topics": []string{"confirmedReleases"},
			"releaseScope": map[string]any{"episodeNumber": 10, "track": "SUB"},
		}, &analysis)
		if len(analysis.Items) != 1 || len(analysis.Items[0].Evidence) != 1 ||
			len(analysis.Items[0].Evidence[0].ConfirmedEpisodeDates)+len(analysis.Items[0].Evidence[0].EpisodeFacts) != 0 {
			t.Fatal("ABSTAIN: historical date alone must not confirm a subtitled release")
		}
	}
	for _, viewer := range viewers {
		history, err := viewer.repo.Library(ctx)
		if err != nil || !reflect.DeepEqual(history, viewer.saved) {
			t.Fatal("historical revision changed synthetic watched progress")
		}
		follows, err := viewer.repo.Follows(ctx)
		if err != nil || !reflect.DeepEqual(follows, viewer.follows) {
			t.Fatal("historical revision changed a follow")
		}
		var inbox struct{ Items []postgres.Notification }
		call("GET", "/notifications", viewer.token, nil, &inbox)
		if len(inbox.Items) != 0 {
			t.Fatal("historical batch notified a viewer")
		}
	}
	var writes int
	if err := admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM airing_schedule)+(SELECT count(*) FROM domain_events)
	    +(SELECT count(*) FROM notifications)+(SELECT count(*) FROM release_email_jobs)+(SELECT count(*) FROM catalog_fetch_jobs)`).Scan(&writes); err != nil || writes != 0 {
		t.Fatalf("historical-only preview added operational work: %d %v", writes, err)
	}
	// The production-shaped pack remains exact after the date-only update.
	if err := seedReviewedEdgerunners(ctx, admin, now.Add(time.Second)); err != nil {
		t.Fatal("the complete historical pack must be recognized without rewrite", err)
	}
	t.Log("both Edgerunners editions: 20 cited historical days; no alert for either existing follow; no timed release or SUB inference")
}

// Verify the data shape without needing an installed PostgreSQL toolchain.
func TestReviewedEdgerunnersSnapshotHasOnlyHistoricalDays(t *testing.T) {
	now := time.Now().UTC()
	batch := reviewedEdgerunnersBatch(now)
	if batch.dates != 20 || batch.snapshot.Validate(now) != nil || len(batch.snapshot.Titles) != 2 {
		t.Fatal("invalid reviewed Edgerunners pack")
	}
	for _, trow := range batch.snapshot.Titles {
		if len(trow.Episodes) != 0 || trow.PremierePlan != nil || trow.SeasonNumber != 0 ||
			trow.EpisodeCount == nil || *trow.EpisodeCount != 10 || len(trow.ConfirmedEpisodeDates) != 10 {
			t.Fatal("only historical batch dates for exact unnumbered originals are supported")
		}
	}
}
