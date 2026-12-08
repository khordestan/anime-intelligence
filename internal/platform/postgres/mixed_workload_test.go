package postgres_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/platform/postgres"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

func TestConcurrentDashboardWorkload(t *testing.T) {
	t.Run("smoke", func(t *testing.T) { runConcurrentDashboardWorkload(t, 8, 4, 1000) })
	if os.Getenv("ANIME_LOAD_EXTENDED") == "1" {
		t.Run("extended", func(t *testing.T) { runConcurrentDashboardWorkload(t, 24, 8, 10000) })
	}
}

func runConcurrentDashboardWorkload(t *testing.T, owners, rounds, titles int) {
	db, admin, _, runtimeDSN := testDB(t)
	const title = "10000000-0000-4000-8000-000000000001"
	type account struct {
		token string
		entry store.Entry
	}

	setup := context.Background()
	if _, err := admin.Exec(setup, `INSERT INTO anime(id,canonical_title,media_type)
		SELECT ('20000000-0000-4000-8000-'||lpad(n::text,12,'0'))::uuid,
		       'Synthetic workload title '||n, 'TV'
		FROM generate_series(1,$1) n`, titles); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(setup, `WITH source AS (
		INSERT INTO data_sources(provider_key,display_name)
		VALUES ('synthetic-workload','Synthetic workload credits') RETURNING id
	)
	INSERT INTO catalog_metadata(anime_id,source_id,observed_at,payload)
	SELECT ('20000000-0000-4000-8000-'||lpad(n::text,12,'0'))::uuid, source.id, now(),
		jsonb_build_object('staffCredits',jsonb_build_array(jsonb_build_object(
			'name',CASE WHEN n%2=0 THEN 'Synthetic Sample Staff' ELSE 'Synthetic Sample Staff Decoy' END,
			'role','Director')))
	FROM generate_series(1,$1) n CROSS JOIN source`, titles); err != nil {
		t.Fatal(err)
	}
	// A later zero withdraws most positive histories. A still newer model
	// guess is not eligible and must not make those titles browsable again.
	if _, err := admin.Exec(setup, `INSERT INTO anime_feature_observations
	  (anime_id,feature_id,value,confidence,source_kind,evidence,observed_at)
	  SELECT ('20000000-0000-4000-8000-'||lpad(n::text,12,'0'))::uuid,
	    f.id,r.value,1,r.kind,'{"reference":"https://example.test/workload-style"}',now()-r.age
	  FROM generate_series(1,$1) n
	  JOIN anime_features f ON f.feature_key='power.leveling_outside_game'
	  CROSS JOIN (VALUES (1,'CURATED',interval '3 days'),(0,'CURATED',interval '2 days'),
	    (1,'MODEL',interval '1 day')) r(value,kind,age)
	  WHERE r.age=interval '3 days' OR n%3<>0`, titles); err != nil {
		t.Fatal(err)
	}
	type filterMode struct {
		query string
		label string
		staff bool
		style bool
	}
	modes := []filterMode{
		{},
		{"&staff=Synthetic+Sample+Staff", " (staff filter)", true, false},
		{"&style=Leveling+outside+a+game", " (reviewed style filter)", false, true},
		{"&staff=Synthetic+Sample+Staff&style=Leveling+outside+a+game", " (staff and reviewed style filters)", true, true},
	}
	expectedPages := make([][]string, len(modes))
	for i, mode := range modes {
		for n := 1; n <= titles; n++ {
			if (!mode.staff || n%2 == 0) && (!mode.style || n%3 == 0) {
				expectedPages[i] = append(expectedPages[i], "Synthetic workload title "+strconv.Itoa(n))
			}
		}
		slices.Sort(expectedPages[i])
		expectedPages[i] = expectedPages[i][:12]
	}
	accounts := make([]account, owners)
	for i := range accounts {
		session, err := db.Register(setup, fmt.Sprintf("mixed-%d@example.test", i), "synthetic-mixed-workload-password")
		if err != nil {
			t.Fatal(err)
		}
		verifyAccount(t, db, session.Token)
		entry, err := db.Repository(session.Token).Add(setup, title, "WATCHING", 0)
		if err != nil {
			t.Fatal(err)
		}
		accounts[i] = account{session.Token, entry}
	}

	replica, err := postgres.Open(setup, runtimeDSN)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(replica.Close)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	servers := []*httptest.Server{
		httptest.NewServer(httpapi.NewPostgresRouter(logger, db)),
		httptest.NewServer(httpapi.NewPostgresRouter(logger, replica)),
	}
	for _, server := range servers {
		t.Cleanup(server.Close)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	var sampleMu sync.Mutex
	samples := map[string][]time.Duration{}
	call := func(replicaIndex int, method, path, token, body string) (int, []byte, error) {
		started := time.Now()
		defer func() {
			elapsed := time.Since(started)
			route, query, _ := strings.Cut(path, "?")
			switch staff, style := strings.Contains(query, "&staff="), strings.Contains(query, "&style="); {
			case staff && style:
				route += modes[3].label
			case style:
				route += modes[2].label
			case staff:
				route += modes[1].label
			}
			sampleMu.Lock()
			samples[method+" "+route] = append(samples[method+" "+route], elapsed)
			sampleMu.Unlock()
		}()
		server := servers[replicaIndex]
		req, err := http.NewRequestWithContext(ctx, method, server.URL+path, strings.NewReader(body))
		if err != nil {
			return 0, nil, err
		}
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
	start := make(chan struct{})
	var clients sync.WaitGroup
	started := time.Now()
	for _, owner := range accounts {
		clients.Go(func() {
			<-start
			for count := range rounds {
				body := fmt.Sprintf(`{"entries":[{"id":%q,"expectedCycle":1,"expectedEpisodesWatched":%d}]}`, owner.entry.ID, count)
				var writes sync.WaitGroup
				var statuses [2]int
				for i := range statuses {
					writes.Go(func() {
						status, _, err := call(i, "PATCH", "/api/v1/tracker/bulk-progress", owner.token, body)
						if err != nil {
							t.Errorf("progress request: %v", err)
						}
						statuses[i] = status
					})
				}
				index := count % len(modes)
				search := "/api/v1/anime?q=Synthetic+workload+title&limit=12" + modes[index].query
				status, data, err := call(count%len(servers), "GET", search, "", "")
				var catalog struct{ Items []store.Anime }
				if err != nil || status != http.StatusOK || json.Unmarshal(data, &catalog) != nil || len(catalog.Items) != 12 {
					t.Errorf("catalog response%s status=%d items=%d error=%v", modes[index].label, status, len(catalog.Items), err)
				} else {
					got := make([]string, len(catalog.Items))
					for i, item := range catalog.Items {
						got[i] = item.Title
					}
					if !slices.Equal(got, expectedPages[index]) {
						t.Errorf("catalog page%s differed: got %v, want %v", modes[index].label, got, expectedPages[index])
					}
				}
				writes.Wait()
				if statuses != [2]int{http.StatusOK, http.StatusConflict} && statuses != [2]int{http.StatusConflict, http.StatusOK} {
					t.Errorf("expected one committed update and one conflict, got %v", statuses)
					return
				}
				status, data, err = call(1, "GET", "/api/v1/tracker", owner.token, "")
				var library struct{ Items []store.Entry }
				if err != nil || status != http.StatusOK || json.Unmarshal(data, &library) != nil || len(library.Items) != 1 || library.Items[0].ID != owner.entry.ID || library.Items[0].EpisodesWatched != count+1 {
					t.Errorf("private library check failed at episode %d: status=%d items=%d error=%v", count+1, status, len(library.Items), err)
					return
				}
			}
		})
	}
	close(start)
	clients.Wait()
	t.Logf("completed mixed workload in %v with %d owners, %d rounds and %d catalog titles",
		time.Since(started), owners, rounds, titles)
	routes := []struct {
		name  string
		count int
	}{
		{"GET /api/v1/tracker", owners * rounds},
		{"PATCH /api/v1/tracker/bulk-progress", 2 * owners * rounds},
	}
	for i, mode := range modes {
		n := owners * ((rounds + len(modes) - 1 - i) / len(modes))
		routes = append(routes, struct {
			name  string
			count int
		}{"GET /api/v1/anime" + mode.label, n})
	}
	for _, route := range routes {
		durations := samples[route.name]
		expected := route.count
		if len(durations) != expected {
			t.Errorf("%s recorded %d requests, expected %d", route.name, len(durations), expected)
			continue
		}
		slices.Sort(durations)
		t.Logf("%s: requests=%d p50=%v p95=%v", route.name, len(durations),
			durations[(50*len(durations)+99)/100-1], durations[(95*len(durations)+99)/100-1])
	}
}
