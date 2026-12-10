package postgres_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/platform/postgres"
)

// Model a lost client response after commit, not a database failover or
// actual delivery. Both restricted API processes use the same test cluster.
func TestNotificationCatchUpAfterReplicaResponseLoss(t *testing.T) {
	db, owner, _, dsn := testDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	const (
		original = "10000000-0000-4000-8000-000000000001"
		sequel   = "10000000-0000-4000-8000-000000000002"
		summary  = "/api/v1/notifications/summary"
		inbox    = "/api/v1/notifications"
		burst    = 125
	)
	queueExec(t, owner, `INSERT INTO anime_relations(source_anime_id,target_anime_id,relation_type)
		VALUES($1,$2,'SEQUEL') ON CONFLICT DO NOTHING`, original, sequel)

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	replica, err := postgres.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer replica.Close()
	survivor := httptest.NewServer(httpapi.NewPostgresRouter(logger, replica))
	defer survivor.Close()

	call := func(server *httptest.Server, token, method, path, body string) (int, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, method, server.URL+path, strings.NewReader(body))
		if err != nil {
			return 0, nil, err
		}
		req.Close = true // No implicit retry of a reused GET connection.
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		response, err := server.Client().Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer response.Body.Close()
		data, err := io.ReadAll(response.Body)
		return response.StatusCode, data, err
	}
	withStatus := func(token, method, path, body string, want int) []byte {
		t.Helper()
		status, raw, err := call(survivor, token, method, path, body)
		if status != want || err != nil {
			t.Fatalf("%s %s: status=%d err=%v, want %d", method, path, status, err, want)
		}
		return raw
	}
	accounts := make(map[string]string)
	for _, track := range []string{"SUB", "DUB"} {
		s, err := db.Register(ctx, "recovery-"+track+"@example.test", "synthetic-notice-recovery-password")
		if err != nil {
			t.Fatal(err)
		}
		verifyAccount(t, db, s.Token)
		withStatus(s.Token, http.MethodPut, "/api/v1/follows/"+original,
			fmt.Sprintf(`{"scope":"FRANCHISE","track":%q}`, track), http.StatusNoContent)
		accounts[track] = s.Token
	}
	// All rows are synthetic confirmed events for the linked installment.
	// Ordered occurrence times make the expected cut and every page exact.
	firstRelease := time.Now().UTC().Truncate(time.Microsecond)
	queueExec(t, owner, `INSERT INTO domain_events(event_key,event_type,aggregate_type,aggregate_id,payload,occurred_at)
		SELECT 'notice-recovery:'||track||':'||n,'EPISODE_RELEASED','ANIME',$1,
			jsonb_build_object('number',n,'track',track),$2::timestamptz+n*interval '1 microsecond'
		FROM (VALUES ('SUB',$3::int),('DUB',3)) AS tracks(track,total)
		CROSS JOIN LATERAL generate_series(1,total) n`, sequel, firstRelease, burst)

	parsePage := func(raw []byte) postgres.NotificationPage {
		t.Helper()
		var p postgres.NotificationPage
		if err := json.Unmarshal(raw, &p); err != nil {
			t.Fatalf("invalid notification response: %v", err)
		}
		return p
	}
	assertSummary := func(p postgres.NotificationPage, unread, created int, pending *time.Time) {
		t.Helper()
		m := p.Materialization
		if m == nil || p.UnreadCount != int64(unread) || m.Created != created || m.HasMore != (pending != nil) ||
			(m.OldestPendingAt == nil) != (pending == nil) || pending != nil && !pending.Equal(*m.OldestPendingAt) {
			t.Fatalf("summary: %+v materialization=%+v, want unread=%d created=%d pending=%v", p, m, unread, created, pending)
		}
	}

	origin := httpapi.NewPostgresRouter(logger, db)
	lost := make(chan *httptest.ResponseRecorder, 1)
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capture := httptest.NewRecorder()
		origin.ServeHTTP(capture, r)
		select {
		case lost <- capture:
		default:
			t.Error("client unexpectedly retried the interrupted connection")
		}
		connection, _, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Errorf("interrupt synthetic response: %v", err)
			http.Error(w, "interruption unavailable", http.StatusInternalServerError)
			return
		}
		_ = connection.Close()
	}))
	defer first.Close()
	if status, _, err := call(first, accounts["SUB"], http.MethodGet, summary, ""); status != 0 || !errors.Is(err, io.EOF) {
		t.Fatalf("first response should be lost after commit: status=%d err=%v", status, err)
	}
	select {
	case captured := <-lost:
		if captured.Code != http.StatusOK {
			t.Fatalf("first API request failed before response loss: %d", captured.Code)
		}
		pending := firstRelease.Add(101 * time.Microsecond)
		assertSummary(parsePage(captured.Body.Bytes()), 100, 100, &pending)
	case <-ctx.Done():
		t.Fatal("original notification handler did not finish")
	}
	first.Close()
	db.Close()

	withStatus("", http.MethodGet, "/readyz", "", http.StatusOK)
	assertSummary(parsePage(withStatus(accounts["SUB"], http.MethodGet, summary, "", http.StatusOK)), burst, 25, nil)
	assertSummary(parsePage(withStatus(accounts["SUB"], http.MethodGet, summary, "", http.StatusOK)), burst, 0, nil)
	assertSummary(parsePage(withStatus(accounts["DUB"], http.MethodGet, summary, "", http.StatusOK)), 3, 3, nil)

	latest := parsePage(withStatus(accounts["SUB"], http.MethodGet, inbox, "", http.StatusOK))
	if len(latest.Items) != 100 || latest.NextCursor == "" || latest.UnreadCount != burst {
		t.Fatalf("surviving latest page: %d items, cursor=%t unread=%d", len(latest.Items), latest.NextCursor != "", latest.UnreadCount)
	}
	older := parsePage(withStatus(accounts["SUB"], http.MethodGet, inbox+"?cursor="+url.QueryEscape(latest.NextCursor), "", http.StatusOK))
	if len(older.Items) != 25 || older.NextCursor != "" || older.Materialization != nil {
		t.Fatalf("surviving history page: %d items, cursor=%t materialization=%+v", len(older.Items), older.NextCursor != "", older.Materialization)
	}
	seen := map[string]bool{}
	checkItems := func(page postgres.NotificationPage, track string, top int) {
		t.Helper()
		for i, n := range page.Items {
			expected := top - i
			if seen[n.ID] || n.ID == "" || n.AnimeID != sequel || !strings.Contains(n.Body, fmt.Sprintf("Episode %d (%s)", expected, track)) ||
				!n.CreatedAt.Equal(firstRelease.Add(time.Duration(expected)*time.Microsecond)) {
				t.Fatalf("wrong or duplicate notice for %s episode %d: %+v", track, expected, n)
			}
			seen[n.ID] = true
		}
	}
	checkItems(latest, "SUB", burst)
	checkItems(older, "SUB", 25)

	dub := parsePage(withStatus(accounts["DUB"], http.MethodGet, inbox, "", http.StatusOK))
	if len(dub.Items) != 3 || dub.NextCursor != "" || dub.UnreadCount != 3 {
		t.Fatalf("wrong DUB page: %+v", dub)
	}
	checkItems(dub, "DUB", 3)
	read := inbox + "/" + older.Items[24].ID + "/read"
	withStatus(accounts["DUB"], http.MethodPatch, read, "", http.StatusNotFound)
	withStatus(accounts["SUB"], http.MethodPatch, read, "", http.StatusNoContent)
	withStatus(accounts["SUB"], http.MethodPatch, read, "", http.StatusNoContent)
	assertSummary(parsePage(withStatus(accounts["SUB"], http.MethodGet, summary, "", http.StatusOK)), burst-1, 0, nil)
	assertSummary(parsePage(withStatus(accounts["DUB"], http.MethodGet, summary, "", http.StatusOK)), 3, 0, nil)

	var notices, emailJobs int
	if err := owner.QueryRow(ctx, `SELECT (SELECT count(*) FROM notifications), (SELECT count(*) FROM release_email_jobs)`).
		Scan(&notices, &emailJobs); err != nil || notices != burst+3 || emailJobs != 0 {
		t.Fatalf("expected exactly %d stored and zero email jobs: got %d/%d, %v", burst+3, notices, emailJobs, err)
	}
}
