package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

type previewCoverageCounts struct {
	Editions               int `json:"editions"`
	WithMetadataSource     int `json:"withMetadataSource"`
	WithReleaseYear        int `json:"withReleaseYear"`
	EpisodeFormats         int `json:"episodeFormatEditions"`
	KnownEpisodeTotals     int `json:"withKnownEpisodeTotal"`
	WithGenres             int `json:"withGenres"`
	WithReviewedStyles     int `json:"withReviewedStyles"`
	WithHistoricalDays     int `json:"withHistoricalBroadcastDays"`
	HistoricalDays         int `json:"historicalBroadcastDays"`
	WithPremierePlans      int `json:"withRecordedPremierePlans"`
	WithTimedConfirmations int `json:"withTimedConfirmations"`
	TimedConfirmations     int `json:"timedConfirmations"`
}

func (c *previewCoverageCounts) observe(d store.CatalogDetails) (missingEpisodeTotal bool) {
	c.Editions++
	if d.Provider != "" {
		c.WithMetadataSource++
	}
	if d.Anime.ReleaseYear > 0 {
		c.WithReleaseYear++
	}
	switch d.Anime.MediaType {
	case "TV", "OVA", "ONA", "SPECIAL":
		c.EpisodeFormats++
		if d.Anime.EpisodeCountKnown {
			c.KnownEpisodeTotals++
		} else {
			missingEpisodeTotal = true
		}
	}
	if len(d.Genres) > 0 {
		c.WithGenres++
	}
	if len(d.CuratedFeatures) > 0 {
		c.WithReviewedStyles++
	}
	if len(d.ConfirmedEpisodeDates) > 0 {
		c.WithHistoricalDays++
		c.HistoricalDays += len(d.ConfirmedEpisodeDates)
	}
	if d.PremierePlan != nil {
		c.WithPremierePlans++
	}
	timed := 0
	for _, episode := range d.Episodes {
		if episode.ReleasedAt != nil {
			timed++
		}
	}
	if timed > 0 {
		c.WithTimedConfirmations++
		c.TimedConfirmations += timed
	}
	return missingEpisodeTotal
}

// Sweep the same anonymous, paginated catalog and exact details used by the
// dashboard. The report is a denominator for this fresh offline fixture only.
func TestFreshPreviewCatalogCoverageAudit(t *testing.T) {
	if os.Getenv("LOCAL_PREVIEW_INTEGRATION") != "1" {
		t.Skip("requires disposable PostgreSQL 17 tools")
	}
	t.Chdir("../..")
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
	get := func(path string, value any) {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), value) != nil {
			t.Fatalf("anonymous catalog read failed: %d", w.Code)
		}
	}

	var databaseEditions int
	if err := admin.QueryRow(ctx, "SELECT count(*) FROM anime").Scan(&databaseEditions); err != nil || databaseEditions < 1 {
		t.Fatal("could not count the disposable seed independently")
	}
	report := struct {
		Fixture               string                            `json:"fixture"`
		PublicEditions        int                               `json:"publicEditions"`
		Synthetic             previewCoverageCounts             `json:"synthetic"`
		Real                  previewCoverageCounts             `json:"realWorks"`
		ByFormat              map[string]*previewCoverageCounts `json:"realWorksByFormat"`
		UnknownTotalsByStatus map[string]int                    `json:"realEpisodeFormatsUnknownTotalByStatus"`
	}{
		Fixture:               "fresh-offline-local-preview",
		ByFormat:              make(map[string]*previewCoverageCounts),
		UnknownTotalsByStatus: make(map[string]int),
	}
	const pageSize = 17
	seenIDs, seenCursors := make(map[string]bool), make(map[string]bool)
	for cursor := "start"; cursor != ""; {
		if seenCursors[cursor] {
			t.Fatal("the public catalog repeated a cursor")
		}
		seenCursors[cursor] = true
		var page struct {
			Items      []store.Anime
			NextCursor string
		}
		query := url.Values{"limit": {"17"}, "cursor": {cursor}}
		get("/api/v1/anime?"+query.Encode(), &page)
		if len(page.Items) > pageSize || (len(page.Items) == 0 && page.NextCursor != "") {
			t.Fatal("invalid public catalog page size")
		}
		for _, row := range page.Items {
			if row.ID == "" || seenIDs[row.ID] || len(seenIDs) == databaseEditions {
				t.Fatal("catalog pagination returned duplicate or unexpected edition IDs")
			}
			seenIDs[row.ID] = true
			var detail store.CatalogDetails
			get("/api/v1/anime/"+url.PathEscape(row.ID)+"/details", &detail)
			if detail.Anime.ID != row.ID || detail.Anime.Title != row.Title || detail.Anime.MediaType != row.MediaType ||
				detail.Anime.Status != row.Status || detail.Anime.ReleaseYear != row.ReleaseYear ||
				detail.Anime.EpisodeCountKnown != row.EpisodeCountKnown || detail.Anime.EpisodeCount != row.EpisodeCount {
				t.Fatal("catalog pagination and exact details disagree on identity or audited metadata")
			}
			if detail.Provider == demoProvider {
				report.Synthetic.observe(detail)
			} else {
				if report.Real.observe(detail) {
					report.UnknownTotalsByStatus[row.Status]++
				}
				group := report.ByFormat[row.MediaType]
				if group == nil {
					group = &previewCoverageCounts{}
					report.ByFormat[row.MediaType] = group
				}
				group.observe(detail)
			}
		}
		cursor = page.NextCursor
	}
	report.PublicEditions = len(seenIDs)
	if report.PublicEditions != databaseEditions || report.Real.Editions+report.Synthetic.Editions != databaseEditions ||
		report.Synthetic.Editions != 2 || report.Real.Editions < 1 {
		t.Fatal("public pagination did not cover the fresh seed exactly")
	}
	if report.Real.TimedConfirmations != 0 || report.Synthetic.TimedConfirmations != 0 {
		t.Fatal("the fresh preview reported timed release confirmations")
	}
	var outbound int
	if err := admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM airing_schedule) + (SELECT count(*) FROM domain_events)
	    + (SELECT count(*) FROM notifications) + (SELECT count(*) FROM release_email_jobs)
	    + (SELECT count(*) FROM release_push_subscriptions) + (SELECT count(*) FROM catalog_fetch_jobs)`).Scan(&outbound); err != nil || outbound != 0 {
		t.Fatal("the fresh catalog audit created scheduling, delivery or provider work")
	}
	result, err := json.Marshal(report)
	if err != nil {
		t.Fatal("could not encode fresh preview audit")
	}
	t.Logf("public catalog coverage: %s", result)
}
