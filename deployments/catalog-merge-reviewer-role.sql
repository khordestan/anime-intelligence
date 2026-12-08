DO $role$
BEGIN
  CREATE ROLE anime_catalog_merge_reviewer LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE
    NOINHERIT NOREPLICATION NOBYPASSRLS;
EXCEPTION WHEN duplicate_object THEN NULL;
END
$role$;
GRANT USAGE ON SCHEMA public TO anime_catalog_merge_reviewer;
GRANT SELECT(review_reference) ON anime_redirects TO anime_catalog_merge_reviewer;
GRANT EXECUTE ON FUNCTION review_catalog_placeholder_merge(uuid, uuid, uuid[], text, boolean)
  TO anime_catalog_merge_reviewer;
GRANT EXECUTE ON FUNCTION review_catalog_metadata_merge(uuid, uuid, uuid[], text, text, boolean)
  TO anime_catalog_merge_reviewer;
GRANT EXECUTE ON FUNCTION review_catalog_side_story_merge(uuid, uuid, uuid[], text, text, boolean)
  TO anime_catalog_merge_reviewer;
GRANT EXECUTE ON FUNCTION review_catalog_side_story_merge_plan(uuid, uuid, uuid[], text, text, boolean)
  TO anime_catalog_merge_reviewer;
GRANT EXECUTE ON FUNCTION review_catalog_prediction_merge(uuid, uuid, uuid[], text, text, boolean)
  TO anime_catalog_merge_reviewer;
GRANT EXECUTE ON FUNCTION review_catalog_prediction_history_merge(uuid, uuid, uuid[], text, text, boolean)
  TO anime_catalog_merge_reviewer;
GRANT EXECUTE ON FUNCTION review_catalog_schedule_history_merge(uuid, uuid, uuid[], text, text, boolean, boolean)
  TO anime_catalog_merge_reviewer;
GRANT EXECUTE ON FUNCTION review_catalog_schedule_event_merge(uuid, uuid, uuid[], text, text, boolean, boolean, boolean)
  TO anime_catalog_merge_reviewer;
GRANT EXECUTE ON FUNCTION review_catalog_schedule_events_merge(uuid, uuid, uuid[], text, text, boolean, boolean, boolean)
  TO anime_catalog_merge_reviewer;
GRANT EXECUTE ON FUNCTION review_catalog_announcement_merge(uuid, uuid, uuid[], text, text, boolean)
  TO anime_catalog_merge_reviewer;
GRANT EXECUTE ON FUNCTION review_catalog_corrected_cancellation_merge(uuid, uuid, uuid[], text, text, boolean)
  TO anime_catalog_merge_reviewer;
GRANT EXECUTE ON FUNCTION review_catalog_active_cancellation_merge(uuid, uuid, uuid[], text, text, boolean)
  TO anime_catalog_merge_reviewer;
GRANT EXECUTE ON FUNCTION review_catalog_metadata_prediction_merge(uuid, uuid, uuid[], text, text, boolean)
  TO anime_catalog_merge_reviewer;
GRANT EXECUTE ON FUNCTION review_catalog_metadata_schedule_merge(uuid, uuid, uuid[], text, text, boolean, boolean, boolean)
  TO anime_catalog_merge_reviewer;
GRANT EXECUTE ON FUNCTION review_catalog_field_choice_merge(uuid, uuid, uuid[], text, text, boolean)
  TO anime_catalog_merge_reviewer;
GRANT EXECUTE ON FUNCTION review_catalog_field_choices_merge(uuid, uuid, uuid[], text, text, boolean)
  TO anime_catalog_merge_reviewer;
GRANT EXECUTE ON FUNCTION review_catalog_side_stories_merge(uuid, uuid, uuid[], text, text, boolean)
  TO anime_catalog_merge_reviewer;
GRANT EXECUTE ON FUNCTION review_catalog_metadata_side_stories_merge(uuid, uuid, uuid[], text, text, boolean)
  TO anime_catalog_merge_reviewer;
GRANT EXECUTE ON FUNCTION review_catalog_incoming_side_stories_merge(uuid, uuid, uuid[], text, text, boolean)
  TO anime_catalog_merge_reviewer;
GRANT EXECUTE ON FUNCTION review_catalog_metadata_incoming_side_stories_merge(uuid, uuid, uuid[], text, text, boolean)
  TO anime_catalog_merge_reviewer;
GRANT EXECUTE ON FUNCTION review_catalog_bidirectional_side_stories_merge(uuid, uuid, uuid[], text, text, boolean)
  TO anime_catalog_merge_reviewer;
GRANT EXECUTE ON FUNCTION review_catalog_claimed_side_story_merge(uuid, uuid, uuid[], text, text, boolean, text)
  TO anime_catalog_merge_reviewer;
GRANT EXECUTE ON FUNCTION review_catalog_redirected_placeholder_merge(uuid, uuid, uuid[], text, text, boolean)
  TO anime_catalog_merge_reviewer;
GRANT EXECUTE ON FUNCTION review_catalog_redirected_metadata_merge(uuid, uuid, uuid[], text, text, boolean)
  TO anime_catalog_merge_reviewer;
GRANT EXECUTE ON FUNCTION review_episode_release_retraction(uuid, uuid, text, text, boolean)
  TO anime_catalog_merge_reviewer;
GRANT EXECUTE ON FUNCTION review_catalog_retracted_release_merge(uuid, uuid, uuid[], text, text, boolean)
  TO anime_catalog_merge_reviewer;
GRANT EXECUTE ON FUNCTION list_episode_release_retraction_candidates(uuid, uuid)
  TO anime_catalog_merge_reviewer;
GRANT EXECUTE ON FUNCTION review_catalog_retracted_release_merge(uuid, uuid, uuid[], text, text, boolean, boolean)
  TO anime_catalog_merge_reviewer;
GRANT EXECUTE ON FUNCTION apply_catalog_curated_style_merge(uuid, uuid, uuid[], text, text)
  TO anime_catalog_merge_reviewer;
