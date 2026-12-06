package postgres_test

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/platform/catalogsync"
	"github.com/khordestan/anime-intelligence/internal/platform/postgres"
)

func TestReviewedReleaseMergeRetainsMultipleRetractions(t *testing.T) {
	testReviewedReleaseMergeRetainsMultipleRetractions(t, false)
}

func TestReviewedReleaseMergeRetainsMetadataAndMultipleRetractions(t *testing.T) {
	testReviewedReleaseMergeRetainsMultipleRetractions(t, true)
}

func testReviewedReleaseMergeRetainsMultipleRetractions(t *testing.T, withMetadata bool) {
	t.Helper()
	owner, writer, _, runtimeDSN := queuedDB(t)
	ctx := context.Background()
	db, err := postgres.Open(ctx, runtimeDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	reviewer := connectMergeReviewer(t, owner, runtimeDSN)
	const retired = "30000000-0000-4000-8000-000000000341"
	const survivor = "30000000-0000-4000-8000-000000000342"
	const mapping = "30000000-0000-4000-8000-000000000343"
	queueExec(t, owner, "INSERT INTO anime(id,canonical_title) VALUES($1,'Synthetic duplicate'),($2,'Synthetic duplicate')", retired, survivor)
	queueExec(t, owner, `INSERT INTO data_sources(provider_key,display_name,enabled,policy_url)
		VALUES('synthetic-release-bundle','Synthetic source',true,'https://example.test/policy')`)
	queueExec(t, owner, `INSERT INTO anime_external_ids(id,anime_id,provider,external_id)
		VALUES($1,$2,'synthetic-release-bundle','synthetic-original')`, mapping, retired)
	now := time.Now().UTC().Truncate(time.Second)
	for _, track := range []string{"SUB", "DUB"} {
		var event, revision string
		first, latest := now.Add(-time.Hour), now.Add(-time.Minute)
		if track == "DUB" {
			first, latest = first.Add(-time.Hour), latest.Add(-time.Minute)
		}
		queueExec(t, owner, `INSERT INTO airing_schedule(anime_id,episode_number,release_track,actual_released_at,schedule_status,source_id)
			SELECT $1,1,$2,$3,'RELEASED',id FROM data_sources WHERE provider_key='synthetic-release-bundle'`,
			retired, track, first)
		if err := owner.QueryRow(ctx, `INSERT INTO airing_schedule(anime_id,episode_number,release_track,actual_released_at,schedule_status,source_id,revision)
			SELECT $1,1,$2,$3,'RELEASED',id,2 FROM data_sources WHERE provider_key='synthetic-release-bundle'
			RETURNING id::text`, retired, track, latest).Scan(&revision); err != nil {
			t.Fatal(err)
		}
		key := fmt.Sprintf("episode:%x", sha256.Sum256([]byte(fmt.Sprintf(`["EPISODE_RELEASED","%s",1,"%s"]`, retired, track))))
		if err := owner.QueryRow(ctx, `INSERT INTO domain_events(event_key,event_type,aggregate_type,aggregate_id,payload,occurred_at)
			VALUES($1,'EPISODE_RELEASED','ANIME',$2,jsonb_build_object('number',1,'track',$3::text,'releasedAt',$4::timestamptz),$4)
			RETURNING id::text`, key, retired, track, first).Scan(&event); err != nil {
			t.Fatal(err)
		}
		var digest string
		if err := reviewer.QueryRow(ctx, `SELECT review_digest FROM public.review_episode_release_retraction(
			$1,$2,'https://example.test/review/bundled-retraction','',false)`, event, revision).Scan(&digest); err != nil {
			t.Fatal(err)
		}
		queueExec(t, reviewer, `SELECT retraction_id FROM public.review_episode_release_retraction(
			$1,$2,'https://example.test/review/bundled-retraction',$3,true)`, event, revision, digest)
	}
	queueExec(t, owner, `INSERT INTO airing_schedule(anime_id,episode_number,release_track,scheduled_at,schedule_status,source_id)
		SELECT $1,2,'SUB',$2,'SCHEDULED',id FROM data_sources WHERE provider_key='synthetic-release-bundle'`, retired, now.Add(time.Hour))

	if withMetadata {
		queueExec(t, owner, `INSERT INTO airing_schedule(anime_id,episode_number,release_track,scheduled_at,schedule_status,source_id,revision)
			SELECT $1,2,'SUB',$2,'SCHEDULED',id,2 FROM data_sources WHERE provider_key='synthetic-release-bundle'`,
			retired, now.Add(2*time.Hour))
		queueExec(t, owner, `INSERT INTO domain_events(event_key,event_type,aggregate_type,aggregate_id,payload)
			VALUES('schedule:'||$1::uuid||':2:SUB:2','SCHEDULE_CHANGED','ANIME',$1,
				jsonb_build_object('number',2,'track','SUB','revision',2,'provider','synthetic-release-bundle',
					'previousSchedule',$2::timestamptz,'currentSchedule',$3::timestamptz,'direction','LATER'))`,
			retired, now.Add(time.Hour), now.Add(2*time.Hour))
	}

	if withMetadata {
		for _, table := range []string{"catalog_base_metadata", "catalog_metadata"} {
			queueExec(t, owner, `INSERT INTO `+table+`(anime_id,source_id,observed_at,payload)
				SELECT $1,id,$2,jsonb_build_object('externalId','synthetic-original','episodes',jsonb_build_array(
					jsonb_build_object('number',2,'track','SUB','scheduledAt',$3::timestamptz)))
				FROM data_sources WHERE provider_key='synthetic-release-bundle'`, retired, now, now.Add(time.Hour))
		}
	}

	review := func(expected string, apply bool) (string, error) {
		t.Helper()
		var digest string
		var events, schedules []string
		err := reviewer.QueryRow(ctx, `SELECT schedule_digest,ARRAY(SELECT unnest(event_ids)::text),
			ARRAY(SELECT unnest(schedule_ids)::text) FROM public.review_catalog_retracted_release_merge(
				$1,$2,ARRAY[$3::text::uuid],$4,'https://example.test/review/retraction-bundle',$5,$6)`,
			retired, survivor, mapping, expected, apply, withMetadata).Scan(&digest, &events, &schedules)
		wantEvents, wantSchedules := 4, 5
		if withMetadata {
			wantEvents, wantSchedules = 6, 8
		}
		if err == nil && (len(events) != wantEvents || len(schedules) != wantSchedules) {
			t.Fatalf("review missed events or revisions: %v %v", events, schedules)
		}
		return digest, err
	}
	if withMetadata {
		queueExec(t, owner, `INSERT INTO airing_schedule(anime_id,episode_number,release_track,scheduled_at,schedule_status,source_id)
			SELECT $1,3,'SUB',$2,'SCHEDULED',id FROM data_sources WHERE provider_key='synthetic-release-bundle'`,
			retired, now.Add(-time.Hour))
		delay := catalogsync.ReviewedDelay{
			Provider: "synthetic-release-bundle", ExternalID: "synthetic-original", AnimeID: retired,
			Episode: 3, Track: "SUB", ExpectedRevision: 1, ObservedAt: now.Add(-2 * time.Hour),
			Reference: "https://example.test/review/bundled-delay?episode=3&track=sub",
		}
		if result, err := catalogsync.PublishReviewedDelay(ctx, writer, delay, delay.ObservedAt, true); err != nil || !result.Published {
			t.Fatalf("issue a reviewed delay: %+v %v", result, err)
		}
		if _, err := review("", false); err == nil || !strings.Contains(err.Error(), "unrelated published events") {
			t.Fatalf("delay without subsequent confirmation accepted: %v", err)
		}
		queueExec(t, owner, `INSERT INTO airing_schedule(anime_id,episode_number,release_track,actual_released_at,schedule_status,source_id,revision)
			SELECT $1,3,'SUB',$2,'RELEASED',id,2 FROM data_sources WHERE provider_key='synthetic-release-bundle'`,
			retired, now.Add(-time.Minute))

		const changeDirection = `UPDATE domain_events SET payload=jsonb_set(payload,'{direction}',to_jsonb($2::text))
			WHERE aggregate_id=$1 AND event_type='SCHEDULE_CHANGED'`
		queueExec(t, owner, changeDirection, retired, "EARLIER")
		if _, err := review("", false); err == nil || !strings.Contains(err.Error(), "unrelated published events") {
			t.Fatalf("schedule change with inconsistent direction accepted: %v", err)
		}
		queueExec(t, owner, changeDirection, retired, "LATER")
	}

	digest, err := review("", false)
	if err != nil {
		t.Fatal(err)
	}
	queueExec(t, owner, `INSERT INTO domain_events(event_key,event_type,aggregate_type,aggregate_id,payload)
		VALUES('synthetic-unrelated-bundle-event','SEASON_ANNOUNCED','ANIME',$1,'{}')`, retired)
	if _, err := review(digest, true); err == nil || !strings.Contains(err.Error(), "unrelated published events") {
		t.Fatalf("unrelated event accepted: %v", err)
	}
	queueExec(t, owner, "DELETE FROM domain_events WHERE event_key='synthetic-unrelated-bundle-event'")
	if withMetadata {
		queueExec(t, owner, "UPDATE catalog_base_metadata SET observed_at=$2 WHERE anime_id=$1", retired, now.Add(time.Second))
		queueExec(t, owner, "UPDATE catalog_metadata SET observed_at=$2 WHERE anime_id=$1", retired, now.Add(time.Second))
		if _, err := review(digest, true); err == nil || !strings.Contains(err.Error(), "changed since review") {
			t.Fatalf("changed metadata accepted: %v", err)
		}
		digest, err = review("", false)
		if err != nil {
			t.Fatal(err)
		}
	}

	for range 2 {
		if got, err := review(digest, true); err != nil || got != digest {
			t.Fatalf("apply or replay: %q %v", got, err)
		}
	}
	for track, revised := range map[string]time.Time{"SUB": now.Add(-time.Minute), "DUB": now.Add(-2 * time.Minute)} {
		history, err := db.Repository("").CatalogScheduleHistory(ctx, retired, 1, track, 0)
		if err != nil || len(history.Items) != 2 || history.Items[0].ReleasedAt == nil || !history.Items[0].ReleasedAt.Equal(revised) {
			t.Fatalf("%s history: %+v %v", track, history, err)
		}
	}
	if withMetadata {
		var retained int
		err := owner.QueryRow(ctx, `SELECT count(*) FROM anime_redirects r JOIN domain_events e ON e.id=ANY(r.retained_release_event_ids)
			WHERE r.retired_id=$1 AND r.anime_id=$2 AND e.aggregate_id=$1
			AND e.event_type IN ('SCHEDULE_CHANGED','EPISODE_DELAY_REPORTED')`,
			retired, survivor).Scan(&retained)
		if err != nil || retained != 2 {
			t.Fatalf("schedule or delay notice lost its reviewed redirect: retained=%d err=%v", retained, err)
		}
		rollback, err := os.ReadFile("../../../migrations/000069_retain_delay_notices_with_retractions.down.sql")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := owner.Exec(ctx, string(rollback)); err == nil || !strings.Contains(err.Error(), "refusing to discard") {
			t.Fatalf("rollback could discard a recorded delay notice: %v", err)
		}
	}

	if withMetadata {
		for _, table := range []string{"catalog_base_metadata", "catalog_metadata"} {
			var found bool
			if err := owner.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM `+table+`
				WHERE anime_id=$1 AND payload->>'externalId'='synthetic-original' AND observed_at=$2)`,
				survivor, now.Add(time.Second)).Scan(&found); err != nil || !found {
				t.Fatalf("metadata missing on surviving title in %s: %v", table, err)
			}
		}
		rollback, err := os.ReadFile("../../../migrations/000067_retain_retracted_release_metadata.down.sql")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := owner.Exec(ctx, string(rollback)); err == nil || !strings.Contains(err.Error(), "refusing to discard") {
			t.Fatalf("rollback could discard a recorded metadata transfer: %v", err)
		}
	}

	rollback, err := os.ReadFile("../../../migrations/000066_retain_release_retraction_bundles.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, string(rollback)); err == nil || !strings.Contains(err.Error(), "refusing to discard") {
		t.Fatalf("rollback could discard a recorded release bundle: %v", err)
	}
}
