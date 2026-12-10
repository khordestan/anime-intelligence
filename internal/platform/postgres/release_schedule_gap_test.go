package postgres_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
	"github.com/khordestan/anime-intelligence/internal/platform/catalogsync"
	"github.com/khordestan/anime-intelligence/internal/platform/postgres"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

// All release times in this example are invented. The test walks an old
// franchise and its exact sequel through HTTP follows and notice polling.
func TestReleaseConfirmationAfterPartialTitleRefresh(t *testing.T) {
	for _, path := range []struct {
		name          string
		schedulesOnly bool
		operatorCLI   bool
	}{{"primary metadata", false, false}, {"schedules only", true, false}, {"restricted operator command", true, true}} {
		t.Run(path.name, func(t *testing.T) {
			db, owner, _, runtimeDSN := testDB(t)
			ctx := context.Background()
			now := time.Now().UTC().Truncate(time.Microsecond)
			baseline, actual := now.Add(-72*time.Hour), now.Add(-3*time.Hour)
			oldRelease := now.Add(-36 * time.Hour)
			date := now.AddDate(0, 0, -4).Format(time.DateOnly)
			const provider = "synthetic-release-gap"
			queueExec(t, owner, `INSERT INTO data_sources(provider_key,display_name,enabled,policy_url)
				VALUES($1,'Synthetic release gap',true,'https://example.test/fixture')`, provider)
			original := feed.Title{ExternalID: "original", Title: "Synthetic Older TV", MediaType: "TV", Status: "FINISHED", ReleaseYear: 2005,
				Relations: []feed.Relation{{ExternalID: "sequel", Type: "SEQUEL"}}}
			total := 5
			sequel := feed.Title{ExternalID: "sequel", Title: "Synthetic Sequel", MediaType: "TV", Status: "RELEASING", EpisodeCount: &total,
				ConfirmedEpisodeDates: []feed.ConfirmedEpisodeDate{{Number: 4, Date: date, Reference: "https://example.test/date-only"}}}
			snapshot := func(at time.Time, titles ...feed.Title) feed.Snapshot {
				return feed.Snapshot{Version: 1, Provider: provider, ObservedAt: at, Titles: titles}
			}
			var invoke func(feed.Snapshot, ...string) ([]byte, error)
			if path.operatorCLI {
				_, dsn := restrictedCatalogWriter(t, owner, runtimeDSN)
				invoke = buildReleaseGapImporter(t, dsn)
			}

			apply := func(t *testing.T, s feed.Snapshot, options catalogsync.ImportOptions, expected int) catalogsync.Result {
				t.Helper()
				var report catalogsync.Result
				var err error
				if invoke == nil {
					report, err = catalogsync.ImportWithOptions(ctx, owner, s, now, options)
				} else {
					args := []string{}
					if options.SchedulesOnly {
						args = append(args, "-schedules-only")
					}
					if options.Preview {
						args = append(args, "-preview")
					}
					var output []byte
					output, err = invoke(s, args...)
					if err != nil {
						t.Fatalf("operator import failed: %v: %s", err, output)
					}
					err = json.Unmarshal(output, &report)
					if err == nil && (report.Preview != options.Preview || report.SchedulesOnly != options.SchedulesOnly) {
						t.Fatalf("operator import ran the wrong mode: %+v", report)
					}
				}
				if err != nil || report.ReleaseEvents != expected {
					t.Fatalf("release events: got %+v %v, want %d", report, err, expected)
				}
				return report
			}
			sub1 := feed.Episode{Number: 1, Track: "SUB", ScheduledAt: &actual}
			sub2 := feed.Episode{Number: 2, Track: "SUB", ScheduledAt: &actual}
			old := feed.Episode{Number: 5, Track: "SUB", ScheduledAt: &oldRelease}
			scheduled := sequel
			scheduled.Episodes = []feed.Episode{sub1, sub2, {Number: 3, Track: "UNKNOWN", ScheduledAt: &actual}, old}
			if path.schedulesOnly {
				apply(t, snapshot(baseline.Add(-time.Hour), original, sequel), catalogsync.ImportOptions{}, 0)
				apply(t, snapshot(baseline, scheduled), catalogsync.ImportOptions{SchedulesOnly: true}, 0)
			} else {
				apply(t, snapshot(baseline, original, scheduled), catalogsync.ImportOptions{}, 0)
			}
			titleID := func(key string) string {
				t.Helper()
				var id string
				if err := owner.QueryRow(ctx, `SELECT anime_id::text FROM anime_external_ids WHERE provider=$1 AND external_id=$2`, provider, key).Scan(&id); err != nil {
					t.Fatal(err)
				}
				return id
			}
			anchor, next := titleID("original"), titleID("sequel")
			h := httpapi.NewPostgresRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db)
			call := func(method, route, token, body string) *httptest.ResponseRecorder {
				req := httptest.NewRequest(method, route, strings.NewReader(body))
				if token != "" {
					req.Header.Set("Authorization", "Bearer "+token)
				}
				w := httptest.NewRecorder()
				h.ServeHTTP(w, req)
				return w
			}
			var auth []string
			for i, scope := range []struct{ email, body string }{
				{"franchise-sub@example.test", `{"scope":"FRANCHISE","track":"SUB"}`},
				{"franchise-dub@example.test", `{"scope":"FRANCHISE","track":"DUB"}`},
				{"one-season-sub@example.test", `{"scope":"ANIME","track":"SUB"}`},
				{"late-franchise-sub@example.test", `{"scope":"FRANCHISE","track":"SUB"}`},
			} {
				s, err := db.Register(ctx, scope.email, "synthetic-release-gap-password")
				if err != nil {
					t.Fatal(err)
				}
				verifyAccount(t, db, s.Token)
				if w := call("PUT", "/api/v1/follows/"+anchor, s.Token, scope.body); w.Code != 204 {
					t.Fatalf("follow failed: %d %s", w.Code, w.Body)
				}
				at := baseline.Add(time.Minute)
				if i == 3 {
					at = actual.Add(time.Minute)
				}
				queueExec(t, owner, "UPDATE user_follows SET created_at=$1 WHERE anime_id=$2 AND user_id=$3", at, anchor, s.User.ID)
				auth = append(auth, s.Token)
			}
			poll := func(token string, expected int) []postgres.Notification {
				t.Helper()
				w := call("GET", "/api/v1/notifications", token, "")
				var result postgres.NotificationPage
				if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || len(result.Items) != expected {
					t.Fatalf("notices: %d %s, want %d items", w.Code, w.Body, expected)
				}
				return result.Items
			}

			// A later partial update sees episode 2 still unconfirmed and
			// does not observe episode 1 at all. Time alone cannot notify.
			partial := sequel
			partial.Episodes = []feed.Episode{sub2}
			options := catalogsync.ImportOptions{SchedulesOnly: path.schedulesOnly}
			apply(t, snapshot(actual.Add(time.Hour), partial), options, 0)
			for _, token := range auth {
				poll(token, 0)
			}

			// Only the previously scheduled track whose observation gap
			// covers the explicit confirmation qualifies. Episode 2 and
			// episode 3 without a prior SUB schedule remain historical confirmations.
			first, second := sub1, sub2
			first.ReleasedAt, second.ReleasedAt = &actual, &actual
			old.ReleasedAt = &oldRelease
			confirmed := sequel
			confirmed.Episodes = []feed.Episode{first, second, {Number: 3, Track: "SUB", ReleasedAt: &actual}, old}
			last := snapshot(now.Add(-time.Hour), confirmed)
			preview := options
			preview.Preview = true
			// A recently observed correction in an old replay must not
			// trigger the gap exception on the day the archive is applied.
			if invoke == nil {
				if got, err := catalogsync.ImportWithOptions(ctx, owner, last, now.Add(24*time.Hour), preview); err != nil ||
					!got.Preview || got.ReleaseEvents != 0 {
					t.Fatalf("historic snapshot replay published a release: %+v %v", got, err)
				}
			}
			// Check the persisted state through the provisioning connection,
			// not the CLI JSON alone. Only the dedicated writer runs the CLI.
			checkpoint := func() string {
				t.Helper()
				var state string
				if err := owner.QueryRow(ctx, `SELECT concat_ws('|',
                    (SELECT count(*) FROM airing_schedule),
                    (SELECT count(*) FROM catalog_schedule_observations),
                    (SELECT max(observed_at) FROM catalog_schedule_observations),
                    (SELECT max(observed_at) FROM catalog_sync_state),
                    (SELECT count(*) FROM domain_events),
                    (SELECT count(*) FROM notifications),
                    (SELECT count(*) FROM release_email_jobs))`).Scan(&state); err != nil {
					t.Fatal(err)
				}
				return state
			}
			before := checkpoint()

			if got := apply(t, last, preview, 1); !got.Preview {
				t.Fatal("expected a transactional preview")
			}
			poll(auth[0], 0)
			if checkpoint() != before {
				t.Fatal("transactional preview changed persisted release state")
			}
			if invoke != nil {
				// A report does not authorize later work. Simulate the operator
				// revoking source approval between the preview and the apply.
				queueExec(t, owner, "UPDATE data_sources SET enabled=false WHERE provider_key=$1", provider)
				if output, err := invoke(last, "-schedules-only"); err == nil || string(output) != "catalog import failed\n" {
					t.Fatalf("withdrawn source was not rejected by the operator command: %v: %s", err, output)
				}
				poll(auth[0], 0)
				if checkpoint() != before {
					t.Fatal("withdrawn source changed persisted release state")
				}
				queueExec(t, owner, "UPDATE data_sources SET enabled=true WHERE provider_key=$1", provider)
			}
			apply(t, last, options, 1)
			notice := poll(auth[0], 1)[0]
			if notice.AnimeID != next || !strings.Contains(notice.Body, "Episode 1 (SUB)") || !notice.CreatedAt.Equal(actual) {
				t.Fatalf("wrong episode, edition, track or event time: %+v", notice)
			}
			for _, token := range auth[1:] {
				poll(token, 0)
			}
			var events, notices, mailJobs int
			if err := owner.QueryRow(ctx, `SELECT
				(SELECT count(*) FROM domain_events WHERE event_type='EPISODE_RELEASED'),
				(SELECT count(*) FROM notifications), (SELECT count(*) FROM release_email_jobs)`).Scan(&events, &notices, &mailJobs); err != nil ||
				events != 1 || notices != 1 || mailJobs != 0 {
				t.Fatalf("unexpected release effects: events=%d notices=%d mail=%d err=%v", events, notices, mailJobs, err)
			}
			if invoke != nil {
				// The exact same file is stale. A newer observation of the
				// same facts is a successful replay without a duplicate.
				if output, err := invoke(last, "-schedules-only"); err == nil || string(output) != "catalog import failed\n" {
					t.Fatalf("stale file was not rejected: %v: %s", err, output)
				}
			}
			last.ObservedAt = now.Add(-30 * time.Minute)
			apply(t, last, options, 0)
			if again := poll(auth[0], 1)[0]; again.ID != notice.ID {
				t.Fatal("replay changed the notice identity")
			}
			w := call("GET", "/api/v1/anime/"+next+"/details", "", "")
			var detail store.CatalogDetails
			if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &detail) != nil ||
				len(detail.ConfirmedEpisodeDates) != 1 || detail.ConfirmedEpisodeDates[0].Number != 4 ||
				detail.ConfirmedEpisodeDates[0].Date != date || len(detail.Episodes) != 5 {
				t.Fatalf("date-only evidence was promoted or lost: %d %s", w.Code, w.Body)
			}
		})
	}
}

// Exercise the real compiled CLI with the repository's dedicated writer
// grants. This fixture owns the PostgreSQL database and all local input files.
func buildReleaseGapImporter(t *testing.T, dsn string) func(feed.Snapshot, ...string) ([]byte, error) {
	t.Helper()
	work := t.TempDir()
	binary, input := filepath.Join(work, "catalog-import"), filepath.Join(work, "snapshot.json")
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	build := exec.CommandContext(ctx, "go", "build", "-o", binary, "./cmd/catalog-import")
	build.Dir = "../../.."
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build operator command: %v: %s", err, out)
	}
	return func(s feed.Snapshot, args ...string) ([]byte, error) {
		t.Helper()
		data, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(input, data, 0600); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, binary, append([]string{"-input", input}, args...)...)
		cmd.Env = append(os.Environ(), "CATALOG_DATABASE_URL="+dsn)
		return cmd.CombinedOutput()
	}
}
