package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

func TestReviewedProgressionFixtureRejectsWiderScope(t *testing.T) {
	t.Chdir("../..")
	catalog, err := os.ReadFile(progressionFixture + "catalog.json")
	if err != nil {
		t.Fatal(err)
	}
	observations, err := os.ReadFile(progressionFixture + "features.json")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 9, 6, 0, 0, 0, time.UTC)
	decode := func(catalog, observations []byte) error {
		_, _, err := reviewedProgression(bytes.NewReader(catalog), bytes.NewReader(observations), now)
		return err
	}
	if err := decode(catalog, observations); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		c, o []byte
	}{
		{"wrong season", bytes.Replace(catalog, []byte(`"seasonNumber": 1`), []byte(`"seasonNumber": 2`), 1), observations},
		{"added release", bytes.Replace(catalog, []byte(`"mediaType": "TV",`), []byte(`"mediaType":"TV","episodes":[{"number":1,"track":"SUB","releasedAt":"2026-12-08T00:00:00Z"}],`), 1), observations},
		{"unreviewed style", catalog, bytes.Replace(observations, []byte("protagonist.overpowered"), []byte("power.leveling_system"), 1)},
		{"other publisher", catalog, bytes.Replace(observations, []byte("www.viz.com"), []byte("example.test"), 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := decode(tc.c, tc.o); err == nil {
				t.Fatal("accepted review outside exact scope")
			}
		})
	}
}

func TestFreshPreviewReviewedProgressionBrowserAPI(t *testing.T) {
	if os.Getenv("LOCAL_PREVIEW_INTEGRATION") != "1" {
		t.Skip("set LOCAL_PREVIEW_INTEGRATION=1 with disposable PostgreSQL 17 binaries on PATH")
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
	// Simulate a conflicting preexisting canonical identity on the clean
	// setup path. It must not be co-opted or partially import a bundle.
	const conflictID = "7e46f426-a885-402f-ae97-b81ba5b46779"
	if _, err := admin.Exec(ctx, `INSERT INTO anime(id,canonical_title) VALUES($1,'One Punch-Man')`, conflictID); err != nil {
		t.Fatal(err)
	}
	if err := seedPreviewProgression(ctx, admin, curator, now); err == nil {
		t.Fatal("accepted a lookalike starter")
	}
	var count int
	if err := admin.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM data_sources WHERE provider_key=$1)+
		(SELECT count(*) FROM anime_external_ids WHERE provider=$1)`, progressionProvider).Scan(&count); err != nil || count != 0 {
		t.Fatalf("conflicting bundle left partial authority: %d %v", count, err)
	}
	if _, err := admin.Exec(ctx, "DELETE FROM anime WHERE id=$1", conflictID); err != nil {
		t.Fatal(err)
	}
	if err := seedPreviewCatalog(ctx, admin, curator, now); err != nil {
		t.Fatal(err)
	}

	h := httpapi.NewLocalPreviewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db, 3000)
	for _, e := range previewProgression {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/anime/"+e.id+"/details", nil))
		var d store.CatalogDetails
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &d) != nil || d.Anime.ID != e.id || d.Anime.Title != e.name || d.Anime.EpisodeCount != e.total || !d.Anime.EpisodeCountKnown ||
			d.Anime.Status != "FINISHED" || d.SeasonNumber != 1 || d.Provider != progressionProvider || len(d.Episodes) != 0 {
			t.Fatalf("wrong reviewed details: %d %s", w.Code, w.Body)
		}
		var keys []string
		for _, f := range d.CuratedFeatures {
			keys = append(keys, f.Key)
		}
		slices.Sort(keys)
		want := slices.Clone(e.styles)
		slices.Sort(want)
		if !slices.Equal(keys, want) {
			t.Fatalf("%s styles: %v, want %v", e.name, keys, want)
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/api/v1/analysis/catalog", strings.NewReader(
		`{"question":"لول‌آپش خارج از بازیه یا داخل بازی؟","animeIds":["10000000-0000-4000-8000-000000000001","47a42743-31f7-461d-bcc5-9b0af6cc8d56"]}`)))
	var got struct {
		TopicMatched bool
		Items        []struct {
			Evidence []struct {
				CuratedFeatures []store.CuratedCatalogFeature
			}
		}
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil || !got.TopicMatched || len(got.Items) != 2 {
		t.Fatalf("comparison: %d %s", w.Code, w.Body)
	}
	for i, want := range []string{outsideLeveling, insideLeveling} {
		facts := got.Items[i].Evidence
		if len(facts) != 1 || len(facts[0].CuratedFeatures) != 1 || facts[0].CuratedFeatures[0].Key != want {
			t.Fatalf("expected only %s: %s", want, w.Body)
		}
	}
	if err := admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM airing_schedule WHERE actual_released_at IS NOT NULL)+
		(SELECT count(*) FROM domain_events)+(SELECT count(*) FROM notifications)+(SELECT count(*) FROM release_email_jobs)`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("offline style data caused release effects: %d %v", count, err)
	}
}
