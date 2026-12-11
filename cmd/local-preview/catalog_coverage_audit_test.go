package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/premiere"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

// Exercise the compiled operator command against the real loopback preview
// API, using its restricted PostgreSQL role rather than reading raw rows.
func TestFreshPreviewCatalogCoverageAudit(t *testing.T) {
	if os.Getenv("LOCAL_PREVIEW_INTEGRATION") != "1" {
		t.Skip("requires disposable PostgreSQL 17 tools")
	}
	t.Chdir("../..")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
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
	server := httptest.NewServer(h)
	defer server.Close()
	_, port, err := net.SplitHostPort(server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}

	var databaseEditions int
	if err := admin.QueryRow(ctx, "SELECT count(*) FROM anime").Scan(&databaseEditions); err != nil || databaseEditions < 1 {
		t.Fatal("could not count the disposable seed independently")
	}
	bin := filepath.Join(root, "audit-preview")
	if result, err := exec.CommandContext(ctx, "go", "build", "-buildvcs=false", "-o", bin, "./cmd/local-preview").CombinedOutput(); err != nil {
		t.Fatalf("build the preview audit command: %v\n%s", err, result)
	}
	run := func(args ...string) ([]byte, string, error) {
		cmd := exec.CommandContext(ctx, bin, args...)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		result, err := cmd.Output()
		return result, stderr.String(), err
	}
	baseArgs := []string{"-audit-catalog", "-api-port=" + port}
	result, diagnostic, err := run(append(baseArgs, "-expect-catalog-editions="+strconv.Itoa(databaseEditions))...)
	if err != nil {
		t.Fatalf("run the preview audit command: %v: %s", err, diagnostic)
	}
	var report previewCatalogReport
	if err := json.Unmarshal(result, &report); err != nil {
		t.Fatal("the public audit command did not return valid JSON")
	}
	if report.Scope != "local-postgresql-public-catalog" || report.PublicEditions != databaseEditions ||
		report.Real.Editions+report.Synthetic.Editions != databaseEditions ||
		report.Synthetic.Editions != 2 || report.Real.Editions < 1 {
		t.Fatal("public pagination did not cover the fresh seed exactly")
	}
	if report.Real.TimedConfirmations != 0 || report.Synthetic.TimedConfirmations != 0 ||
		report.Real.Predictions != 0 || report.Synthetic.Predictions != 0 {
		t.Fatal("the fresh preview reported timed episode evidence")
	}
	if report.Real.YearPlans+report.Real.MonthPlans+report.Real.DayPlans != report.Real.WithPremierePlans {
		t.Fatal("the receipt did not separate the three title-level plan precisions")
	}
	for _, args := range [][]string{
		append(baseArgs, "-expect-catalog-editions="+strconv.Itoa(databaseEditions+1)),
		append(baseArgs, "-expect-catalog-editions=0"),
		append(baseArgs, "-rehearsal-state="+filepath.Join(root, "no-rehearsal-access")),
		{"-expect-catalog-editions=137"},
	} {
		result, diagnostic, err := run(args...)
		if err == nil || len(result) != 0 || diagnostic == "" {
			t.Fatal("invalid audit input emitted a receipt or did not fail clearly")
		}
	}
	var outbound int
	if err := admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM airing_schedule) + (SELECT count(*) FROM domain_events)
	    + (SELECT count(*) FROM notifications) + (SELECT count(*) FROM release_email_jobs)
	    + (SELECT count(*) FROM release_push_subscriptions) + (SELECT count(*) FROM catalog_fetch_jobs)`).Scan(&outbound); err != nil || outbound != 0 {
		t.Fatal("the fresh catalog audit created scheduling, delivery or provider work")
	}
	t.Logf("public catalog coverage: %s", result)
}

func auditFixture(t *testing.T, handler http.HandlerFunc, expected int) ([]byte, error) {
	t.Helper()
	server := httptest.NewServer(handler)
	defer server.Close()
	_, port, err := net.SplitHostPort(server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	number, err := strconv.Atoi(port)
	if err != nil {
		t.Fatal(err)
	}
	var result bytes.Buffer
	err = auditPreviewCatalog(t.Context(), &result, number, expected)
	return result.Bytes(), err
}

func TestPreviewAuditSeparateEvidenceAndPrivateValues(t *testing.T) {
	tv := store.Anime{ID: "10000000-0000-4000-8000-000000000001", Title: "Internal title to omit", MediaType: "TV", Status: "ANNOUNCED", ReleaseYear: 2027}
	film := store.Anime{ID: "10000000-0000-4000-8000-000000000002", Title: "Another title to omit", MediaType: "MOVIE", Status: "FINISHED", EpisodeCountKnown: true}
	knownZero := store.Anime{ID: "10000000-0000-4000-8000-000000000003", Title: "Third title to omit", MediaType: "TV", Status: "FINISHED", EpisodeCountKnown: true}
	at := time.Date(2026, 12, 12, 1, 0, 0, 0, time.UTC)
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:1")
	report, err := auditFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Error("audit used a private or writable request")
			w.WriteHeader(400)
			return
		}
		var payload any
		switch r.URL.Path {
		case "/readyz":
			payload = map[string]string{"status": "ok", "storage": "postgresql"}
		case "/api/v1/anime":
			switch r.URL.Query().Get("cursor") {
			case "start":
				payload = map[string]any{"items": []store.Anime{tv}, "nextCursor": "later&opaque"}
			case "later&opaque":
				payload = map[string]any{"items": []store.Anime{film, knownZero}}
			}
		case "/api/v1/anime/" + tv.ID + "/details":
			payload = store.CatalogDetails{Anime: tv, Provider: "private-provider-label", PremierePlan: &premiere.Plan{Period: "2027-05", Reference: "https://example.org/plan"},
				Episodes: []store.CatalogEpisode{{Number: 1, Track: "SUB", ScheduledAt: &at}}}
		case "/api/v1/anime/" + film.ID + "/details":
			payload = store.CatalogDetails{Anime: film, Genres: []string{"fantasy"},
				ConfirmedEpisodeDates: []store.CatalogConfirmedEpisodeDate{{Number: 1, Date: "2020-01-01"}}}
		case "/api/v1/anime/" + knownZero.ID + "/details":
			payload = store.CatalogDetails{Anime: knownZero}
		}
		if payload == nil {
			t.Error("audit used an unexpected route")
			w.WriteHeader(404)
			return
		}
		_ = json.NewEncoder(w).Encode(payload)
	}, 3)
	if err != nil {
		t.Fatal(err)
	}
	var parsed previewCatalogReport
	if err := json.Unmarshal(report, &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed.Real.Editions != 3 || parsed.Real.EpisodeFormats != 2 ||
		parsed.Real.KnownEpisodeTotals != 1 || parsed.Real.HistoricalDays != 1 ||
		parsed.Real.MonthPlans != 1 || parsed.Real.Predictions != 1 ||
		parsed.Real.TimedConfirmations != 0 || parsed.UnknownTotalsByStatus["ANNOUNCED"] != 1 ||
		parsed.ByFormat["MOVIE"].EpisodeFormats != 0 || parsed.ByFormat["TV"].KnownEpisodeTotals != 1 {
		t.Fatal("audit combined unrelated release evidence or counted a film as an episode-format edition")
	}
	for _, value := range []string{tv.ID, film.ID, knownZero.ID, tv.Title, film.Title, "private-provider-label", "later&opaque", "2020-01-01"} {
		if strings.Contains(string(report), value) {
			t.Fatal("audit emitted per-title, source or cursor data instead of aggregates")
		}
	}
}

func TestPreviewAuditRejectsIncompleteOrMisdirectedScan(t *testing.T) {
	row := store.Anime{ID: "10000000-0000-4000-8000-000000000001", Title: "Title omitted from errors", MediaType: "TV", Status: "FINISHED"}
	for _, tc := range []struct {
		name, diagnostic string
	}{
		{"looping cursor", "invalid or repeated cursor"},
		{"duplicate edition", "duplicate, invalid or unexpected edition"},
		{"missing edition", "does not match the expected nonempty scope"},
		{"changed details", "list and exact details disagree"},
		{"wrong storage", "requires the running PostgreSQL preview API"},
		{"redirection", "returned HTTP 307"},
		{"oversized page", "invalid or oversized JSON"},
		{"unexpected grouping", "duplicate, invalid or unexpected edition"},
		{"invalid plan", "invalid title premiere plan"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			expected := 0
			if tc.name == "missing edition" {
				expected = 2
			}
			var redirected atomic.Bool
			got, err := auditFixture(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/readyz":
					storage := "postgresql"
					if tc.name == "wrong storage" {
						storage = "local-file"
					}
					_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok", "storage": storage})
				case "/api/v1/anime":
					if tc.name == "redirection" {
						http.Redirect(w, r, "/unexpected", http.StatusTemporaryRedirect)
						return
					}
					if tc.name == "oversized page" {
						_, _ = io.WriteString(w, strings.Repeat("x", (4<<20)+1))
						return
					}
					items := []store.Anime{row}
					if tc.name == "unexpected grouping" {
						items[0].MediaType = "private format value"
					}
					if tc.name == "duplicate edition" {
						items = append(items, row)
					}
					next := ""
					if tc.name == "looping cursor" {
						next = "start"
					}
					_ = json.NewEncoder(w).Encode(map[string]any{"items": items, "nextCursor": next})
				case "/api/v1/anime/" + row.ID + "/details":
					detail := store.CatalogDetails{Anime: row}
					if tc.name == "invalid plan" {
						detail.PremierePlan = &premiere.Plan{Period: "2027-05", Reference: "https://example.org/plan"}
					}
					if tc.name == "changed details" {
						detail.Anime.EpisodeCountKnown, detail.Anime.EpisodeCount = true, 12
					}
					_ = json.NewEncoder(w).Encode(detail)
				default:
					redirected.Store(true)
					w.WriteHeader(404)
				}
			}, expected)
			if err == nil || !strings.Contains(err.Error(), tc.diagnostic) || len(got) != 0 ||
				strings.Contains(err.Error(), row.Title) || redirected.Load() {
				t.Fatalf("audit accepted an invalid receipt or exposed failure details: %v", err)
			}
		})
	}
}
