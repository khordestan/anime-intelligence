package postgres_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
	"github.com/khordestan/anime-intelligence/internal/platform/catalogsync"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

func TestSecondaryDateReviewDoesNotPublish(t *testing.T) {
	db, owner, _, _ := testDB(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Microsecond)
	const citation = "https://example.test/secondary/report"
	const primaryRef = "https://example.test/primary/episode"
	const date = "2022-09-13"
	total := 10
	queueExec(t, owner, `INSERT INTO data_sources(provider_key,display_name,enabled,policy_url) VALUES('date-primary','Primary',true,'https://example.test/primary'),('date-secondary','Secondary',true,'https://example.test/policy')`)
	primary := feed.Title{ExternalID: "primary-id", Title: "Synthetic reviewed installment", MediaType: "ONA", Status: "FINISHED", EpisodeCount: &total, ConfirmedEpisodeDates: []feed.ConfirmedEpisodeDate{{Number: 1, Date: date, Reference: primaryRef}, {Number: 2, Date: "2022-09-14", Reference: primaryRef}}}
	_, err := catalogsync.Import(ctx, owner, feed.Snapshot{Version: 1, ObservedAt: now, Provider: "date-primary", Titles: []feed.Title{primary}}, now)
	if err != nil {
		t.Fatal(err)
	}
	var id string
	if err := owner.QueryRow(ctx, `SELECT anime_id::text FROM anime_external_ids WHERE provider='date-primary' AND external_id='primary-id'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	queueExec(t, owner, `INSERT INTO anime_external_ids(anime_id,provider,external_id) VALUES($1,'date-secondary','secondary-id')`, id)
	secondary := feed.Title{ExternalID: "secondary-id", Title: "Ignored secondary label", MediaType: "UNKNOWN", Status: "UNKNOWN"}
	for n := 1; n <= 10; n++ {
		secondary.ConfirmedEpisodeDates = append(secondary.ConfirmedEpisodeDates, feed.ConfirmedEpisodeDate{Number: n, Date: date, Reference: citation})
	}
	s := feed.Snapshot{Version: 1, ObservedAt: now, Provider: "date-secondary", Titles: []feed.Title{secondary}}
	var previous catalogsync.SecondaryDateReview
	for i := 0; i < 2; i++ {
		review, err := catalogsync.ReviewSecondaryDates(ctx, owner, s, now, id, citation)
		if err != nil || len(review.Comparisons) != 10 || review.PrimaryProvider != "date-primary" || review.Provider != "date-secondary" || review.AnimeID != id {
			t.Fatal(review, err)
		}
		for j, row := range review.Comparisons {
			want := "missing_primary"
			if j < 2 {
				want = []string{"agreement", "conflict"}[j]
				if row.Primary == nil || *row.Primary != primary.ConfirmedEpisodeDates[j] {
					t.Fatal(row)
				}
			} else if row.Primary != nil {
				t.Fatal(row)
			}
			if row.Outcome != want || row.Proposed != secondary.ConfirmedEpisodeDates[j] {
				t.Fatal(row)
			}
		}
		if i == 1 && !reflect.DeepEqual(previous, review) {
			t.Fatal("replay changed comparison")
		}
		previous = review
	}
	for _, check := range []struct {
		id, ref string
		want    error
	}{{"10000000-0000-4000-8000-000000000001", citation, catalogsync.ErrConflict}, {id, primaryRef, feed.ErrInvalid}} {
		if _, err := catalogsync.ReviewSecondaryDates(ctx, owner, s, now, check.id, check.ref); !errors.Is(err, check.want) {
			t.Fatal(err)
		}
	}
	s.Titles[0].Episodes = []feed.Episode{{Number: 1, Track: "SUB", ReleasedAt: &now}}
	if _, err := catalogsync.ReviewSecondaryDates(ctx, owner, s, now, id, citation); !errors.Is(err, feed.ErrInvalid) {
		t.Fatal("accepted timed rows", err)
	}
	s.Titles[0].Episodes = nil
	s.Titles[0].ExternalID = "unmapped"
	if _, err := catalogsync.ReviewSecondaryDates(ctx, owner, s, now, id, citation); !errors.Is(err, catalogsync.ErrConflict) {
		t.Fatal("accepted unmapped title", err)
	}
	s.Titles[0].ExternalID = secondary.ExternalID
	s.Titles[0].ConfirmedEpisodeDates[9].Number = 11
	if _, err := catalogsync.ReviewSecondaryDates(ctx, owner, s, now, id, citation); !errors.Is(err, catalogsync.ErrConflict) {
		t.Fatal(err)
	}
	s.Titles[0].ConfirmedEpisodeDates[9].Number = 10
	queueExec(t, owner, `UPDATE data_sources SET enabled=false WHERE provider_key='date-secondary'`)
	if _, err := catalogsync.ReviewSecondaryDates(ctx, owner, s, now, id, citation); !errors.Is(err, catalogsync.ErrSource) {
		t.Fatal(err)
	}
	router := httpapi.NewPostgresRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/anime/"+id+"/details", nil))
	var detail store.CatalogDetails
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &detail) != nil || detail.Provider != "date-primary" || len(detail.ConfirmedEpisodeDates) != 2 || detail.ConfirmedEpisodeDates[1].Date != "2022-09-14" || len(detail.Episodes) != 0 || detail.Anime.Title != primary.Title {
		t.Fatal(w.Code, w.Body)
	}
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest("POST", "/api/v1/analysis/catalog", strings.NewReader(`{"animeIds":["`+id+`"],"topics":["confirmedReleases"]}`)))
	if w.Code != 200 || !strings.Contains(w.Body.String(), primaryRef) || strings.Contains(w.Body.String(), citation) {
		t.Fatal(w.Code, w.Body)
	}
	var sideEffects int
	if err := owner.QueryRow(ctx, `SELECT (SELECT count(*) FROM domain_events)+(SELECT count(*) FROM notifications)+(SELECT count(*) FROM release_email_jobs)+(SELECT count(*) FROM airing_schedule)+(SELECT count(*) FROM catalog_sync_state w JOIN data_sources s ON s.id=w.source_id WHERE s.provider_key='date-secondary')`).Scan(&sideEffects); err != nil || sideEffects != 0 {
		t.Fatal("unexpected side effects", sideEffects, err)
	}
}
