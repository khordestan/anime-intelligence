package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

const maxAuditedEditions = 2000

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
	YearPlans              int `json:"recordedYearPlans"`
	MonthPlans             int `json:"recordedMonthPlans"`
	DayPlans               int `json:"recordedDayPlans"`
	Predictions            int `json:"timedPredictions"`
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
		switch len(d.PremierePlan.Period) {
		case 4:
			c.YearPlans++
		case 7:
			c.MonthPlans++
		case 10:
			c.DayPlans++
		}
	}
	timed := 0
	for _, episode := range d.Episodes {
		if episode.ReleasedAt != nil {
			timed++
		} else if episode.ScheduledAt != nil {
			c.Predictions++
		}
	}
	if timed > 0 {
		c.WithTimedConfirmations++
		c.TimedConfirmations += timed
	}
	return missingEpisodeTotal
}

type previewCatalogReport struct {
	Scope                 string                            `json:"scope"`
	PublicEditions        int                               `json:"publicEditions"`
	Synthetic             previewCoverageCounts             `json:"synthetic"`
	Real                  previewCoverageCounts             `json:"realWorks"`
	ByFormat              map[string]*previewCoverageCounts `json:"realWorksByFormat"`
	UnknownTotalsByStatus map[string]int                    `json:"realEpisodeFormatsUnknownTotalByStatus"`
}

func auditPreviewCatalog(ctx context.Context, output io.Writer, port, expected int) error {
	if port < 1024 || port >= 65536 || expected < 0 || expected > maxAuditedEditions {
		return errors.New("choose a local API port from 1024 through 65535 and an expected edition count between 0 and 2000")
	}
	return withPreviewReadAPI(ctx, port, func(get previewRead) error {
		report, err := collectPreviewCatalog(get, expected)
		if err != nil {
			return err
		}
		return json.NewEncoder(output).Encode(report)
	})
}

type previewRead func(string, any) error

// Both audit commands use the same bounded anonymous transport. They do
// not start the preview or read any operator settings or database state.
func withPreviewReadAPI(ctx context.Context, port int, check func(previewRead) error) error {
	if port < 1024 || port >= 65536 {
		return errors.New("choose a local API port from 1024 through 65535")
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	// The audit runs against a separately started loopback preview. Never
	// use proxy configuration, redirects, cookies or bearer credentials.
	transport := &http.Transport{}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 4 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	origin := "http://127.0.0.1:" + strconv.Itoa(port)
	get := func(path string, value any) error {
		const maxBody = 4 << 20
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, origin+path, nil)
		if err != nil {
			return errors.New("could not form local preview audit request")
		}
		resp, err := client.Do(req)
		if err != nil {
			return errors.New("could not reach the local preview API")
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("local preview request returned HTTP %d", resp.StatusCode)
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
		if err != nil || len(body) > maxBody || json.Unmarshal(body, value) != nil {
			return errors.New("local preview returned invalid or oversized JSON")
		}
		return nil
	}
	var ready struct{ Status, Storage string }
	if err := get("/readyz", &ready); err != nil {
		return err
	}
	if ready.Status != "ok" || ready.Storage != "postgresql" {
		return errors.New("catalog audit requires the running PostgreSQL preview API")
	}
	return check(get)
}

// Collect the same exact anonymous view the dashboard uses. Do not output
// a receipt for an incomplete traversal or conflicting catalog snapshot.
func collectPreviewCatalog(get func(string, any) error, expected int) (previewCatalogReport, error) {
	out := previewCatalogReport{
		Scope: "local-postgresql-public-catalog", ByFormat: make(map[string]*previewCoverageCounts),
		UnknownTotalsByStatus: make(map[string]int),
	}
	const pageSize = 17
	seenIDs, seenCursors := make(map[string]bool), make(map[string]bool)
	for cursor := "start"; cursor != ""; {
		if len(cursor) > 1024 || seenCursors[cursor] {
			return previewCatalogReport{}, errors.New("public catalog returned an invalid or repeated cursor")
		}
		seenCursors[cursor] = true
		var page struct {
			Items      []store.Anime
			NextCursor string
		}
		query := url.Values{"limit": {strconv.Itoa(pageSize)}, "cursor": {cursor}}
		if err := get("/api/v1/anime?"+query.Encode(), &page); err != nil {
			return previewCatalogReport{}, err
		}
		if len(page.Items) > pageSize || (len(page.Items) == 0 && page.NextCursor != "") {
			return previewCatalogReport{}, errors.New("public catalog returned an invalid page size")
		}
		for _, row := range page.Items {
			var id pgtype.UUID
			if len(row.ID) != 36 || id.Scan(row.ID) != nil || !id.Valid || row.Title == "" || !validAuditGroup(row.MediaType, row.Status) ||
				seenIDs[id.String()] || len(seenIDs) >= maxAuditedEditions || (expected != 0 && len(seenIDs) >= expected) {
				return previewCatalogReport{}, errors.New("public catalog returned a duplicate, invalid or unexpected edition")
			}
			seenIDs[id.String()] = true
			var detail store.CatalogDetails
			if err := get("/api/v1/anime/"+id.String()+"/details", &detail); err != nil {
				return previewCatalogReport{}, err
			}
			if detail.Anime.ID != row.ID || detail.Anime.Title != row.Title || detail.Anime.MediaType != row.MediaType ||
				detail.Anime.Status != row.Status || detail.Anime.ReleaseYear != row.ReleaseYear ||
				detail.Anime.EpisodeCountKnown != row.EpisodeCountKnown || detail.Anime.EpisodeCount != row.EpisodeCount {
				return previewCatalogReport{}, errors.New("public catalog list and exact details disagree")
			}
			if detail.PremierePlan != nil && !detail.PremierePlan.ValidFor(row.Status, row.ReleaseYear) {
				return previewCatalogReport{}, errors.New("public catalog returned an invalid title premiere plan")
			}
			if detail.Provider == demoProvider {
				out.Synthetic.observe(detail)
				continue
			}
			if out.Real.observe(detail) {
				out.UnknownTotalsByStatus[row.Status]++
			}
			group := out.ByFormat[row.MediaType]
			if group == nil {
				group = &previewCoverageCounts{}
				out.ByFormat[row.MediaType] = group
			}
			group.observe(detail)
		}
		cursor = page.NextCursor
	}
	out.PublicEditions = len(seenIDs)
	if out.PublicEditions == 0 || (expected != 0 && out.PublicEditions != expected) {
		return previewCatalogReport{}, errors.New("public catalog count does not match the expected nonempty scope")
	}
	return out, nil
}

// The receipt's grouping keys are fixed public enums, not title text or
// arbitrary provider labels.
func validAuditGroup(format, status string) bool {
	switch format {
	case "TV", "MOVIE", "ONA", "OVA", "SPECIAL", "MUSIC", "UNKNOWN":
	default:
		return false
	}
	switch status {
	case "UNKNOWN", "ANNOUNCED", "RELEASING", "FINISHED", "CANCELLED", "HIATUS":
		return true
	}
	return false
}
