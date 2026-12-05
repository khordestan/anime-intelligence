LOCK TABLE domain_events IN SHARE ROW EXCLUSIVE MODE;
DO $rollback$
BEGIN
  IF EXISTS (SELECT 1 FROM domain_events WHERE event_type='EPISODE_RELEASE_RETRACTED') THEN
    RAISE EXCEPTION 'refusing to remove recorded episode release retractions';
  END IF;
END
$rollback$;

DROP TRIGGER suppress_retracted_episode_push ON release_push_subscriptions;
DROP TRIGGER suppress_retracted_episode_email ON release_email_jobs;
DROP TRIGGER suppress_retracted_episode_notification ON notifications;
DROP FUNCTION suppress_retracted_episode_delivery();
DROP FUNCTION review_episode_release_retraction(uuid, uuid, text, text, boolean);
