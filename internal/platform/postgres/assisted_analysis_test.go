package postgres_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
)

func TestAssistedAnalysisRequiresVerifiedSession(t *testing.T) {
	db, owner, _, _ := testDB(t)
	ctx := context.Background()
	account, err := db.Register(ctx, "analyst@example.test", "synthetic-analyst-password")
	if err != nil {
		t.Fatal(err)
	}
	other, err := db.Register(ctx, "analyst-other@example.test", "synthetic-analyst-password")
	if err != nil {
		t.Fatal(err)
	}
	verifyAccount(t, db, other.Token)
	calls := 0
	selector := func(_ context.Context, _ string, _ []string) ([]string, string, error) {
		calls++
		return []string{"episodeCount"}, "synthetic-model", nil
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	request := func(handler http.Handler, token string) *httptest.ResponseRecorder {
		t.Helper()
		body := `{"question":"How long?","animeIds":["10000000-0000-4000-8000-000000000001"]}`
		req := httptest.NewRequest(http.MethodPost, "/api/v1/analysis/catalog/assisted", strings.NewReader(body))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		return res
	}
	assertResponse := func(res *httptest.ResponseRecorder, status int) {
		t.Helper()
		if res.Code != status || (status == 200 && !strings.Contains(res.Body.String(), `"model":"synthetic-model"`)) {
			t.Fatalf("status=%d want=%d body=%s", res.Code, status, res.Body)
		}
	}

	auth := httpapi.NewPostgresRouterWithAnalyst(logger, db, nil, nil, selector)
	assertResponse(request(auth, ""), 401)
	assertResponse(request(auth, account.Token), 403)
	if calls != 0 {
		t.Fatalf("unauthorized requests reached the provider: %d", calls)
	}
	verifyAccount(t, db, account.Token)

	minute := func() time.Time {
		t.Helper()
		var value time.Time
		if err := owner.QueryRow(ctx, `SELECT date_trunc('minute', statement_timestamp())`).Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	globalUsage := func() int {
		t.Helper()
		var requests int
		if err := owner.QueryRow(ctx, `SELECT requests FROM catalog_analysis_global_budget`).Scan(&requests); err != nil {
			t.Fatal(err)
		}
		return requests
	}
	// The production policy legitimately resets at each database minute.
	// Judge same-window behavior only when the server observed one window
	// throughout the sequence. Retrying resets only this disposable fixture.
	var tested bool
	for attempt := 0; attempt < 3; attempt++ {
		if _, err := owner.Exec(ctx, `DELETE FROM catalog_analysis_owner_budget;
			UPDATE catalog_analysis_global_budget SET window_start='-infinity', requests=0`); err != nil {
			t.Fatal(err)
		}
		calls = 0
		metrics := &httpapi.RequestMetrics{}
		first := metrics.Wrap(httpapi.NewPostgresRouterWithAnalyst(logger, db, nil, nil, selector))
		second := metrics.Wrap(httpapi.NewPostgresRouterWithAnalyst(logger, db, nil, nil, selector))
		start := minute()
		firstWindow := []*httptest.ResponseRecorder{
			request(first, account.Token), request(second, account.Token),
			request(first, account.Token), request(second, account.Token),
		}
		global := globalUsage()
		exported, err := db.ExportAccount(ctx, other.Token)
		if err != nil || string(exported.Data["analysisUsage"]) != "[]" {
			t.Fatalf("foreign budget was visible: %s %v", exported.Data["analysisUsage"], err)
		}
		if _, err := owner.Exec(ctx, `UPDATE catalog_analysis_global_budget SET requests=11`); err != nil {
			t.Fatal(err)
		}
		lastAllowed := request(second, other.Token)
		deploymentDenied := request(first, other.Token)
		if end := minute(); !start.Equal(end) {
			t.Log("database minute changed during quota assertions; retrying isolated sequence")
			continue
		}
		for i, status := range []int{200, 200, 200, 429} {
			assertResponse(firstWindow[i], status)
		}
		if global != 3 {
			t.Fatalf("denied owner consumed global usage: %d", global)
		}
		assertResponse(lastAllowed, 200)
		assertResponse(deploymentDenied, 429)
		if calls != 4 {
			t.Fatalf("provider calls = %d, want 4", calls)
		}
		scrape := httptest.NewRecorder()
		metrics.Handler().ServeHTTP(scrape, httptest.NewRequest(http.MethodGet, "/metrics", nil))
		for _, want := range []string{
			`anime_assisted_analysis_outcomes_total{outcome="provider_returned"} 4`,
			`anime_assisted_analysis_outcomes_total{outcome="owner_budget_limit"} 1`,
			`anime_assisted_analysis_outcomes_total{outcome="deployment_budget_limit"} 1`,
		} {
			if !strings.Contains(scrape.Body.String(), want+"\n") {
				t.Fatalf("assisted metrics omitted %q", want)
			}
		}

		// Record both budgets as exhausted in a past window and exercise
		// the next request through the real clock and restricted router.
		if _, err := owner.Exec(ctx, `UPDATE catalog_analysis_global_budget SET window_start=window_start-interval '1 minute';
			UPDATE catalog_analysis_owner_budget SET window_start=window_start-interval '1 minute'`); err != nil {
			t.Fatal(err)
		}
		assertResponse(request(first, account.Token), 200)
		if got := globalUsage(); got != 1 {
			t.Fatalf("rollover did not reset deployment usage: %d", got)
		}
		if calls != 5 {
			t.Fatalf("rollover did not permit exactly one more provider call: %d", calls)
		}
		tested = true
		break
	}
	if !tested {
		t.Fatal("could not observe one stable database minute for quota assertions")
	}

	exported, err := db.ExportAccount(ctx, other.Token)
	if err != nil || !strings.Contains(string(exported.Data["analysisUsage"]), other.User.ID) {
		t.Fatalf("own usage missing from export: %v", err)
	}
	if err := db.DeleteAccount(ctx, other.Token, "synthetic-analyst-password"); err != nil {
		t.Fatal(err)
	}
	var rows int
	if err := owner.QueryRow(ctx, `SELECT count(*) FROM catalog_analysis_owner_budget WHERE user_id=$1`, other.User.ID).Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("usage leaked after account deletion: %d %v", rows, err)
	}
}
