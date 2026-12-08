package postgres_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/platform/catalogsync"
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
