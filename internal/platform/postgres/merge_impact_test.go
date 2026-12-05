package postgres_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/khordestan/anime-intelligence/internal/platform/catalogidentity"
)

func TestCanonicalMergeImpactCountsRLSReferencesWithoutDisclosingOwners(t *testing.T) {
	db, owner, _, runtimeDSN := testDB(t)
	ctx := context.Background()
	const a = "10000000-0000-4000-8000-000000000001"
	const b = "10000000-0000-4000-8000-000000000002"
	var from, to pgtype.UUID
	if from.Scan(a) != nil || to.Scan(b) != nil {
		t.Fatal("invalid fixture IDs")
	}
	session, err := db.Register(ctx, "merge-impact@example.test", "synthetic-merge-impact-password")
	if err != nil {
		t.Fatal(err)
	}
	verifyAccount(t, db, session.Token)
	for _, title := range []string{a, b} {
		repo := db.Repository(session.Token)
		if _, err := repo.Add(ctx, title, "PLANNING", 0); err != nil {
			t.Fatal(err)
		}
		if ok, err := repo.Follow(ctx, title, "SUB"); err != nil || !ok {
			t.Fatalf("follow: %t %v", ok, err)
		}
	}
	matching, err := db.Register(ctx, "matching-merge-impact@example.test", "synthetic-matching-impact-password")
	if err != nil {
		t.Fatal(err)
	}
	queueExec(t, owner, `INSERT INTO discovery_title_feedback(user_id,anime_id,direction) VALUES
		($1,$3,1),($1,$4,-1),($2,$3,1),($2,$4,1)`, session.User.ID, matching.User.ID, a, b)
	queueExec(t, owner, `INSERT INTO personal_match_dismissals(user_id,anime_id) VALUES
		($1,$3),($1,$4),($2,$3)`, session.User.ID, matching.User.ID, a, b)
	queueExec(t, owner, `UPDATE user_follows SET release_track='DUB',schedule_notices_since=created_at
		WHERE user_id=$1 AND anime_id=$2`, session.User.ID, b)
	queueExec(t, owner, `INSERT INTO user_follows(user_id,anime_id,follow_scope) VALUES
		($1,$2,'ANIME'),($1,$3,'FRANCHISE')`, matching.User.ID, a, b)
	queueExec(t, owner, `UPDATE user_anime SET notes=CASE WHEN anime_id=$2 THEN 'Synthetic source note' ELSE 'Synthetic target note' END
		WHERE user_id=$1 AND anime_id IN ($2,$3)`, session.User.ID, a, b)
	queueExec(t, owner, `INSERT INTO user_ratings(user_id,anime_id,scope,season_key,score) VALUES
		($1,$2,'SERIES',NULL,2),($1,$3,'SERIES',NULL,4),
		($1,$2,'SEASON','S1',3),($1,$3,'SEASON','S1',5)`, session.User.ID, a, b)
	queueExec(t, owner, `UPDATE watch_progress SET episodes_watched=1,
		watched_episode_numbers=CASE WHEN anime_id=$2 THEN ARRAY[1] ELSE ARRAY[2] END
		WHERE user_id=$1 AND anime_id IN ($2,$3)`, session.User.ID, a, b)
	queueExec(t, owner, `UPDATE user_anime SET watch_status='WATCHING',
		watch_cycle=CASE WHEN anime_id=$2 THEN 2 ELSE 3 END
		WHERE user_id=$1 AND anime_id IN ($2,$3)`, session.User.ID, a, b)
	queueExec(t, owner, `UPDATE user_anime SET watch_status='ON_HOLD' WHERE user_id=$1 AND anime_id=$2`, session.User.ID, b)
	queueExec(t, owner, `INSERT INTO watch_cycles(user_id,anime_id,cycle_number,episodes_watched) VALUES
		($1,$2,1,1),($1,$3,1,1),($1,$3,2,1)`, session.User.ID, a, b)
	queueExec(t, owner, `INSERT INTO anime_relations(source_anime_id,target_anime_id,relation_type) VALUES
		($1,$2,'SEQUEL'),($1,'10000000-0000-4000-8000-000000000003','SEQUEL'),
		($2,'10000000-0000-4000-8000-000000000003','PREQUEL'),
		($1,'10000000-0000-4000-8000-000000000003','SIDE_STORY'),
		($2,'10000000-0000-4000-8000-000000000003','SIDE_STORY'),
		($1,'10000000-0000-4000-8000-000000000004','SEQUEL'),
		('10000000-0000-4000-8000-000000000004',$2,'PREQUEL'),
		('10000000-0000-4000-8000-000000000004',$1,'SUMMARY'),
		('10000000-0000-4000-8000-000000000004',$2,'SUMMARY')`, a, b)
	queueExec(t, owner, `INSERT INTO catalog_continuity_retractions(prequel_id,sequel_id,removed_relation_ids,review_reference)
		VALUES ($1,'10000000-0000-4000-8000-000000000003',ARRAY[gen_random_uuid()],'synthetic retraction'),
		       ('10000000-0000-4000-8000-000000000004',$1,ARRAY[gen_random_uuid()],'synthetic reverse retraction')`, b)
	queueExec(t, owner, `INSERT INTO domain_events(id,event_key,event_type,aggregate_type,aggregate_id,payload)
		VALUES('30000000-0000-4000-8000-000000000010','synthetic-merge-review','EPISODE_RELEASED','ANIME',$1,'{}')`, a)
	queueExec(t, owner, `INSERT INTO notifications(user_id,event_id,title,body)
		VALUES($1,'30000000-0000-4000-8000-000000000010','Synthetic notice','Synthetic watch history')`, session.User.ID)

	const previous = "30000000-0000-4000-8000-000000000011"
	const originalCancellation = "30000000-0000-4000-8000-000000000012"
	queueExec(t, owner, `INSERT INTO domain_events(id,event_key,event_type,aggregate_type,aggregate_id,payload) VALUES
		($1,'synthetic-original-cancellation','TITLE_CANCELLED','ANIME',$2,'{"reviewNote":"Synthetic release payload"}'),
		(gen_random_uuid(),'synthetic-current-correction','TITLE_CANCELLATION_CORRECTED','ANIME',$3,'{}'),
		(gen_random_uuid(),'synthetic-unreviewed-old-event','SEASON_ANNOUNCED','ANIME',$2,'{}')`, originalCancellation, previous, b)
	queueExec(t, owner, `INSERT INTO anime_redirects(retired_id,anime_id,transferred_mapping_ids,review_reference,
		metadata_digest,retained_cancellation_event_id)
		VALUES($1,$2,ARRAY[]::uuid[],'Synthetic release review',repeat('a',64),$3)`, previous, b, originalCancellation)

	queueExec(t, owner, `INSERT INTO data_sources(provider_key,display_name)
		VALUES ('synthetic-merge-provider','Synthetic merge provider'), ('synthetic-other-provider','Synthetic other provider')`)
	queueExec(t, owner, `INSERT INTO anime_external_ids(anime_id,provider,external_id)
		VALUES ($1,'synthetic-merge-provider','synthetic-source'), ($2,'synthetic-merge-provider','synthetic-target')`, a, b)
	queueExec(t, owner, `INSERT INTO catalog_base_metadata(anime_id,source_id,observed_at,payload)
		SELECT entries.anime_id::uuid, s.id, now(), entries.payload::jsonb
		FROM (VALUES
		  ('10000000-0000-4000-8000-000000000003','synthetic-merge-provider',
		   '{"relations":[{"externalId":"synthetic-source","type":"SIDE_STORY"},{"externalId":"synthetic-source","type":"SUMMARY"},{"externalId":"synthetic-target","type":"SEQUEL"}]}'),
		  ('10000000-0000-4000-8000-000000000004','synthetic-other-provider',
		   '{"relations":[{"externalId":"synthetic-source","type":"SIDE_STORY"}]}')
		) AS entries(anime_id,provider,payload)
		JOIN data_sources s ON s.provider_key=entries.provider`)
	queueExec(t, owner, `UPDATE anime SET episode_count=0,release_year=NULL WHERE id=$1`, a)
	queueExec(t, owner, `UPDATE anime SET episode_count=NULL,release_year=2026 WHERE id=$1`, b)

	queueExec(t, owner, `INSERT INTO airing_schedule(anime_id,episode_number,release_track,scheduled_at,actual_released_at,revision)
		VALUES ($1,1,'SUB','2025-01-01','2025-01-02',1),
		       ($1,1,'SUB','2025-01-03','2025-01-04',2),
		       ($2,1,'SUB','2025-01-02','2025-01-04',1),
		       ($1,2,'DUB',NULL,'2025-01-05',1),
		       ($2,2,'DUB','2025-01-08','2025-01-06',1),
		       ($1,3,'SUB',NULL,'2025-01-07',1),
		       ($1,3,'SUB',NULL,NULL,2),
		       ($2,3,'SUB',NULL,'2025-01-09',1),
		       ($1,4,'SUB','2025-01-01',NULL,1),
		       ($2,4,'DUB','2025-01-02',NULL,1)`, a, b)

	queueExec(t, owner, `UPDATE airing_schedule SET source_id=s.id
		FROM data_sources s
		WHERE episode_number=1 AND release_track='SUB' AND revision=(
			CASE WHEN anime_id=$1 THEN 2 ELSE 1 END
		) AND anime_id IN ($1,$2) AND s.provider_key=(
			CASE WHEN anime_id=$1 THEN 'synthetic-merge-provider' ELSE 'synthetic-other-provider' END
		)`, a, b)

	queueExec(t, owner, `INSERT INTO domain_events(event_key,event_type,aggregate_type,aggregate_id,payload,occurred_at) VALUES
		('synthetic-revised-confirmation','EPISODE_RELEASED','ANIME',$1,'{"number":1,"track":"SUB"}','2025-01-02'),
		('synthetic-missing-confirmation','EPISODE_RELEASED','ANIME',$1,'{"number":3,"track":"SUB"}','2025-01-07'),
		('synthetic-current-confirmation','EPISODE_RELEASED','ANIME',$2,'{"number":2,"track":"DUB"}','2025-01-06'),
		('synthetic-legacy-confirmation','EPISODE_RELEASED','ANIME',$2,'{"number":"legacy","track":"DUB"}','2025-01-06')`, a, b)

	report, err := catalogidentity.InspectMergeImpact(ctx, owner, from, to)
	if err != nil {
		t.Fatal(err)
	}
	expectedEvents := []catalogidentity.MergeImpactReleaseEvent{
		{Kind: "EPISODE_RELEASED", SourceDirect: 3, TargetDirect: 2},
		{Kind: "TITLE_CANCELLATION_CORRECTED", TargetDirect: 1},
		{Kind: "TITLE_CANCELLED", TargetRetained: 1},
	}
	if !slices.Equal(report.ReleaseEvents, expectedEvents) {
		t.Fatalf("release effects: got %+v, want %+v", report.ReleaseEvents, expectedEvents)
	}
	counts := map[string][2]int64{}
	for _, item := range report.References {
		counts[item.Dependency] = [2]int64{item.Source, item.Target}
	}
	for dependency, expected := range map[string][2]int64{
		"public.user_anime.anime_id": {1, 1}, "public.user_follows.anime_id": {2, 2},
		"public.anime_relations.source_anime_id": {4, 2}, "public.anime_relations.target_anime_id": {1, 3},
		"public.domain_events.aggregate_id (ANIME)": {3, 3}, "public.notifications.event_id": {1, 0},
		"public.catalog_base_metadata (provider relation claim)": {2, 1},
		"public.discovery_title_feedback.anime_id":               {2, 2}, "public.personal_match_dismissals.anime_id": {2, 1},
	} {
		if got, ok := counts[dependency]; !ok || got != expected {
			t.Errorf("%s: got %v, want %v", dependency, got, expected)
		}
	}
	conflicts := map[string]int64{}
	for _, conflict := range report.Conflicts {
		conflicts[conflict.Kind] = conflict.Count
	}
	for _, kind := range []string{"owners_tracking_both", "overlapping_follow_scope", "links_becoming_self_references", "conflicting_schedule_predictions", "conflicting_confirmed_release_times", "conflicting_schedule_authorities", "continuity_paths_becoming_cycles", "owners_with_conflicting_tracker_notes", "owners_with_conflicting_ratings", "owners_with_conflicting_exact_progress", "owners_with_conflicting_watch_status", "owners_with_different_current_watch_cycles", "overlapping_archived_watch_cycles", "incoming_relation_collisions", "outgoing_relation_collisions", "equivalent_continuity_links", "equivalent_side_story_links", "continuity_links_matching_target_retractions"} {
		if conflicts[kind] != 1 {
			t.Errorf("%s: got %d conflicts, want 1", kind, conflicts[kind])
		}
	}
	for _, kind := range []string{
		"published_releases_with_revised_confirmation",
		"published_releases_without_latest_confirmation",
		"owners_with_conflicting_follow_track",
		"owners_with_conflicting_follow_schedule_consent",
		"owners_with_different_follow_scopes",
		"owners_with_opposing_discovery_reactions",
		"owners_with_matching_discovery_reactions",
		"owners_hiding_both_titles",
	} {
		if conflicts[kind] != 1 {
			t.Errorf("%s: got %d overlaps, want 1", kind, conflicts[kind])
		}
	}
	queueExec(t, owner, `UPDATE anime_relations SET source_id=(SELECT id FROM data_sources WHERE provider_key='synthetic-merge-provider')
		WHERE source_anime_id=$1 AND relation_type='SIDE_STORY'`, b)
	queueExec(t, owner, `UPDATE watch_progress
		SET watched_episode_numbers=CASE WHEN anime_id=$2 THEN watched_episode_numbers END,
		    total_episodes=CASE WHEN anime_id=$2 THEN 12 ELSE 24 END
		WHERE user_id=$1 AND anime_id IN ($2,$3)`, session.User.ID, a, b)
	changedReport, err := catalogidentity.InspectMergeImpact(ctx, owner, from, to)
	if err != nil {
		t.Fatal(err)
	}
	changedConflicts := map[string]int64{}
	for _, conflict := range changedReport.Conflicts {
		changedConflicts[conflict.Kind] = conflict.Count
	}
	for kind, want := range map[string]int64{
		"equivalent_side_story_links":             0,
		"owners_with_conflicting_exact_progress":  0,
		"owners_with_mixed_progress_modes":        1,
		"owners_with_conflicting_progress_totals": 1,
	} {
		if got, ok := changedConflicts[kind]; !ok || got != want {
			t.Errorf("%s: got %d conflicts (present: %t), want %d", kind, got, ok, want)
		}
	}
	if conflicts["owners_with_conflicting_progress_counts"] != 0 {
		t.Errorf("identical progress counts reported as a conflict: %v", conflicts)
	}
	if conflicts["overlapping_schedule_tracks_with_unknown_authority"] != 2 {
		t.Fatalf("overlapping schedule tracks with unknown authority = %d, want 2", conflicts["overlapping_schedule_tracks_with_unknown_authority"])
	}
	if conflicts["episode_track_overlap"] != 3 {
		t.Fatalf("episode-track overlap = %d, want 3", conflicts["episode_track_overlap"])
	}
	facts := map[string]catalogidentity.MergePublicFact{}
	for _, fact := range report.PublicFacts {
		facts[fact.Field] = fact
	}
	if episode := facts["episodeCount"]; episode.Comparison != "SOURCE_ONLY" || episode.Source == nil || *episode.Source != "0" || episode.Target != nil {
		t.Fatalf("known zero total lost in merge comparison: %+v", episode)
	}
	if year := facts["releaseYear"]; year.Comparison != "TARGET_ONLY" || year.Target == nil || *year.Target != "2026" {
		t.Fatalf("one-sided year: %+v", year)
	}
	if facts["canonicalTitle"].Comparison != "DIFFERENT" || facts["mediaType"].Comparison != "EQUAL" || facts["primaryProvider"].Comparison != "UNKNOWN" {
		t.Fatalf("merge fact comparisons: %+v", facts)
	}
	serialized, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{session.User.ID, session.User.Email, matching.User.ID, matching.User.Email, "Synthetic watch history", "Synthetic release payload", originalCancellation, previous, "Synthetic source note", "Synthetic target note"} {
		if strings.Contains(string(serialized), private) {
			t.Fatal("aggregate report exposed private data")
		}
	}
	runtimeConn, err := pgx.Connect(ctx, runtimeDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer runtimeConn.Close(ctx)
	if _, err := catalogidentity.InspectMergeImpact(ctx, runtimeConn, from, to); err == nil {
		t.Fatal("restricted runtime could return incomplete impact counts")
	}
}
