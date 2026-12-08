package catalogidentity

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var ErrMergeImpact = errors.New("could not inspect canonical merge impact")

type MergeImpactCount struct {
	Dependency string `json:"dependency"`
	Source     int64  `json:"source"`
	Target     int64  `json:"target"`
}

type MergeImpactConflict struct {
	Kind  string `json:"kind"`
	Count int64  `json:"count"`
}

type MergeImpactReleaseEvent struct {
	Kind           string `json:"kind"`
	SourceDirect   int64  `json:"sourceDirect"`
	TargetDirect   int64  `json:"targetDirect"`
	SourceRetained int64  `json:"sourceRetained"`
	TargetRetained int64  `json:"targetRetained"`
}

type MergeImpact struct {
	StyleHistoryFingerprint string                    `json:"styleHistoryFingerprint"`
	StyleEvidence           MergeStyleImpact          `json:"styleEvidence"`
	ReleaseEvents           []MergeImpactReleaseEvent `json:"releaseEvents"`
	PublicFacts             []MergePublicFact         `json:"publicFacts"`
	SourceID                pgtype.UUID               `json:"sourceId"`
	TargetID                pgtype.UUID               `json:"targetId"`
	References              []MergeImpactCount        `json:"references"`
	Conflicts               []MergeImpactConflict     `json:"conflicts"`
}

