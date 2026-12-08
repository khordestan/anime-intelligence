package postgres_test

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/khordestan/anime-intelligence/internal/platform/catalogidentity"
	"github.com/khordestan/anime-intelligence/internal/platform/postgres"
)

func TestReviewedReleaseRetractionPreservesHistoryAndFencesDelivery(t *testing.T) {
	db, owner, _, runtimeDSN := testDB(t)
	ctx := context.Background()
	reviewer := connectMergeReviewer(t, owner, runtimeDSN)
	originalOwner, err := db.Register(ctx, "release-history@example.test", "synthetic-release-history-password")
	if err != nil {
		t.Fatal(err)
	}
	futureOwner, err := db.Register(ctx, "release-retraction@example.test", "synthetic-release-retraction-password")
	if err != nil {
		t.Fatal(err)
	}
	const anime = "30000000-0000-4000-8000-000000000330"
	const survivor = "30000000-0000-4000-8000-000000000333"
	const mapping = "30000000-0000-4000-8000-000000000334"
	queueExec(t, owner, "INSERT INTO anime(id,canonical_title) VALUES($1,'Synthetic duplicate'),($2,'Synthetic duplicate')", anime, survivor)
	const event = "30000000-0000-4000-8000-000000000331"
	const revision = "30000000-0000-4000-8000-000000000332"
	const reference = "https://example.test/review/release-retraction"
	for _, token := range []string{originalOwner.Token, futureOwner.Token} {
		verifyAccount(t, db, token)
		if ok, err := db.Repository(token).Follow(ctx, anime, "SUB"); err != nil || !ok {
			t.Fatalf("fixture follow: %t %v", ok, err)
		}
	}
	now := time.Now().UTC().Truncate(time.Second)
	released := now.Add(-time.Hour)
	revised := now.Add(-time.Minute)
	queueExec(t, owner, "UPDATE user_follows SET created_at=$1 WHERE anime_id=$2", released.Add(-time.Hour), anime)
	queueExec(t, owner, `INSERT INTO data_sources(provider_key,display_name,enabled,policy_url)
		VALUES('synthetic-release-retraction','Synthetic source',true,'https://example.test/policy')`)
	queueExec(t, owner, `INSERT INTO anime_external_ids(id,anime_id,provider,external_id)
		VALUES($2,$1,'synthetic-release-retraction','synthetic-original')`, anime, mapping)
	queueExec(t, owner, `INSERT INTO airing_schedule(id,anime_id,episode_number,release_track,actual_released_at,schedule_status,source_id,revision)
		SELECT rows.id,$1,101,'SUB',rows.released,'RELEASED',d.id,rows.revision
		FROM data_sources d CROSS JOIN (VALUES
			(gen_random_uuid(),$2::timestamptz,1),($3::uuid,$4::timestamptz,2)
		) rows(id,released,revision) WHERE d.provider_key='synthetic-release-retraction'`, anime, released, revision, revised)
	eventKey := fmt.Sprintf("episode:%x", sha256.Sum256([]byte(fmt.Sprintf(`["EPISODE_RELEASED","%s",101,"SUB"]`, anime))))
	queueExec(t, owner, `INSERT INTO domain_events(id,event_key,event_type,aggregate_type,aggregate_id,payload,occurred_at)
		VALUES($1,$2,'EPISODE_RELEASED','ANIME',$3,jsonb_build_object('number',101,'track','SUB','releasedAt',$4::timestamptz),$4)`,
		event, eventKey, anime, released)

	history := db.Repository(originalOwner.Token)
	future := db.Repository(futureOwner.Token)
	before, err := history.NotificationHistory(ctx, "")
	if err != nil || len(before.Items) != 1 || before.Items[0].Retracted {
		t.Fatalf("original notice: %+v %v", before, err)
	}
	notice := before.Items[0]
	if _, err := history.ReadNotification(ctx, notice.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := future.SetReleaseEmailConsent(ctx, true); err != nil {
		t.Fatal(err)
	}
	sender, subscription := syntheticMergePush(t)
	if _, err := future.RegisterPush(ctx, sender, subscription); err != nil {
		t.Fatal(err)
	}
	queueExec(t, owner, "UPDATE users SET release_email_since=$2 WHERE id=$1", futureOwner.User.ID, released.Add(-time.Hour))
	queueExec(t, owner, "UPDATE release_push_subscriptions SET created_at=$2 WHERE user_id=$1", futureOwner.User.ID, released.Add(-time.Hour))

	review := func(expected string, apply bool) (string, *string, error) {
		t.Helper()
		var digest string
		var id *string
		err := reviewer.QueryRow(ctx, `SELECT review_digest,retraction_id::text
			FROM public.review_episode_release_retraction($1,$2,$3,$4,$5)`,
			event, revision, reference, expected, apply).Scan(&digest, &id)
		return digest, id, err
	}
	if _, err := reviewer.Exec(ctx, "SELECT payload FROM domain_events"); err == nil {
		t.Fatal("reviewer has direct event payload access")
	}
	candidate := func(wantPending bool) {
		t.Helper()
		var eventID, revisionID, provider string
		var pending bool
		var published, newRelease time.Time
		err := reviewer.QueryRow(ctx, `SELECT event_id::text,revision_id::text,provider,
			pending_delivery,published_at,revised_release_at
			FROM public.list_episode_release_retraction_candidates($1,NULL)`, anime).
			Scan(&eventID, &revisionID, &provider, &pending, &published, &newRelease)
		if err != nil || eventID != event || revisionID != revision ||
			provider != "synthetic-release-retraction" || pending != wantPending ||
			!published.Equal(released) || !newRelease.Equal(revised) {
			t.Fatalf("candidate listing: event=%q revision=%q provider=%s pending=%t err=%v",
				eventID, revisionID, provider, pending, err)
		}
	}
	candidate(false)
	var remaining int
	if err := reviewer.QueryRow(ctx, `SELECT count(*) FROM public.list_episode_release_retraction_candidates($1,$2)`,
		anime, event).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatalf("candidate cursor: count=%d err=%v", remaining, err)
	}
	assertUnresolvedReleaseConflicts := func(first, second string, want int64) {
		t.Helper()
		var source, target pgtype.UUID
		if err := source.Scan(first); err != nil {
			t.Fatal(err)
		}
		if err := target.Scan(second); err != nil {
			t.Fatal(err)
		}
		report, err := catalogidentity.InspectMergeImpact(ctx, owner, source, target)
		if err != nil {
			t.Fatal(err)
		}
		if first == survivor && !slices.Contains(report.ReleaseEvents,
			catalogidentity.MergeImpactReleaseEvent{Kind: "EPISODE_RELEASE_RETRACTED", SourceRetained: 1}) {
			t.Fatalf("retraction explicitly kept by the merge was omitted or counted twice: %+v", report.ReleaseEvents)
		}
		for _, conflict := range report.Conflicts {
			if conflict.Kind == "published_releases_with_revised_confirmation" {
				if conflict.Count != want {
					t.Fatalf("release conflicts: got %d, want %d", conflict.Count, want)
				}
				return
			}
		}
		t.Fatal("merge impact omitted the release conflict count")
	}
	assertUnresolvedReleaseConflicts(anime, survivor, 1)

	digest, id, err := review("", false)
	if err != nil || id != nil || len(digest) != 64 {
		t.Fatalf("preview: digest=%q id=%v err=%v", digest, id, err)
	}
	queueExec(t, owner, "UPDATE release_email_jobs SET event_id=$2 WHERE user_id=$1", futureOwner.User.ID, event)
	candidate(true)
	if _, _, err := review(digest, true); err == nil || !strings.Contains(err.Error(), "pending delivery") {
		t.Fatalf("pending job accepted: %v", err)
	}
	queueExec(t, owner, "UPDATE release_email_jobs SET event_id=NULL WHERE user_id=$1", futureOwner.User.ID)
	queueExec(t, owner, "UPDATE airing_schedule SET last_verified_at=$2 WHERE id=$1", revision, now)
	if _, _, err := review(digest, true); err == nil || !strings.Contains(err.Error(), "changed since review") {
		t.Fatalf("stale revision accepted: %v", err)
	}
	digest, _, err = review("", false)
	if err != nil {
		t.Fatal(err)
	}
	digest, applied, err := review(digest, true)
	if err != nil || applied == nil {
		t.Fatalf("apply: digest=%q id=%v err=%v", digest, applied, err)
	}
	if _, replayed, err := review(digest, true); err != nil || replayed == nil || *replayed != *applied {
		t.Fatalf("replay: id=%v err=%v", replayed, err)
	}

	if err := reviewer.QueryRow(ctx, `SELECT count(*) FROM public.list_episode_release_retraction_candidates($1,NULL)`,
		anime).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatalf("applied retraction remains listed: count=%d err=%v", remaining, err)
	}

	assertUnresolvedReleaseConflicts(anime, survivor, 0)

	after, err := history.FilterNotificationHistoryByKind(ctx, "", false, "release")
	if err != nil || len(after.Items) != 1 || after.Items[0].ID != notice.ID || !after.Items[0].Retracted ||
		after.Items[0].Body != notice.Body || after.Items[0].ReadAt == nil ||
		after.Items[0].Provider != "synthetic-release-retraction" || after.Items[0].RevisedReleaseAt == nil ||
		!after.Items[0].RevisedReleaseAt.Equal(revised) {
		t.Fatalf("history changed: %+v %v", after, err)
	}
	if page, err := future.NotificationHistory(ctx, ""); err != nil || len(page.Items) != 0 {
		t.Fatalf("retracted notice was materialized: %+v %v", page, err)
	}
	if claim, err := db.ClaimReleaseEmail(ctx); err != nil || claim != nil {
		t.Fatalf("retracted email was claimed: %v %v", claim, err)
	}
	if claim, err := db.ClaimPush(ctx, sender); err != nil || claim != nil {
		t.Fatalf("retracted push was claimed: %v %v", claim, err)
	}

	for _, query := range []string{
		"INSERT INTO notifications(user_id,event_id,channel,title,body) VALUES($1,$2,'IN_APP','Synthetic old delivery','')",
		"UPDATE release_email_jobs SET event_id=$2 WHERE user_id=$1",
		"UPDATE release_push_subscriptions SET event_id=$2 WHERE user_id=$1",
	} {
		tag, err := owner.Exec(ctx, query, futureOwner.User.ID, event)
		if err != nil || tag.RowsAffected() != 0 {
			t.Fatalf("legacy delivery write was accepted: %v %v", tag, err)
		}
	}

	merge := func(expected string, apply bool) (string, error) {
		t.Helper()
		var digest string
		var events, schedules []string
		err := reviewer.QueryRow(ctx, `SELECT schedule_digest,ARRAY(SELECT unnest(event_ids)::text),
			ARRAY(SELECT unnest(schedule_ids)::text) FROM public.review_catalog_retracted_release_merge(
				$1,$2,ARRAY[$3::text::uuid],$4,'https://example.test/review/retracted-release-merge',$5)`,
			anime, survivor, mapping, expected, apply).Scan(&digest, &events, &schedules)
		if err == nil && (!slices.Equal(events, []string{event, *applied}) || len(schedules) != 2 || schedules[1] != revision) {
			t.Fatalf("merge review changed the retained records: %v %v", events, schedules)
		}
		return digest, err
	}
	if _, err := merge("", false); err == nil || !strings.Contains(err.Error(), "dependent records") {
		t.Fatalf("private follows did not block merge preview: %v", err)
	}
	for _, repo := range []*postgres.Repository{history, future} {
		if removed, err := repo.Unfollow(ctx, anime); err != nil || !removed {
			t.Fatalf("reconcile fixture follow: %t %v", removed, err)
		}
	}
	mergeDigest, err := merge("", false)
	if err != nil {
		t.Fatal(err)
	}
	queueExec(t, owner, `UPDATE airing_schedule SET last_verified_at=$2 WHERE id=$1`, revision, now.Add(time.Second))
	if _, err := merge(mergeDigest, true); err == nil || !strings.Contains(err.Error(), "changed since review") {
		t.Fatalf("stale merge accepted: %v", err)
	}
	mergeDigest, err = merge("", false)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if got, err := merge(mergeDigest, true); err != nil || got != mergeDigest {
			t.Fatalf("merge or replay: %q %v", got, err)
		}
	}
	const unrelated = "10000000-0000-4000-8000-000000000001"
	assertUnresolvedReleaseConflicts(survivor, unrelated, 0)

	after, err = history.NotificationHistory(ctx, "")
	if err != nil || len(after.Items) != 1 || after.Items[0].ID != notice.ID ||
		!after.Items[0].Retracted || after.Items[0].AnimeID != survivor ||
		after.Items[0].RevisedReleaseAt == nil || !after.Items[0].RevisedReleaseAt.Equal(revised) {
		t.Fatalf("notice lost history or redirect: %+v %v", after, err)
	}
	schedules, err := db.Repository("").CatalogScheduleHistory(ctx, anime, 101, "SUB", 0)
	if err != nil || len(schedules.Items) != 2 || schedules.Items[0].ReleasedAt == nil ||
		!schedules.Items[0].ReleasedAt.Equal(revised) {
		t.Fatalf("schedule history lost the revised confirmation: %+v %v", schedules, err)
	}

	rollback, err := os.ReadFile("../../../migrations/000063_review_episode_release_retraction.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, string(rollback)); err == nil || !strings.Contains(err.Error(), "refusing to remove") {
		t.Fatalf("rollback could discard active retraction history: %v", err)
	}
}

func TestReleaseRetractionMigrationRollbackAndReapply(t *testing.T) {
	_, owner, _, _ := testDB(t)
	ctx := context.Background()
	for _, direction := range []string{"down", "up"} {
		migration, err := os.ReadFile("../../../migrations/000063_review_episode_release_retraction." + direction + ".sql")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := owner.Exec(ctx, string(migration)); err != nil {
			t.Fatalf("migration %s: %v", direction, err)
		}
	}
	var triggers int
	if err := owner.QueryRow(ctx, `SELECT count(*) FROM pg_trigger
		WHERE tgname IN ('suppress_retracted_episode_notification','suppress_retracted_episode_email','suppress_retracted_episode_push')`).
		Scan(&triggers); err != nil || triggers != 3 {
		t.Fatalf("delivery guards after reapply: %d %v", triggers, err)
	}
}

func TestRetractedReleaseMergeMigrationRollbackAndReapply(t *testing.T) {
	testSideStoryMigrationRollbackAndReapply(t, "000064_retain_retracted_release", "includes_release_retraction")
}
