package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/premiere"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
	"github.com/khordestan/anime-intelligence/internal/publicref"
)

type betaOfflineEdition struct {
	ID                     string
	Title                  string
	MediaType              string
	Status                 string
	Year                   int
	Season                 int32
	RegularEpisodes        *int
	Review                 string
	PrequelID              string
	HistoricalDayRows      int
	SelectedHistoricalDays map[int]string
	PremierePlan           *premiere.Plan
	ReviewedGenres         []string
	ReviewedStyles         []string
}

// Check a fixed set of release-scope and style cases through the anonymous
// restricted runtime. The manifest is not a seeder or a production allowlist.
func TestFreshPreviewPrivateBetaOfflineCohort(t *testing.T) {
	if os.Getenv("LOCAL_PREVIEW_INTEGRATION") != "1" {
		t.Skip("requires disposable PostgreSQL 17 tools")
	}
	t.Chdir("../..")
	raw, err := os.ReadFile("docs/evidence/private-beta-offline-cohort/expected.json")
	if err != nil {
		t.Fatal(err)
	}
	var cohort struct {
		Version    int
		RecordedOn string
		Editions   []betaOfflineEdition
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&cohort); err != nil {
		t.Fatal(err)
	}
	if _, err := time.Parse(time.DateOnly, cohort.RecordedOn); err != nil || cohort.Version != 1 || len(cohort.Editions) != 10 {
		t.Fatal("invalid frozen offline cohort header")
	}

	ctx := context.Background()
	root := t.TempDir()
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
	if err := seedPreviewCatalog(ctx, admin, curator, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	h := httpapi.NewLocalPreviewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db, 3000)
	counts := map[string]int{}
	seen := map[string]bool{}
	for _, e := range cohort.Editions {
		t.Run(e.Title, func(t *testing.T) {
			if e.ID == "" || seen[e.ID] || !filepath.IsLocal(e.Review) || !strings.HasPrefix(e.Review, "docs/evidence/") {
				t.Fatal("missing or duplicate exact identity or invalid review path")
			}
			seen[e.ID] = true
			if fi, err := os.Stat(e.Review); err != nil || fi.IsDir() {
				t.Fatal("missing edition evidence review")
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/anime/"+e.ID+"/details", nil))
			var got store.CatalogDetails
			if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &got) != nil {
				t.Fatalf("public exact edition is missing: HTTP %d", w.Code)
			}
			a := got.Anime
			if a.ID != e.ID || a.Title != e.Title || a.MediaType != e.MediaType || a.Status != e.Status ||
				a.ReleaseYear != e.Year || got.SeasonNumber != e.Season || got.Provider == "" || got.Provider == demoProvider {
				t.Errorf("exact edition did not match the reviewed identity: %+v", a)
			}
			if e.RegularEpisodes == nil {
				counts["unknownRegularTotals"]++
				if a.EpisodeCountKnown || a.EpisodeCount != 0 {
					t.Errorf("unknown regular total became known: %v/%d", a.EpisodeCountKnown, a.EpisodeCount)
				}
			} else {
				counts["knownRegularTotals"]++
				if !a.EpisodeCountKnown || a.EpisodeCount != *e.RegularEpisodes {
					t.Errorf("regular total = %v/%d, want %d", a.EpisodeCountKnown, a.EpisodeCount, *e.RegularEpisodes)
				}
			}
			if e.PrequelID != "" && !slices.ContainsFunc(got.Relations, func(r store.CatalogRelation) bool {
				return r.Type == "PREQUEL" && r.AnimeID == e.PrequelID
			}) {
				t.Error("reviewed prequel identity missing")
			}
			selected := map[int]string{}
			for _, row := range got.ConfirmedEpisodeDates {
				if e.RegularEpisodes == nil || row.Number < 1 || row.Number > *e.RegularEpisodes || !publicref.Valid(row.Reference) {
					t.Errorf("historical row escaped its reviewed installment: %+v", row)
				}
				if _, check := e.SelectedHistoricalDays[row.Number]; check {
					selected[row.Number] = row.Date
				}
			}
			if len(got.ConfirmedEpisodeDates) != e.HistoricalDayRows || !maps.Equal(selected, e.SelectedHistoricalDays) {
				t.Errorf("historical days = %d rows and %v selected; want %d and %v", len(got.ConfirmedEpisodeDates), selected, e.HistoricalDayRows, e.SelectedHistoricalDays)
			}
			counts["historicalDayRows"] += len(got.ConfirmedEpisodeDates)
			if !reflect.DeepEqual(got.PremierePlan, e.PremierePlan) || len(got.Episodes) != 0 {
				t.Error("premiere precision changed or calendar evidence became episode schedule/availability")
			}
			if got.PremierePlan != nil {
				counts["premierePlans"]++
			}
			genres := slices.Clone(got.Genres)
			slices.Sort(genres)
			if e.ReviewedGenres == nil || !slices.Equal(genres, e.ReviewedGenres) {
				t.Errorf("reviewed genres %v, want %v on exact edition", genres, e.ReviewedGenres)
			}
			if len(genres) != 0 {
				counts["genreEditions"]++
			}
			if e.ReviewedStyles != nil {
				keys := make([]string, 0, len(got.CuratedFeatures))
				for _, feature := range got.CuratedFeatures {
					keys = append(keys, feature.Key)
					if !publicref.Valid(feature.PublicReference) {
						t.Errorf("reviewed style lacks a public citation: %s", feature.Key)
					}
				}
				slices.Sort(keys)
				if !slices.Equal(keys, e.ReviewedStyles) || got.CuratedFeaturesTruncated {
					t.Errorf("reviewed styles %v, want %v", keys, e.ReviewedStyles)
				}
			}
		})
	}
	for _, filter := range []struct {
		query string
		want  []string
	}{
		{"q=Dorohedoro&genre=Fantasy", []string{"bb73c19f-0b71-8762-83b1-a3d59fddf51c", "4fa88146-aab6-8122-ae84-427bdb2c35f9"}},
		{"q=Frieren&genre=Adventure", []string{"9bbb50d1-b3eb-85cb-83c0-28ab4ad8ac9d"}},
		{"q=Shangri-La&genre=Action&style=In-game+progression", []string{"410351eb-3f58-8bc5-826c-9e471969addf"}},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/anime?"+filter.query, nil))
		var got struct{ Items []store.Anime }
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &got) != nil {
			t.Fatalf("public genre filter failed: %s (%d)", filter.query, w.Code)
		}
		var ids []string
		for _, row := range got.Items {
			ids = append(ids, row.ID)
		}
		slices.Sort(ids)
		slices.Sort(filter.want)
		if !slices.Equal(ids, filter.want) {
			t.Errorf("genre filter crossed exact edition scope: %s: %v", filter.query, ids)
		}
	}
	var sideEffects int
	if err := admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM airing_schedule) + (SELECT count(*) FROM domain_events)
	    + (SELECT count(*) FROM notifications) + (SELECT count(*) FROM release_email_jobs)
	    + (SELECT count(*) FROM release_push_subscriptions) + (SELECT count(*) FROM catalog_fetch_jobs)`).Scan(&sideEffects); err != nil || sideEffects != 0 {
		t.Fatal("offline public evidence created schedule, notification, delivery or provider work")
	}
	if !t.Failed() {
		t.Logf("offline private beta cohort: %d exact editions; %d known and %d unknown totals; %d historical day rows, %d plans, %d reviewed genre editions, zero timed confirmations or delivery work",
			len(seen), counts["knownRegularTotals"], counts["unknownRegularTotals"], counts["historicalDayRows"], counts["premierePlans"], counts["genreEditions"])
	}
}
