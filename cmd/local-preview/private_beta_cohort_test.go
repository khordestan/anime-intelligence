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
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	betacohort "github.com/khordestan/anime-intelligence/docs/evidence/private-beta-offline-cohort"
	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

func TestPreviewCohortRejectsInvalidFrozenReference(t *testing.T) {
	original, err := io.ReadAll(betacohort.Reader())
	if err != nil {
		t.Fatal(err)
	}
	for name, input := range map[string]string{
		"trailing JSON":       string(original) + "\ntrue",
		"unsupported version": strings.Replace(string(original), `"version": 1`, `"version": 2`, 1),
		"duplicate ID":        strings.Replace(string(original), `"id": "4fa88146-aab6-8122-ae84-427bdb2c35f9"`, `"id": "bb73c19f-0b71-8762-83b1-a3d59fddf51c"`, 1),
		"invalid ID":          strings.Replace(string(original), "bb73c19f-0b71-8762-83b1-a3d59fddf51c", "bogus", 1),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := decodePreviewCohort(strings.NewReader(input)); err == nil {
				t.Fatal("invalid frozen reference accepted")
			}
		})
	}
}

// Exercise the compiled operator command against the anonymous restricted
// PostgreSQL runtime, and ensure the read-only run does not generate work.
func TestFreshPreviewPrivateBetaOfflineCohort(t *testing.T) {
	if os.Getenv("LOCAL_PREVIEW_INTEGRATION") != "1" {
		t.Skip("requires disposable PostgreSQL 17 tools")
	}
	t.Chdir("../..")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	ref, err := decodePreviewCohort(betacohort.Reader())
	if err != nil {
		t.Fatal(err)
	}
	for _, edition := range ref.Editions {
		if fi, err := os.Stat(edition.Review); err != nil || fi.IsDir() {
			t.Fatalf("checked-in evidence review is missing for %s", edition.ID)
		}
	}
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
	router := httpapi.NewLocalPreviewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db, 3000)
	allowed := map[string]bool{}
	for _, e := range ref.Editions {
		allowed["/api/v1/anime/"+e.ID+"/details"] = true
	}
	var mutation atomic.Int32
	var hits atomic.Int32
	var badRequests atomic.Int32
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if r.Method != http.MethodGet || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" ||
			(path != "/readyz" && path != "/api/v1/anime" && !allowed[path]) {
			badRequests.Add(1)
			w.WriteHeader(403)
			return
		}
		hits.Add(1)
		mode := mutation.Load()
		// Interpose on one late public result without changing the product
		// or seeding invalid data. Even after other matches, stdout is empty.
		if mode >= 1 && mode <= 3 && path == "/api/v1/anime/"+ref.Editions[9].ID+"/details" {
			if mode == 3 {
				http.Redirect(w, r, "/should-not-follow", http.StatusFound)
				return
			}
			record := httptest.NewRecorder()
			router.ServeHTTP(record, r)
			var got store.CatalogDetails
			if record.Code != 200 || json.Unmarshal(record.Body.Bytes(), &got) != nil {
				w.WriteHeader(500)
				return
			}
			switch mode {
			case 1:
				got.Anime.EpisodeCountKnown, got.Anime.EpisodeCount = true, 12
			case 2:
				release := time.Now().UTC()
				got.Episodes = []store.CatalogEpisode{{Number: 1, Track: "SUB", ReleasedAt: &release}}
			}
			_ = json.NewEncoder(w).Encode(got)
			return
		}
		if mode == 4 && path == "/api/v1/anime" && r.URL.Query().Get("style") != "" {
			_ = json.NewEncoder(w).Encode(map[string]any{"items": []store.Anime{}})
			return
		}
		if mode == 5 && path == "/readyz" {
			_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok", "storage": "json"})
			return
		}
		router.ServeHTTP(w, r)
	})
	server := httptest.NewServer(h)
	defer server.Close()
	_, port, err := net.SplitHostPort(server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "verify-preview")
	if result, err := exec.CommandContext(ctx, "go", "build", "-buildvcs=false", "-o", bin, "./cmd/local-preview").CombinedOutput(); err != nil {
		t.Fatalf("build the preview audit command: %v\n%s", err, result)
	}
	run := func(args ...string) ([]byte, string, error) {
		cmd := exec.CommandContext(ctx, bin, args...)
		cmd.Dir = root // The reference is compiled in, not reopened by path.
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		result, err := cmd.Output()
		return result, stderr.String(), err
	}
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:1")
	args := []string{"-audit-reviewed-cohort", "-api-port=" + port}
	result, diagnostic, err := run(args...)
	if err != nil {
		t.Fatalf("run the cohort audit: %v: %s", err, diagnostic)
	}
	var report previewCohortReport
	want := previewCohortReport{
		Scope: "offline-preview-frozen-catalog-cohort", ReferenceVersion: 1, ReferenceRecordedOn: "2026-12-10",
		ReferenceSHA256: "4db2a176703cc66ed3da2b4546c17ffcccee5dfc55a9f7678441f1a9610947f3",
		ExactEditions:   10, KnownRegularTotals: 7, UnknownRegularTotals: 3, HistoricalDayRows: 34,
		PremierePlans: 2, ReviewedGenreTitles: 7, StyleChecks: 3, ExactFilterChecks: 3, EpisodeScheduleRows: 0,
	}
	if err := json.Unmarshal(result, &report); err != nil || report != want || hits.Load() != 14 || badRequests.Load() != 0 {
		t.Fatalf("unexpected offline cohort receipt: %+v", report)
	}
	for _, check := range []struct {
		mode          int32
		errorContains string
	}{
		{1, "regular episode total"}, {2, "episode schedule/confirmation"}, {3, "HTTP 302"},
		{4, "different edition set"}, {5, "running PostgreSQL preview API"},
	} {
		mutation.Store(check.mode)
		result, diagnostic, err := run(args...)
		if err == nil || len(result) != 0 || !strings.Contains(diagnostic, check.errorContains) {
			t.Fatalf("failed case %d emitted a receipt or wrong diagnostic: %v/%s", check.mode, err, diagnostic)
		}
	}
	beforeInvalid := hits.Load()
	for _, flag := range []string{"-audit-catalog", "-check", "-expect-catalog-editions=149", "-rehearsal-state=relative-unused", "-npm-offline"} {
		result, diagnostic, err := run(append(slices.Clone(args), flag)...)
		if err == nil || len(result) != 0 || !strings.Contains(diagnostic, "accepts only -api-port") {
			t.Fatalf("mixed audit flag accepted: %s", flag)
		}
	}
	if badRequests.Load() != 0 || hits.Load() != beforeInvalid {
		t.Fatal("cohort audit attempted a redirect, private request or mixed-command run")
	}
	var sideEffects int
	if err := admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM airing_schedule) + (SELECT count(*) FROM domain_events)
	    + (SELECT count(*) FROM notifications) + (SELECT count(*) FROM release_email_jobs)
	    + (SELECT count(*) FROM release_push_subscriptions) + (SELECT count(*) FROM catalog_fetch_jobs)`).Scan(&sideEffects); err != nil || sideEffects != 0 {
		t.Fatal("offline public evidence created schedule, notification, delivery or provider work")
	}
	t.Logf("offline private beta cohort: %+v; zero delivery/provider work", report)
}
