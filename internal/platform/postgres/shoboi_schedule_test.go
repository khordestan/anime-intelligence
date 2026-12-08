package postgres_test

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
	"github.com/khordestan/anime-intelligence/internal/platform/catalogsync"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
	"github.com/khordestan/anime-intelligence/internal/providers/shoboi"
)

func TestShoboiSchedulesKeepMetadataAndNeverPublish(t *testing.T) {
	db, owner, _, _ := testDB(t)
	ctx := context.Background()
	one, _, base := scopeFixture(t, owner)
	queueExec(t, owner, `INSERT INTO data_sources(provider_key,display_name,enabled,policy_url)
		VALUES('shoboi','Synthetic schedule source',true,'https://example.test/review')`)
	const payload = `<ProgLookupResponse><ProgItems><ProgItem id="700">
		<PID>700</PID><TID>900</TID><ChID>10</ChID><Count>29</Count><Revision>1</Revision><Flag>2</Flag><Deleted>0</Deleted>
		<StTime>2025-01-16 23:00:00</StTime><EdTime>2025-01-16 23:30:00</EdTime>
		</ProgItem></ProgItems><Result><Code>200</Code></Result></ProgLookupResponse>`
	review := shoboi.Review{TitleID: 900, ChannelID: 10, Title: "Synthetic secondary title", Season: 2, First: 29, Last: 38}
	s, err := shoboi.Convert(strings.NewReader(payload), review, base.Add(time.Hour), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	opts := catalogsync.ImportOptions{SchedulesOnly: true, Preview: true}
	if _, err := catalogsync.ImportWithOptions(ctx, owner, s, time.Now(), opts); !errors.Is(err, catalogsync.ErrConflict) {
		t.Fatalf("unmapped installment: %v", err)
	}
	queueExec(t, owner, `INSERT INTO anime_external_ids(anime_id,provider,external_id) VALUES($1,'shoboi','900')`, one)
	result, err := catalogsync.ImportWithOptions(ctx, owner, s, time.Now(), opts)
	if err != nil || !result.Preview || result.ScheduleRevisions != 1 || result.ReleaseEvents != 0 {
		t.Fatalf("preview: %+v %v", result, err)
	}
	opts.Preview = false
	for i, xml := range []string{payload, strings.ReplaceAll(strings.Replace(payload, "23:00", "22:00", 1), "23:30", "22:30")} {
		s, err = shoboi.Convert(strings.NewReader(xml), review, base.Add(time.Duration(i+1)*time.Hour), time.Now())
		if err != nil {
			t.Fatal(err)
		}
		result, err = catalogsync.ImportWithOptions(ctx, owner, s, time.Now(), opts)
		if err != nil || result.ScheduleRevisions != 1 || result.ReleaseEvents != 0 || result.ScheduleChangeEvents != 0 || result.SeasonAnnouncements != 0 {
			t.Fatalf("prediction revision: %+v %v", result, err)
		}
	}
	details, ok, err := db.Repository("").CatalogDetails(ctx, one)
	if err != nil || !ok || details.Anime.Title != "Synthetic Authoritative One" || details.Provider != "scope-primary" ||
		details.Anime.EpisodeCount != 12 || len(details.Episodes) != 1 || details.Episodes[0].Provider != "shoboi" ||
		details.Episodes[0].Number != 1 || details.Episodes[0].Track != "UNKNOWN" || details.Episodes[0].Revision != 2 ||
		details.Episodes[0].ReleasedAt != nil || details.Episodes[0].ScheduledAt == nil ||
		details.Episodes[0].ScheduledAt.UTC().Format(time.RFC3339) != "2025-01-16T13:00:00Z" {
		t.Fatalf("details or latest prediction: %+v %v", details, err)
	}
	var emitted int
	if err := owner.QueryRow(ctx, "SELECT count(*) FROM domain_events").Scan(&emitted); err != nil || emitted != 0 {
		t.Fatalf("schedule-only feed emitted events: %d %v", emitted, err)
	}
}

func TestShoboiSplitInstallment(t *testing.T) {
	db, owner, _, _ := testDB(t)
	ctx := context.Background()
	one, two, base := scopeFixture(t, owner)
	first, last := 12, 10
	primary := feed.Snapshot{Version: 1, Provider: "scope-primary", ObservedAt: base.Add(time.Minute), Titles: []feed.Title{
		{ExternalID: "one", Title: "Synthetic Part One", SeasonNumber: 3, PartNumber: 1, MediaType: "TV", Status: "FINISHED", EpisodeCount: &first},
		{ExternalID: "two", Title: "Synthetic Part Two", SeasonNumber: 3, PartNumber: 2, MediaType: "TV", Status: "FINISHED", EpisodeCount: &last},
	}}
	if _, err := catalogsync.Import(ctx, owner, primary, time.Now()); err != nil {
		t.Fatal(err)
	}
	queueExec(t, owner, `INSERT INTO data_sources(provider_key,display_name,enabled,policy_url) VALUES('shoboi','Synthetic',true,'https://example.test/review')`)
	queueExec(t, owner, `INSERT INTO anime_external_ids(anime_id,provider,external_id) VALUES($1,'shoboi','900')`, one)
	// Only the split numbering (38–49 and 50–59) follows the checked-in publisher evidence.
	const xml = `<ProgLookupResponse><ProgItems><ProgItem id="700"><PID>700</PID><TID>900</TID><ChID>10</ChID><Count>50</Count><Revision>1</Revision><Flag>2</Flag><Deleted>0</Deleted><StTime>2025-01-16 23:00:00</StTime><EdTime>2025-01-16 23:30:00</EdTime></ProgItem></ProgItems><Result><Code>200</Code></Result></ProgLookupResponse>`
	review := shoboi.Review{TitleID: 900, ChannelID: 10, Title: "Synthetic schedule", Season: 3, Part: 2, First: 50, Last: 59}
	s, err := shoboi.Convert(strings.NewReader(xml), review, base.Add(time.Hour), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	opts := catalogsync.ImportOptions{SchedulesOnly: true}
	for _, preview := range []bool{false, true} {
		opts.Preview = preview
		if result, err := catalogsync.ImportWithOptions(ctx, owner, s, time.Now(), opts); !errors.Is(err, catalogsync.ErrConflict) {
			t.Fatalf("wrong part preview=%v: %+v %v", preview, result, err)
		}
	}
	var touched bool
	if err := owner.QueryRow(ctx, `SELECT EXISTS(SELECT FROM airing_schedule) OR EXISTS(SELECT FROM catalog_schedule_observations) OR EXISTS(SELECT FROM catalog_sync_state c JOIN data_sources d ON d.id=c.source_id WHERE d.provider_key='shoboi')`).Scan(&touched); err != nil || touched {
		t.Fatalf("rejected import persisted: %v %v", touched, err)
	}
	queueExec(t, owner, `UPDATE anime_external_ids SET anime_id=$1 WHERE provider='shoboi' AND external_id='900'`, two)
	opts.Preview = false
	result, err := catalogsync.ImportWithOptions(ctx, owner, s, time.Now(), opts)
	if err != nil || result.ScheduleRevisions != 1 || result.ReleaseEvents != 0 || result.ScheduleChangeEvents != 0 {
		t.Fatalf("corrected mapping: %+v %v", result, err)
	}
	// With an established baseline, even a newer observation on the same part
	// cannot supersede it if the reviewed season contradicts the mapped season.
	review.Season++
	wrongSeason, err := shoboi.Convert(strings.NewReader(strings.Replace(xml, "23:00:00", "22:00:00", 1)), review, base.Add(2*time.Hour), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = catalogsync.ImportWithOptions(ctx, owner, wrongSeason, time.Now(), opts); !errors.Is(err, catalogsync.ErrConflict) {
		t.Fatalf("wrong season: %v", err)
	}
	var highWater, baseline time.Time
	if err = owner.QueryRow(ctx, `SELECT c.observed_at,o.observed_at FROM data_sources d
 JOIN catalog_sync_state c ON c.source_id=d.id JOIN catalog_schedule_observations o ON o.source_id=d.id
 WHERE d.provider_key='shoboi' AND o.anime_id=$1`, two).Scan(&highWater, &baseline); err != nil || !highWater.Equal(s.ObservedAt) || !baseline.Equal(s.ObservedAt) {
		t.Fatalf("rejection advanced observation: %v %v %v", highWater, baseline, err)
	}
	handler := httpapi.NewPostgresRouter(slog.Default(), db)
	account, err := db.Register(ctx, "split@example.test", "synthetic-split-password")
	if err != nil {
		t.Fatal(err)
	}
	verifyAccount(t, db, account.Token)
	for _, id := range []string{one, two} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/anime/"+id+"/details", nil)
		req.Header.Set("Authorization", "Bearer "+account.Token)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		var details store.CatalogDetails
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &details) != nil {
			t.Fatalf("details %d %s", rec.Code, rec.Body.String())
		}
		if id == one && len(details.Episodes) != 0 {
			t.Fatal("wrong installment prediction", details.Episodes)
		}
		if id == two && (len(details.Episodes) != 1 || details.Episodes[0].Revision != 1 || details.Episodes[0].Provider != "shoboi" || details.Episodes[0].Number != 1 || details.Episodes[0].Track != "UNKNOWN" || details.Episodes[0].ReleasedAt != nil || details.Episodes[0].ScheduledAt == nil) {
			t.Fatal("incorrect prediction", details.Episodes)
		}
	}
	if err := owner.QueryRow(ctx, `SELECT EXISTS(SELECT FROM domain_events) OR EXISTS(SELECT FROM notifications) OR EXISTS(SELECT FROM release_email_jobs)`).Scan(&touched); err != nil || touched {
		t.Fatalf("prediction produced release effects: %v %v", touched, err)
	}
	// An independent schedule source can subsequently confirm that local
	// episode. Follow each installment separately before the synthetic release.
	other, err := db.Register(ctx, "part-one@example.test", "synthetic-split-password")
	if err != nil {
		t.Fatal(err)
	}
	verifyAccount(t, db, other.Token)
	for token, id := range map[string]string{other.Token: one, account.Token: two} {
		if ok, err := db.Repository(token).Follow(ctx, id, "SUB"); err != nil || !ok {
			t.Fatalf("follow: %v %v", ok, err)
		}
	}
	released := time.Now().UTC().Truncate(time.Microsecond)
	confirmation := scopeSnapshot("scope-secondary", "two", base.Add(3*time.Hour))
	if _, err = catalogsync.ImportWithOptions(ctx, owner, confirmation, time.Now(), opts); err != nil {
		t.Fatal(err)
	}
	confirmation.Titles[0].Episodes = []feed.Episode{{Number: 1, Track: "SUB", ReleasedAt: &released}}
	for revision := 0; revision < 2; revision++ {
		confirmation.ObservedAt = released.Add(time.Duration(revision+1) * time.Minute)
		result, err := catalogsync.ImportWithOptions(ctx, owner, confirmation, confirmation.ObservedAt, opts)
		if err != nil || result.ReleaseEvents != 1-revision {
			t.Fatalf("confirmation: %+v %v", result, err)
		}
		for token, want := range map[string]int{other.Token: 0, account.Token: 1} {
			page, err := db.Repository(token).NotificationHistory(ctx, "")
			if err != nil || len(page.Items) != want || page.Materialization == nil || page.Materialization.Created != want*(1-revision) {
				t.Fatalf("notices: %+v %v", page, err)
			}
			if want == 1 && page.Items[0].Body != "Synthetic Part Two · Episode 1 (SUB)" {
				t.Fatal(page.Items[0])
			}
		}
	}

}
