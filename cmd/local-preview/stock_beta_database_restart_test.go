package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/platform/catalogsync"
	"github.com/khordestan/anime-intelligence/internal/platform/postgres"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

// Stop the actual disposable PostgreSQL backend while the same stock API
// process is serving requests. This is not a failover or recovery-time SLO.
// Never point this exercise at a supplied database or an external service.
func TestStockPrivateBetaDatabaseRestart(t *testing.T) {
	if os.Getenv("LOCAL_PREVIEW_INTEGRATION") != "1" {
		t.Skip("requires disposable PostgreSQL 17 tools")
	}
	t.Chdir("../..")
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	root := t.TempDir()
	api := filepath.Join(root, "stock-api")
	if output, err := exec.CommandContext(ctx, "go", "build", "-buildvcs=false", "-o", api, "./cmd/api").CombinedOutput(); err != nil {
		t.Fatalf("build stock API: %v\n%s", err, output)
	}
	state, err := openRehearsal(root, "")
	if err != nil {
		t.Fatal(err)
	}
	defer state.close()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	addr := listener.Addr().String()
	env := cleanEnv(root, addr)
	admin, curator, runtime, stop, err := startDatabase(ctx, root, env, state)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { stop() }()
	defer admin.Close(context.Background())
	defer curator.Close(context.Background())
	defer runtime.Close()
	now := time.Now().UTC().Truncate(time.Microsecond)
	if err := seedNewPreviewSnapshot(ctx, admin, previewRelease(now.Add(-time.Minute), false), now,
		"Offline synthetic restart fixture", "https://example.test/disposable-restart", 0); err != nil {
		t.Fatal(err)
	}
	accounts := []struct{ email, password, track, scope string }{
		{previewEmail, state.keys.First, "SUB", "FRANCHISE"},
		{secondEmail, state.keys.Second, "DUB", "ANIME"},
	}
	for _, a := range accounts {
		if err := createSyntheticAccount(ctx, runtime, a.email, a.password); err != nil {
			t.Fatal(err)
		}
	}
	pg := admin.Config()
	if pg.Host != "127.0.0.1" {
		t.Fatal("test database did not bind numeric loopback")
	}
	pgPort := strconv.Itoa(int(pg.Port))
	dsn := (&url.URL{
		Scheme: "postgres", Host: net.JoinHostPort("127.0.0.1", pgPort), Path: "/postgres",
		User: url.UserPassword("anime_runtime", state.keys.Runtime), RawQuery: "sslmode=disable&connect_timeout=2",
	}).String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	base := "http://" + addr
	doneAPI, stopAPI, err := startChild(root, append(env, "REQUIRE_POSTGRES=true", "DATABASE_URL="+dsn, "HTTP_ADDR="+addr), api)
	if err != nil {
		t.Fatal("could not start stock API")
	}
	defer stopAPI()
	if err := waitHTTP(ctx, base+"/readyz", doneAPI); err != nil {
		t.Fatal("stock API did not reach readiness before the restart")
	}
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{}}
	defer client.CloseIdleConnections()
	call := func(method, path, token string, body any, status int, out any) http.Header {
		t.Helper()
		var encoded io.Reader
		if body != nil {
			data, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			encoded = bytes.NewReader(data)
		}
		req, err := http.NewRequestWithContext(ctx, method, base+path, encoded)
		if err != nil {
			t.Fatal(err)
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		req.Header.Set("Content-Type", "application/json")
		res, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s %s did not reach the stock API", method, path)
		}
		defer res.Body.Close()
		if res.StatusCode != status {
			t.Fatalf("%s %s returned %d, want %d", method, path, res.StatusCode, status)
		}
		if out == nil {
			_, _ = io.Copy(io.Discard, res.Body)
		} else if err := json.NewDecoder(res.Body).Decode(out); err != nil {
			t.Fatalf("%s %s did not return the expected JSON", method, path)
		}
		return res.Header
	}
	login := func(a struct{ email, password, track, scope string }) string {
		t.Helper()
		var s postgres.Session
		call("POST", "/api/v1/auth/login", "", map[string]string{"email": a.email, "password": a.password}, http.StatusOK, &s)
		if s.Token == "" || !s.User.EmailVerified {
			t.Fatal("synthetic verified session was not issued")
		}
		return s.Token
	}
	original, sequel := previewTitleID(demoProvider, "one").String(), previewTitleID(demoProvider, "two").String()
	type ownerSnapshot struct {
		Tracker struct{ Items []store.Entry }
		Follows struct{ Items []postgres.Follow }
	}
	readOwner := func(token string) ownerSnapshot {
		t.Helper()
		var out ownerSnapshot
		call("GET", "/api/v1/tracker", token, nil, http.StatusOK, &out.Tracker)
		call("GET", "/api/v1/follows", token, nil, http.StatusOK, &out.Follows)
		return out
	}
	var tokens [2]string
	var before [2]ownerSnapshot
	var entries [2]string
	for i, a := range accounts {
		tokens[i] = login(a)
		var added struct{ Added int }
		call("POST", "/api/v1/tracker/import", tokens[i], map[string]any{"version": 1, "entries": []map[string]any{
			{"animeId": original, "watchStatus": "WATCHING", "episodesWatched": i + 1, "rating": i + 3},
		}}, http.StatusOK, &added)
		if added.Added != 1 {
			t.Fatal("could not set synthetic fixture progress")
		}
		call("PUT", "/api/v1/follows/"+original, tokens[i], map[string]string{"track": a.track, "scope": a.scope}, http.StatusNoContent, nil)
		before[i] = readOwner(tokens[i])
		out, fs := before[i].Tracker.Items, before[i].Follows.Items
		if len(out) != 1 || out[0].EpisodesWatched != i+1 || out[0].Rating != i+3 || len(fs) != 1 || fs[0].Track != a.track {
			t.Fatal("the seed did not create separate private tracker / follow state")
		}
		entries[i] = out[0].ID
	}
	revoked := login(accounts[1])
	call("POST", "/api/v1/auth/logout", revoked, nil, http.StatusNoContent, nil)
	observed := time.Now().UTC().Truncate(time.Microsecond)
	if err := pgx.BeginFunc(ctx, admin, func(tx pgx.Tx) error {
		out, err := catalogsync.ImportInTransaction(ctx, tx, previewRelease(observed, true), observed)
		if err == nil && out.ReleaseEvents != 1 {
			err = fmt.Errorf("expected exactly one synthetic release event, got %d", out.ReleaseEvents)
		}
		return err
	}); err != nil {
		t.Fatal("could not establish the fictional release fixture")
	}
	type noticePage struct {
		Items           []postgres.Notification
		Materialization struct{ Created int }
	}
	notices := func(token string) noticePage {
		t.Helper()
		var out noticePage
		call("GET", "/api/v1/notifications", token, nil, http.StatusOK, &out)
		return out
	}
	first := notices(tokens[0])
	if first.Materialization.Created != 1 || len(first.Items) != 1 || first.Items[0].AnimeID != sequel {
		t.Fatal("the eligible synthetic owner did not receive exactly one notice")
	}
	if len(notices(tokens[1]).Items) != 0 {
		t.Fatal("ineligible synthetic owner received a notice")
	}
	call("PATCH", "/api/v1/notifications/"+first.Items[0].ID+"/read", tokens[0], nil, http.StatusNoContent, nil)
	savedNotice := notices(tokens[0])
	if len(savedNotice.Items) != 1 || savedNotice.Items[0].ReadAt == nil || savedNotice.Materialization.Created != 0 {
		t.Fatal("the initial notice could not be marked read without a duplicate")
	}

	// Shut off access by actually stopping this local cluster with the API
	// still running. Neither the old connections nor the API get replaced.
	runtime.Close()
	_ = curator.Close(ctx)
	_ = admin.Close(ctx)
	stop()
	stop = func() {}
	call("GET", "/healthz", "", nil, http.StatusOK, nil)
	var ready struct{ Status, Storage string }
	call("GET", "/readyz", "", nil, http.StatusServiceUnavailable, &ready)
	if ready.Status != "unavailable" || ready.Storage != "postgresql" {
		t.Fatal("readiness looked successful or fell back to the file store")
	}
	progress := map[string]int{"episodesWatched": 3, "expectedCycle": 1}
	for _, req := range []struct {
		method, path string
		body         any
	}{
		{"GET", "/api/v1/tracker", nil},
		{"GET", "/api/v1/notifications", nil},
		{"PATCH", "/api/v1/tracker/" + entries[0], progress},
		{"PUT", "/api/v1/follows/" + original, map[string]string{"track": "ALL", "scope": "ANIME"}},
	} {
		var failure map[string]string
		headers := call(req.method, req.path, tokens[0], req.body, http.StatusServiceUnavailable, &failure)
		if failure["error"] != "authentication_unavailable" || len(failure) != 1 ||
			headers.Get("Cache-Control") != "no-store" || headers.Get("WWW-Authenticate") != "" {
			t.Fatal("outage was reported as invalid credentials, a cached response or success")
		}
	}
	_, stopDB, err := startChild(root, env, "postgres", "-D", filepath.Join(state.root, "pgdata"),
		"-h", "127.0.0.1", "-p", pgPort, "-c", "unix_socket_directories=")
	if err != nil {
		t.Fatal("could not restart the same disposable database")
	}
	stop = stopDB
	recovery, cancelRecovery := context.WithTimeout(ctx, 15*time.Second)
	defer cancelRecovery()
	if err := waitHTTP(recovery, base+"/readyz", doneAPI); err != nil {
		t.Fatal("the same stock process did not recover its PostgreSQL connection")
	}
	call("GET", "/readyz", "", nil, http.StatusOK, &ready)
	if ready.Storage != "postgresql" || ready.Status != "ok" {
		t.Fatal("recovered process did not report PostgreSQL readiness")
	}
	for i, token := range tokens {
		if got := readOwner(token); !reflect.DeepEqual(got, before[i]) {
			t.Fatal("an existing private session lost state or saw another owner's data after restart")
		}
	}
	call("DELETE", "/api/v1/tracker/"+entries[0], tokens[1], nil, http.StatusNotFound, nil)
	call("GET", "/api/v1/tracker", revoked, nil, http.StatusUnauthorized, nil)
	after := notices(tokens[0])
	if after.Materialization.Created != 0 || !reflect.DeepEqual(after.Items, savedNotice.Items) || len(notices(tokens[1]).Items) != 0 {
		t.Fatal("restart duplicated or lost the read notice, or exposed it to the other owner")
	}
	var updated store.Entry
	call("PATCH", "/api/v1/tracker/"+entries[0], tokens[0], progress, http.StatusOK, &updated)
	if updated.ID != entries[0] || updated.EpisodesWatched != 3 ||
		!reflect.DeepEqual(readOwner(tokens[1]), before[1]) {
		t.Fatal("resumed write did not affect just its authorized owner")
	}
	inspect, err := pgx.ConnectConfig(recovery, pg)
	if err != nil {
		t.Fatal("could not inspect the restarted synthetic database")
	}
	defer inspect.Close(context.Background())
	var events, generated, outgoing int
	if err := inspect.QueryRow(ctx, `SELECT (SELECT count(*) FROM domain_events), (SELECT count(*) FROM notifications),
		(SELECT count(*) FROM release_email_jobs)+(SELECT count(*) FROM release_push_subscriptions)
		+(SELECT count(*) FROM catalog_fetch_jobs)`).Scan(&events, &generated, &outgoing); err != nil ||
		events != 1 || generated != 1 || outgoing != 0 {
		t.Fatal("unexpected event, notice or outgoing work after restart")
	}
	t.Log("stock API stayed live but unready while PostgreSQL was stopped; existing synthetic sessions resumed with separate progress, a single already-read notice and no outgoing work")
}
