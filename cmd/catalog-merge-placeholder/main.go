// catalog-merge-placeholder folds an eligible reviewed duplicate into an active title.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

var (
	errMappingIDs    = errors.New("use up to 100 valid mapping UUIDs")
	errMergeInputs   = errors.New("missing command inputs")
	errCanonicalUUID = errors.New("invalid canonical UUID")
)

func run() error {
	retired := flag.String("retired", "", "canonical placeholder UUID")
	survivor := flag.String("survivor", "", "canonical survivor UUID")
	reference := flag.String("reference", "", "public review reference")
	apply := flag.Bool("apply", false, "apply the reviewed merge")
	retainRedirects := flag.Bool("retain-redirects", false, "review an otherwise unused duplicate with prior placeholder redirects")
	expectedRedirectDigest := flag.String("expected-redirect-digest", "", "redirect digest from preview")
	metadata := flag.Bool("retain-metadata", false, "review transfer of one matching approved observation")
	announcement := flag.Bool("retain-announcement", false, "review an announced metadata observation and its original season event")
	cancellation := flag.Bool("retain-corrected-cancellation", false, "review metadata and the original cancellation and correction events")
	activeCancellation := flag.Bool("retain-active-cancellation", false, "review an uncorrected cancellation and matching cancelled metadata")
	reviewedLabel := flag.Bool("retain-reviewed-label", false, "review one selected catalog label and its audit history")
	reviewedChoices := flag.Bool("retain-reviewed-fields", false, "review selected or restored catalog fields and their audit histories")
	incomingSideStories := flag.Bool("retain-incoming-side-stories", false, "review incoming side story links and their provider claims")
	sideStories := flag.Bool("retain-side-stories", false, "review transfer of multiple approved side story links")
	sideStory := flag.Bool("retain-side-story", false, "review transfer of one approved side story link")
	prediction := flag.Bool("retain-prediction", false, "review transfer of an unpublished prediction history")
	confirmedSchedule := flag.Bool("retain-confirmed-schedule", false, "review an event-free schedule history that includes a confirmed release")
	retractedRelease := flag.Bool("retain-retracted-release", false, "review an episode release, its retraction and revised confirmation")
	publishedRelease := flag.Bool("retain-published-release", false, "review confirmed schedule history and preserve matching published schedule and episode-release events")
	publishedPredictions := flag.Bool("retain-published-predictions", false, "review an unconfirmed prediction history with published schedule changes")
	metadataPredictions := flag.Bool("retain-metadata-predictions", false, "review matching primary metadata with unpublished schedule predictions")
	primaryMetadata := flag.Bool("include-primary-metadata", false, "include matching primary metadata in a reviewed schedule or side stories mode")
	expectedScheduleDigest := flag.String("expected-schedule-digest", "", "schedule digest from review preview")
	expectedRelationDigest := flag.String("expected-relation-digest", "", "relation digest from side story preview")
	expectedDigest := flag.String("expected-metadata-digest", "", "observation digest from metadata preview")
	var ids []pgtype.UUID
	flag.Func("expected-mapping-id", "mapping UUID from preview, repeat for each ID", func(value string) error {
		var id pgtype.UUID
		if err := id.Scan(value); err != nil || len(ids) >= 100 {
			return errMappingIDs
		}
		ids = append(ids, id)
		return nil
	})
	flag.Parse()
	scheduleModes := 0
	for _, enabled := range []bool{*prediction, *confirmedSchedule, *publishedRelease, *publishedPredictions, *metadataPredictions, *retractedRelease} {
		if enabled {
			scheduleModes++
		}
	}
	schedule := scheduleModes > 0
	metadataModes := 0
	for _, enabled := range []bool{*metadata, *announcement, *cancellation, *activeCancellation, *reviewedLabel, *reviewedChoices} {
		if enabled {
			metadataModes++
		}
	}
	metadataReview := metadataModes > 0
	relationReview := *sideStory || *sideStories || *incomingSideStories
	dsn := os.Getenv("CATALOG_PLACEHOLDER_MERGE_DATABASE_URL")
	if flag.NArg() != 0 || dsn == "" ||
		(*retainRedirects && (metadataReview || relationReview || schedule)) ||
		(!*retainRedirects && *expectedRedirectDigest != "") || (*retainRedirects && *apply && *expectedRedirectDigest == "") || (!metadataReview && *expectedDigest != "") || (metadataReview && *apply && *expectedDigest == "") ||
		metadataModes > 1 || (*sideStory && *sideStories) || (*incomingSideStories && (*sideStory || (*sideStories && !*primaryMetadata))) || (metadataReview && relationReview) || (schedule && (metadataReview || relationReview)) || scheduleModes > 1 || (*primaryMetadata && ((!schedule && !*sideStories && !*incomingSideStories && !*retainRedirects) || *metadataPredictions)) ||
		(!schedule && *expectedScheduleDigest != "") || (schedule && *apply && *expectedScheduleDigest == "") || (!relationReview && *expectedRelationDigest != "") || (relationReview && *apply && *expectedRelationDigest == "") {
		return errMergeInputs
	}
	var first, second pgtype.UUID
	if first.Scan(*retired) != nil || second.Scan(*survivor) != nil {
		return errCanonicalUUID
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	if ids == nil {
		ids = []pgtype.UUID{}
	}
	var found []pgtype.UUID
	var observationDigest, relationDigest, scheduleDigest, redirectDigest string
	var relationID, archivedRelationID, scheduleID *string
	var relationIDs, scheduleIDs, redirectIDs []pgtype.UUID
	var eventID, reviewedField *string
	var reviewedFields []string
	var eventIDs []pgtype.UUID
	if *retainRedirects && *primaryMetadata {
		if err := conn.QueryRow(ctx, `SELECT mapping_ids,redirect_ids,redirect_digest FROM public.review_catalog_redirected_metadata_merge($1,$2,$3,$4,$5,$6)`,
			first, second, ids, *expectedRedirectDigest, *reference, *apply).Scan(&found, &redirectIDs, &redirectDigest); err != nil {
			return err
		}
	} else if *retainRedirects {
		if err := conn.QueryRow(ctx, `SELECT mapping_ids,redirect_ids,redirect_digest FROM public.review_catalog_redirected_placeholder_merge($1,$2,$3,$4,$5,$6)`,
			first, second, ids, *expectedRedirectDigest, *reference, *apply).Scan(&found, &redirectIDs, &redirectDigest); err != nil {
			return err
		}
	} else if *reviewedChoices {
		if err := conn.QueryRow(ctx, `SELECT mapping_ids,observation_digest,reviewed_fields FROM public.review_catalog_field_choices_merge($1,$2,$3,$4,$5,$6)`,
			first, second, ids, *expectedDigest, *reference, *apply).Scan(&found, &observationDigest, &reviewedFields); err != nil {
			return err
		}
	} else if *reviewedLabel {
		if err := conn.QueryRow(ctx, `SELECT mapping_ids,observation_digest,reviewed_field FROM public.review_catalog_field_choice_merge($1,$2,$3,$4,$5,$6)`,
			first, second, ids, *expectedDigest, *reference, *apply).Scan(&found, &observationDigest, &reviewedField); err != nil {
			return err
		}
	} else if *activeCancellation {
		if err := conn.QueryRow(ctx, `SELECT mapping_ids,observation_digest,event_ids FROM public.review_catalog_active_cancellation_merge($1,$2,$3,$4,$5,$6)`,
			first, second, ids, *expectedDigest, *reference, *apply).Scan(&found, &observationDigest, &eventIDs); err != nil {
			return err
		}
	} else if *cancellation {
		if err := conn.QueryRow(ctx, `SELECT mapping_ids,observation_digest,event_ids FROM public.review_catalog_corrected_cancellation_merge($1,$2,$3,$4,$5,$6)`,
			first, second, ids, *expectedDigest, *reference, *apply).Scan(&found, &observationDigest, &eventIDs); err != nil {
			return err
		}
	} else if *announcement {
		if err := conn.QueryRow(ctx, `SELECT mapping_ids,observation_digest,event_id::text FROM public.review_catalog_announcement_merge($1,$2,$3,$4,$5,$6)`,
			first, second, ids, *expectedDigest, *reference, *apply).Scan(&found, &observationDigest, &eventID); err != nil {
			return err
		}
	} else if *metadata {
		if err := conn.QueryRow(ctx, `SELECT mapping_ids,observation_digest FROM public.review_catalog_metadata_merge($1,$2,$3,$4,$5,$6)`,
			first, second, ids, *expectedDigest, *reference, *apply).Scan(&found, &observationDigest); err != nil {
			return err
		}
	} else if *incomingSideStories {
		mode := "incoming"
		if *sideStories {
			mode = "bidirectional"
		} else if *primaryMetadata {
			mode = "metadata-incoming"
		}
		if err := conn.QueryRow(ctx, `SELECT mapping_ids,relation_ids,relation_digest FROM public.review_catalog_claimed_side_story_merge($1,$2,$3,$4,$5,$6,$7)`,
			first, second, ids, *expectedRelationDigest, *reference, *apply, mode).Scan(&found, &relationIDs, &relationDigest); err != nil {
			return err
		}
	} else if *sideStories && *primaryMetadata {
		if err := conn.QueryRow(ctx, `SELECT mapping_ids,relation_ids,relation_digest FROM public.review_catalog_metadata_side_stories_merge($1,$2,$3,$4,$5,$6)`,
			first, second, ids, *expectedRelationDigest, *reference, *apply).Scan(&found, &relationIDs, &relationDigest); err != nil {
			return err
		}
	} else if *sideStories {
		if err := conn.QueryRow(ctx, `SELECT mapping_ids,relation_ids,relation_digest FROM public.review_catalog_side_stories_merge($1,$2,$3,$4,$5,$6)`,
			first, second, ids, *expectedRelationDigest, *reference, *apply).Scan(&found, &relationIDs, &relationDigest); err != nil {
			return err
		}
	} else if *sideStory {
		if err := conn.QueryRow(ctx, `SELECT mapping_ids,relation_id::text,relation_digest,archived_relation_id::text FROM public.review_catalog_side_story_merge_plan($1,$2,$3,$4,$5,$6)`,
			first, second, ids, *expectedRelationDigest, *reference, *apply).Scan(&found, &relationID, &relationDigest, &archivedRelationID); err != nil {
			return err
		}
	} else if *retractedRelease {
		query := `SELECT mapping_ids,schedule_ids,event_ids,schedule_digest
			FROM public.review_catalog_retracted_release_merge($1,$2,$3,$4,$5,$6)`
		args := []any{first, second, ids, *expectedScheduleDigest, *reference, *apply}
		if *primaryMetadata {
			query = `SELECT mapping_ids,schedule_ids,event_ids,schedule_digest
				FROM public.review_catalog_retracted_release_merge($1,$2,$3,$4,$5,$6,true)`
		}
		if err := conn.QueryRow(ctx, query, args...).Scan(&found, &scheduleIDs, &eventIDs, &scheduleDigest); err != nil {
			return err
		}
	} else if *primaryMetadata {
		includeConfirmed := *confirmedSchedule || *publishedRelease
		preserveEvents := *publishedRelease || *publishedPredictions
		if err := conn.QueryRow(ctx, `SELECT mapping_ids,schedule_id::text,schedule_digest,schedule_ids,event_id::text,event_ids
			FROM public.review_catalog_metadata_schedule_merge($1,$2,$3,$4,$5,$6,$7,$8)`,
			first, second, ids, *expectedScheduleDigest, *reference, *apply, includeConfirmed, preserveEvents).
			Scan(&found, &scheduleID, &scheduleDigest, &scheduleIDs, &eventID, &eventIDs); err != nil {
			return err
		}
	} else if *metadataPredictions {
		if err := conn.QueryRow(ctx, `SELECT mapping_ids,schedule_id::text,schedule_digest,schedule_ids
			FROM public.review_catalog_metadata_prediction_merge($1,$2,$3,$4,$5,$6)`,
			first, second, ids, *expectedScheduleDigest, *reference, *apply).Scan(&found, &scheduleID, &scheduleDigest, &scheduleIDs); err != nil {
			return err
		}
	} else if *publishedRelease || *publishedPredictions {
		if err := conn.QueryRow(ctx, `SELECT mapping_ids,schedule_id::text,schedule_digest,schedule_ids,event_id::text,event_ids
			FROM public.review_catalog_schedule_events_merge($1,$2,$3,$4,$5,$6,$7,true)`,
			first, second, ids, *expectedScheduleDigest, *reference, *apply, *publishedRelease).Scan(&found, &scheduleID, &scheduleDigest, &scheduleIDs, &eventID, &eventIDs); err != nil {
			return err
		}
	} else if schedule {
		if err := conn.QueryRow(ctx, `SELECT mapping_ids,schedule_id::text,schedule_digest,schedule_ids FROM public.review_catalog_schedule_history_merge($1,$2,$3,$4,$5,$6,$7)`,
			first, second, ids, *expectedScheduleDigest, *reference, *apply, *confirmedSchedule).Scan(&found, &scheduleID, &scheduleDigest, &scheduleIDs); err != nil {
			return err
		}
	} else if err := conn.QueryRow(ctx, `SELECT public.review_catalog_placeholder_merge($1,$2,$3,$4,$5)`,
		first, second, ids, *reference, *apply).Scan(&found); err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(struct {
		Retired            string        `json:"retiredId"`
		Survivor           string        `json:"survivorId"`
		MappingIDs         []pgtype.UUID `json:"mappingIds"`
		Applied            bool          `json:"applied"`
		ObservationDigest  string        `json:"observationDigest,omitempty"`
		RelationID         *string       `json:"relationId,omitempty"`
		RelationDigest     string        `json:"relationDigest,omitempty"`
		ArchivedRelationID *string       `json:"archivedRelationId,omitempty"`
		ScheduleID         *string       `json:"scheduleId,omitempty"`
		ScheduleDigest     string        `json:"scheduleDigest,omitempty"`
		ScheduleIDs        []pgtype.UUID `json:"scheduleIds,omitempty"`
		EventID            *string       `json:"eventId,omitempty"`
		EventIDs           []pgtype.UUID `json:"eventIds,omitempty"`
		ReviewedField      *string       `json:"reviewedField,omitempty"`
		ReviewedFields     []string      `json:"reviewedFields,omitempty"`
		RelationIDs        []pgtype.UUID `json:"relationIds,omitempty"`
		RedirectIDs        []pgtype.UUID `json:"redirectIds,omitempty"`
		RedirectDigest     string        `json:"redirectDigest,omitempty"`
	}{*retired, *survivor, found, *apply, observationDigest, relationID, relationDigest, archivedRelationID, scheduleID, scheduleDigest, scheduleIDs, eventID, eventIDs, reviewedField, reviewedFields, relationIDs, redirectIDs, redirectDigest})
}

// reviewError returns fixed text. PostgreSQL errors can contain row contents,
// object names or connection details even when the operation was read-only.
func reviewError(err error) string {
	switch {
	case errors.Is(err, errMappingIDs):
		return "Supply up to 100 valid mapping UUIDs."
	case errors.Is(err, errCanonicalUUID):
		return "Supply valid UUIDs for the retired and surviving titles."
	case errors.Is(err, errMergeInputs):
		return "Check the database configuration and required flags for the selected review mode."
	case errors.Is(err, context.DeadlineExceeded):
		return "The review timed out. Check the review database and retry."
	}

	var databaseError *pgconn.PgError
	if errors.As(err, &databaseError) {
		switch databaseError.Code {
		case "42501":
			return "The database credential lacks the required merge reviewer access."
		case "55P03":
			return "The review could not acquire a database lock. Retry after concurrent work finishes."
		case "P0001":
			switch databaseError.Message {
			case "retired title has dependent records", "retired title has indirect catalog dependencies", "unsupported canonical dependency":
				return "The retired title has dependencies outside this review mode. Check the catalog merge impact report."
			case "provider identity slots overlap":
				return "Both titles have a mapping for the same provider. Resolve the mapping conflict before merging."
			case "metadata observation changed since review", "metadata or relation changed since review",
				"prediction changed since review", "provider mappings changed since review", "relation changed since review", "redirects changed since review":
				return "The reviewed catalog data changed. Run a fresh preview before applying."
			case "merge differs from recorded review", "merge differs from recorded metadata review",
				"merge differs from recorded prediction review", "merge differs from recorded relation review":
				return "The request does not match the recorded merge review."
			case "merge requires two active canonical titles":
				return "Select two active canonical titles."
			case "metadata merge requires matching public title fields", "prediction merge requires matching public title fields",
				"side story merge requires matching public title fields", "redirected placeholder merge requires matching public title fields":
				return "The public title fields differ. Review the titles before merging."
			}
		}
	}
	return "The catalog merge review failed."
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, reviewError(err))
		os.Exit(1)
	}
}