// InspectMergeImpact runs against an isolated review database using an operator
// credential able to see complete RLS-protected counts. No owner IDs are read.
func InspectMergeImpact(ctx context.Context, conn *pgx.Conn, source, target pgtype.UUID) (MergeImpact, error) {
	if conn == nil || !source.Valid || !target.Valid || source == target {
		return MergeImpact{}, ErrMergeImpact
	}
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return MergeImpact{}, err
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = tx.Rollback(cleanup)
	}()
	// PostgreSQL raises an error when a filter would hide rows due to RLS.
	if _, err := tx.Exec(ctx, `SET LOCAL search_path=pg_catalog,public,pg_temp;
		SET LOCAL row_security=off; SET LOCAL statement_timeout='5s'`); err != nil {
		return MergeImpact{}, err
	}
	var found int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.anime WHERE id IN ($1,$2)`, source, target).Scan(&found); err != nil {
		return MergeImpact{}, err
	}
	if found != 2 {
		return MergeImpact{}, ErrMergeImpact
	}

	rows, err := tx.Query(ctx, `SELECT n.nspname,c.relname,a.attname,
		p.conkey=ARRAY[a.attnum] AND p.confkey=ARRAY[id.attnum] AS single_id
		FROM pg_constraint p
		JOIN pg_class c ON c.oid=p.conrelid
		JOIN pg_namespace n ON n.oid=c.relnamespace
		JOIN pg_attribute a ON a.attrelid=c.oid AND a.attnum=p.conkey[1]
		JOIN pg_attribute id ON id.attrelid=p.confrelid AND id.attname='id'
		WHERE p.contype='f' AND p.confrelid='public.anime'::regclass AND p.conparentid=0
		ORDER BY n.nspname,c.relname,a.attname`)
	if err != nil {
		return MergeImpact{}, err
	}
	type reference struct{ schema, table, column string }
	var references []reference
	for rows.Next() {
		var ref reference
		var singleID bool
		if err := rows.Scan(&ref.schema, &ref.table, &ref.column, &singleID); err != nil {
			rows.Close()
			return MergeImpact{}, err
		}
		if !singleID {
			rows.Close()
			return MergeImpact{}, ErrMergeImpact
		}
		references = append(references, ref)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return MergeImpact{}, err
	}

	result := MergeImpact{
		SourceID: source, TargetID: target,
		References: make([]MergeImpactCount, 0, len(references)+1),
		Conflicts:  []MergeImpactConflict{},
	}
	for _, ref := range references {
		column := pgx.Identifier{ref.column}.Sanitize()
		table := pgx.Identifier{ref.schema, ref.table}.Sanitize()
		query := `SELECT count(*) FILTER (WHERE ` + column + `=$1),
			count(*) FILTER (WHERE ` + column + `=$2) FROM ` + table + ` WHERE ` + column + ` IN ($1,$2)`
		count := MergeImpactCount{Dependency: ref.schema + "." + ref.table + "." + ref.column}
		if err := tx.QueryRow(ctx, query, source, target).Scan(&count.Source, &count.Target); err != nil {
			return MergeImpact{}, err
		}
		result.References = append(result.References, count)
	}
	for _, item := range mergeIndirectQueries {
		count := MergeImpactCount{Dependency: item.dependency}
		if err := tx.QueryRow(ctx, item.query, source, target).Scan(&count.Source, &count.Target); err != nil {
			return MergeImpact{}, err
		}
		result.References = append(result.References, count)
	}

	for _, item := range mergeConflictQueries {
		count := MergeImpactConflict{Kind: item.kind}
		if err := tx.QueryRow(ctx, item.query, source, target).Scan(&count.Count); err != nil {
			return MergeImpact{}, err
		}
		result.Conflicts = append(result.Conflicts, count)
	}
	result.StyleEvidence, err = inspectMergeStyles(ctx, tx, source, target)
	if err != nil {
		return MergeImpact{}, err
	}
	result.StyleHistoryFingerprint, err = styleHistoryFingerprint(ctx, tx, source, target)
	if err != nil {
		return MergeImpact{}, err
	}
	result.ReleaseEvents, err = inspectMergeReleaseEvents(ctx, tx, source, target)
	if err != nil {
		return MergeImpact{}, err
	}
	result.PublicFacts, err = inspectMergePublicFacts(ctx, tx, source, target)
	if err != nil {
		return MergeImpact{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return MergeImpact{}, err
	}
	return result, nil
}

func inspectMergeReleaseEvents(ctx context.Context, tx pgx.Tx, source, target pgtype.UUID) ([]MergeImpactReleaseEvent, error) {
	// A correction reviewed after a merge stays under the retired title UUID.
	// Attribute it through the audited original release, and deduplicate
	// corrections already recorded explicitly by the original merge review.
	rows, err := tx.Query(ctx, `WITH retained_events AS (
		SELECT r.anime_id AS title_id, e.id, e.event_type, e.aggregate_id
		FROM public.anime_redirects r
		CROSS JOIN LATERAL unnest(
			COALESCE(r.retained_release_event_ids, ARRAY[r.retained_release_event_id]) ||
			ARRAY[r.retained_announcement_event_id,r.retained_cancellation_event_id,r.retained_cancellation_correction_id]
		) event_ids(id)
		JOIN public.domain_events e ON e.id=event_ids.id AND e.aggregate_type='ANIME' AND e.aggregate_id=r.retired_id
		WHERE r.anime_id IN ($1,$2)
	), events AS (
		SELECT aggregate_id AS title_id, id, event_type, false AS retained
		FROM public.domain_events
		WHERE aggregate_type='ANIME' AND aggregate_id IN ($1,$2)
		UNION
		SELECT title_id, id, event_type, true FROM retained_events
		UNION
		SELECT original.title_id, correction.id, correction.event_type, true
		FROM retained_events original
		JOIN public.domain_events correction ON correction.event_key='episode-retracted:'||original.id
			AND correction.aggregate_type='ANIME' AND correction.aggregate_id=original.aggregate_id
			AND correction.event_type='EPISODE_RELEASE_RETRACTED'
			AND correction.payload->>'originalEventId'=original.id::text
		WHERE original.event_type='EPISODE_RELEASED'
	), classified AS (
		SELECT title_id, retained, CASE WHEN event_type IN (
			'EPISODE_RELEASED','SEASON_ANNOUNCED','SCHEDULE_CHANGED','EPISODE_DELAY_REPORTED',
			'TITLE_CANCELLED','TITLE_CANCELLATION_CORRECTED','EPISODE_RELEASE_RETRACTED'
		) THEN event_type ELSE 'OTHER' END AS kind
		FROM events
	)
	SELECT kind,
		count(*) FILTER (WHERE title_id=$1 AND NOT retained),
		count(*) FILTER (WHERE title_id=$2 AND NOT retained),
		count(*) FILTER (WHERE title_id=$1 AND retained),
		count(*) FILTER (WHERE title_id=$2 AND retained)
	FROM classified GROUP BY kind ORDER BY kind`, source, target)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []MergeImpactReleaseEvent{}
	for rows.Next() {
		var item MergeImpactReleaseEvent
		if err := rows.Scan(&item.Kind, &item.SourceDirect, &item.TargetDirect, &item.SourceRetained, &item.TargetRetained); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

var mergeIndirectQueries = []struct{ dependency, query string }{
	{"public.domain_events.aggregate_id (ANIME)", `SELECT count(*) FILTER (WHERE aggregate_id=$1),
		count(*) FILTER (WHERE aggregate_id=$2) FROM public.domain_events
		WHERE aggregate_type='ANIME' AND aggregate_id IN ($1,$2)`},
	{"public.notifications.event_id", `SELECT count(*) FILTER (WHERE e.aggregate_id=$1),
		count(*) FILTER (WHERE e.aggregate_id=$2) FROM public.notifications n JOIN public.domain_events e ON e.id=n.event_id
		WHERE e.aggregate_type='ANIME' AND e.aggregate_id IN ($1,$2)`},
	{"public.release_email_jobs.event_id", `SELECT count(*) FILTER (WHERE e.aggregate_id=$1),
		count(*) FILTER (WHERE e.aggregate_id=$2) FROM public.release_email_jobs j JOIN public.domain_events e ON e.id=j.event_id
		WHERE e.aggregate_type='ANIME' AND e.aggregate_id IN ($1,$2)`},
	{"public.release_push_subscriptions.event_id", `SELECT count(*) FILTER (WHERE e.aggregate_id=$1),
		count(*) FILTER (WHERE e.aggregate_id=$2) FROM public.release_push_subscriptions p JOIN public.domain_events e ON e.id=p.event_id
		WHERE e.aggregate_type='ANIME' AND e.aggregate_id IN ($1,$2)`},
	{"public.catalog_fetch_jobs (provider identity)", `SELECT count(*) FILTER (WHERE i.anime_id=$1),
		count(*) FILTER (WHERE i.anime_id=$2) FROM public.catalog_fetch_jobs j
		JOIN public.data_sources s ON s.id=j.source_id
		JOIN public.anime_external_ids i ON i.provider=s.provider_key AND i.external_id=j.external_id
		WHERE i.anime_id IN ($1,$2)`},
	{"public.catalog_base_metadata (provider relation claim)", `SELECT count(*) FILTER (WHERE i.anime_id=$1),
		count(*) FILTER (WHERE i.anime_id=$2)
		FROM public.anime_external_ids i
		JOIN public.data_sources s ON s.provider_key=i.provider
		JOIN public.catalog_base_metadata m ON m.source_id=s.id
		CROSS JOIN LATERAL jsonb_array_elements(
			CASE WHEN jsonb_typeof(m.payload->'relations')='array' THEN m.payload->'relations' ELSE '[]'::jsonb END
		) AS claim(value)
		WHERE i.anime_id IN ($1,$2) AND claim.value->>'externalId'=i.external_id`},
	// Date reviews are pinned to an exact mapping and are not foreign keys.
	// Report accepted evidence separately from episodes actually visible.
	{"public.eligible_secondary_episode_dates (accepted)", `SELECT count(*) FILTER (WHERE anime_id=$1),
		count(*) FILTER (WHERE anime_id=$2) FROM public.eligible_secondary_episode_dates
		WHERE state='accepted' AND anime_id IN ($1,$2)`},
	{"public.served_secondary_episode_dates", `SELECT count(*) FILTER (WHERE anime_id=$1),
		count(*) FILTER (WHERE anime_id=$2) FROM public.served_secondary_episode_dates
		WHERE anime_id IN ($1,$2)`},
	{"public.source_records (provider identity)", `SELECT count(*) FILTER (WHERE i.anime_id=$1),
		count(*) FILTER (WHERE i.anime_id=$2) FROM public.source_records r
		JOIN public.data_sources s ON s.id=r.source_id
		JOIN public.anime_external_ids i ON i.provider=s.provider_key AND i.external_id=r.external_id
		WHERE i.anime_id IN ($1,$2)`},
}

// Compare the newest revisions. Unknown timestamps cannot establish a conflict.
const latestMergeSchedules = `WITH latest AS (
	SELECT DISTINCT ON (anime_id,episode_number,release_track)
		anime_id,episode_number,release_track,scheduled_at,actual_released_at,source_id
	FROM public.airing_schedule WHERE anime_id IN ($1,$2)
	ORDER BY anime_id,episode_number,release_track,revision DESC
)`

const latestScheduleOverlap = latestMergeSchedules + `
SELECT count(*) FROM latest a JOIN latest b USING(episode_number,release_track)
WHERE a.anime_id=$1 AND b.anime_id=$2 AND `

// Compare published timestamps directly. Older payload shapes may lack a typed
// episode key and must not be cast to an integer.
const publishedReleaseSchedule = latestMergeSchedules + `,
published AS (
	SELECT e.aggregate_id AS anime_id,e.id,e.aggregate_id,e.occurred_at,e.payload
	FROM public.domain_events e
	WHERE e.aggregate_type='ANIME' AND e.event_type='EPISODE_RELEASED' AND e.aggregate_id IN ($1,$2)
	UNION
	SELECT r.anime_id,e.id,e.aggregate_id,e.occurred_at,e.payload
	FROM public.anime_redirects r
	CROSS JOIN LATERAL unnest(COALESCE(r.retained_release_event_ids, ARRAY[r.retained_release_event_id])) retained(id)
	JOIN public.domain_events e ON e.id=retained.id AND e.aggregate_id=r.retired_id
	WHERE r.anime_id IN ($1,$2) AND e.aggregate_type='ANIME' AND e.event_type='EPISODE_RELEASED'
)
SELECT count(*) FROM latest s JOIN published e USING(anime_id)
WHERE e.payload->'number'=to_jsonb(s.episode_number) AND e.payload->>'track'=s.release_track AND `

const recordedReleaseRetraction = `EXISTS (
	SELECT 1 FROM public.domain_events r
	WHERE r.aggregate_type='ANIME' AND r.aggregate_id=e.aggregate_id AND r.event_type='EPISODE_RELEASE_RETRACTED'
	  AND r.event_key='episode-retracted:'||e.id
)`

var mergeConflictQueries = []struct{ kind, query string }{
	{"shared_provider_mapping", `SELECT count(*) FROM public.anime_external_ids a JOIN public.anime_external_ids b USING(provider)
		WHERE a.anime_id=$1 AND b.anime_id=$2`},
	{"episode_track_overlap", `SELECT count(*) FROM (
		SELECT episode_number,release_track FROM public.airing_schedule WHERE anime_id=$1
		INTERSECT SELECT episode_number,release_track FROM public.airing_schedule WHERE anime_id=$2
	) overlap`},
	{"conflicting_schedule_predictions", latestScheduleOverlap + `a.scheduled_at<>b.scheduled_at`},
	{"conflicting_confirmed_release_times", latestScheduleOverlap + `a.actual_released_at<>b.actual_released_at`},
	{"published_releases_with_revised_confirmation", publishedReleaseSchedule + `s.actual_released_at<>e.occurred_at AND NOT ` + recordedReleaseRetraction},
	{"published_releases_without_latest_confirmation", publishedReleaseSchedule + `s.actual_released_at IS NULL AND NOT ` + recordedReleaseRetraction},
	{"conflicting_schedule_authorities", latestScheduleOverlap + `a.source_id<>b.source_id`},
	{"overlapping_schedule_tracks_with_unknown_authority", latestScheduleOverlap + `(a.source_id IS NULL OR b.source_id IS NULL)`},
	{"owners_tracking_both", `SELECT count(*) FROM public.user_anime a JOIN public.user_anime b USING(user_id)
		WHERE a.anime_id=$1 AND b.anime_id=$2`},
	{"owners_with_conflicting_tracker_notes", `SELECT count(*) FROM public.user_anime a JOIN public.user_anime b USING(user_id)
		WHERE a.anime_id=$1 AND b.anime_id=$2 AND a.notes<>'' AND b.notes<>'' AND a.notes<>b.notes`},
	{"owners_with_conflicting_ratings", `SELECT count(DISTINCT a.user_id)
		FROM public.user_ratings a JOIN public.user_ratings b USING(user_id,scope)
		WHERE a.anime_id=$1 AND b.anime_id=$2 AND a.season_key IS NOT DISTINCT FROM b.season_key AND a.score<>b.score`},
	{"owners_with_conflicting_progress_counts", `SELECT count(*) FROM public.watch_progress a JOIN public.watch_progress b USING(user_id)
		WHERE a.anime_id=$1 AND b.anime_id=$2 AND a.episodes_watched<>b.episodes_watched`},
	{"owners_with_conflicting_exact_progress", `SELECT count(*) FROM public.watch_progress a JOIN public.watch_progress b USING(user_id)
		WHERE a.anime_id=$1 AND b.anime_id=$2 AND a.watched_episode_numbers<>b.watched_episode_numbers`},
	{"owners_with_mixed_progress_modes", `SELECT count(*) FROM public.watch_progress a JOIN public.watch_progress b USING(user_id)
		WHERE a.anime_id=$1 AND b.anime_id=$2
		AND (a.watched_episode_numbers IS NULL)<>(b.watched_episode_numbers IS NULL)`},
	{"owners_with_conflicting_progress_totals", `SELECT count(*) FROM public.watch_progress a JOIN public.watch_progress b USING(user_id)
		WHERE a.anime_id=$1 AND b.anime_id=$2 AND a.total_episodes<>b.total_episodes`},
	{"owners_with_conflicting_watch_status", `SELECT count(*) FROM public.user_anime a JOIN public.user_anime b USING(user_id)
		WHERE a.anime_id=$1 AND b.anime_id=$2 AND a.watch_status<>b.watch_status`},
	{"owners_with_different_current_watch_cycles", `SELECT count(*) FROM public.user_anime a JOIN public.user_anime b USING(user_id)
		WHERE a.anime_id=$1 AND b.anime_id=$2 AND a.watch_cycle<>b.watch_cycle`},
	{"overlapping_archived_watch_cycles", `SELECT count(*) FROM public.watch_cycles a JOIN public.watch_cycles b USING(user_id,cycle_number)
		WHERE a.anime_id=$1 AND b.anime_id=$2`},
	{"overlapping_follow_scope", `SELECT count(*) FROM public.user_follows a JOIN public.user_follows b USING(user_id,follow_scope)
		WHERE a.anime_id=$1 AND b.anime_id=$2`},
	{"owners_with_conflicting_follow_track", `SELECT count(DISTINCT a.user_id)
		FROM public.user_follows a JOIN public.user_follows b USING(user_id,follow_scope)
		WHERE a.anime_id=$1 AND b.anime_id=$2 AND a.release_track<>b.release_track`},
	{"owners_with_conflicting_follow_schedule_consent", `SELECT count(DISTINCT a.user_id)
		FROM public.user_follows a JOIN public.user_follows b USING(user_id,follow_scope)
		WHERE a.anime_id=$1 AND b.anime_id=$2
		  AND (a.schedule_notices_since IS NULL)<>(b.schedule_notices_since IS NULL)`},
	{"owners_with_different_follow_scopes", `SELECT count(*) FROM (
		SELECT user_id FROM public.user_follows WHERE anime_id IN ($1,$2)
		GROUP BY user_id HAVING count(DISTINCT anime_id)=2
		  AND array_agg(follow_scope ORDER BY follow_scope) FILTER (WHERE anime_id=$1)
		    <>array_agg(follow_scope ORDER BY follow_scope) FILTER (WHERE anime_id=$2)
	) scope_conflicts`},
	{"owners_with_opposing_discovery_reactions", `SELECT count(*) FROM public.discovery_title_feedback a
		JOIN public.discovery_title_feedback b USING(user_id)
		WHERE a.anime_id=$1 AND b.anime_id=$2 AND a.direction<>b.direction`},
	{"owners_with_matching_discovery_reactions", `SELECT count(*) FROM public.discovery_title_feedback a
		JOIN public.discovery_title_feedback b USING(user_id)
		WHERE a.anime_id=$1 AND b.anime_id=$2 AND a.direction=b.direction`},
	{"owners_hiding_both_titles", `SELECT count(*) FROM public.personal_match_dismissals a
		JOIN public.personal_match_dismissals b USING(user_id)
		WHERE a.anime_id=$1 AND b.anime_id=$2`},
	{"continuity_paths_becoming_cycles", `WITH RECURSIVE reachable(origin,node) AS (
		VALUES ($1::uuid,$1::uuid),($2::uuid,$2::uuid)
		UNION
		SELECT r.origin,edge.destination FROM reachable r
		CROSS JOIN LATERAL (
			SELECT target_anime_id AS destination FROM public.anime_relations
			WHERE source_anime_id=r.node AND relation_type='SEQUEL'
			UNION ALL
			SELECT source_anime_id FROM public.anime_relations
			WHERE target_anime_id=r.node AND relation_type='PREQUEL'
		) edge
		WHERE NOT (r.node=r.origin AND edge.destination IN ($1,$2))
	)
	SELECT count(*) FROM reachable WHERE origin<>node AND node IN ($1,$2)`},
	{"equivalent_continuity_links", `WITH edges AS (
		SELECT CASE relation_type WHEN 'SEQUEL' THEN source_anime_id ELSE target_anime_id END AS predecessor,
		       CASE relation_type WHEN 'SEQUEL' THEN target_anime_id ELSE source_anime_id END AS successor
		FROM public.anime_relations
		WHERE relation_type IN ('SEQUEL','PREQUEL')
		  AND (source_anime_id IN ($1,$2) OR target_anime_id IN ($1,$2))
	)
	SELECT count(*) FROM (
		(SELECT successor AS neighbor, true AS outgoing FROM edges WHERE predecessor=$1
		 UNION SELECT predecessor, false FROM edges WHERE successor=$1)
		INTERSECT
		(SELECT successor, true FROM edges WHERE predecessor=$2
		 UNION SELECT predecessor, false FROM edges WHERE successor=$2)
	) shared_edges WHERE neighbor NOT IN ($1,$2)`},
	{"continuity_links_matching_target_retractions", `WITH moved_edges AS (
		SELECT CASE relation_type WHEN 'SEQUEL' THEN source_anime_id ELSE target_anime_id END AS predecessor,
		       CASE relation_type WHEN 'SEQUEL' THEN target_anime_id ELSE source_anime_id END AS successor
		FROM public.anime_relations
		WHERE relation_type IN ('SEQUEL','PREQUEL')
		  AND (source_anime_id=$1 OR target_anime_id=$1)
		  AND source_anime_id<>$2 AND target_anime_id<>$2
	)
	SELECT count(*) FROM public.catalog_continuity_retractions r
	WHERE (r.prequel_id=$2 OR r.sequel_id=$2) AND EXISTS (
		SELECT 1 FROM moved_edges e
		WHERE (e.predecessor=$1 AND r.prequel_id=$2 AND r.sequel_id=e.successor)
		   OR (e.successor=$1 AND r.sequel_id=$2 AND r.prequel_id=e.predecessor)
	)`},
	{"outgoing_relation_collisions", `SELECT count(*) FROM public.anime_relations a
		JOIN public.anime_relations b USING(target_anime_id,relation_type)
		WHERE a.source_anime_id=$1 AND b.source_anime_id=$2`},
	{"incoming_relation_collisions", `SELECT count(*) FROM public.anime_relations a
		JOIN public.anime_relations b USING(source_anime_id,relation_type)
		WHERE a.target_anime_id=$1 AND b.target_anime_id=$2`},
	{"equivalent_side_story_links", `SELECT count(*) FROM public.anime_relations a
		JOIN public.anime_relations b ON b.relation_type=a.relation_type AND (
			(a.source_anime_id=$1 AND b.source_anime_id=$2 AND a.target_anime_id=b.target_anime_id)
			OR (a.target_anime_id=$1 AND b.target_anime_id=$2 AND a.source_anime_id=b.source_anime_id)
		)
		WHERE a.relation_type='SIDE_STORY'
		AND to_jsonb(a)-ARRAY['id','source_anime_id','target_anime_id']
		IS NOT DISTINCT FROM to_jsonb(b)-ARRAY['id','source_anime_id','target_anime_id']`},
	{"links_becoming_self_references", `SELECT count(*) FROM public.anime_relations
		WHERE (source_anime_id=$1 AND target_anime_id=$2) OR (source_anime_id=$2 AND target_anime_id=$1)`},
}
