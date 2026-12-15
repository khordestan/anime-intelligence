# Confirmed episode alerts

Migration 000012 adds per-follow track preferences and durable per-user/event/channel notification uniqueness. Reapply deployments/runtime-role.sql before starting the updated API. All private operations require a valid bearer session and verified email, use explicit owner predicates and run under existing forced RLS. No client user ID is accepted.

The private beta starts with these alerts off for real titles under [decision D3](SOURCE_DECISION_BRIEF.md#recorded-decisions). The [manual confirmation pilot](RELEASE_CONFIRMATION_PILOT.md) measures whether reviewed official records could support them later.

## API

- PUT /api/v1/follows/{animeId} with {"track":"SUB"} subscribes; RAW, DUB, UNKNOWN and ALL are also supported.
- GET /api/v1/follows returns up to 1000 owned subscriptions by default. Use `?limit=50` to opt into paging with a limit from 1 to 100. Pass `nextCursor` as `cursor` to continue, and retain `limit` if you chose a page size other than 50. Pages sort by newest subscription time and then follow UUID. A cursor provides a boundary within the caller's own follows.
- GET /api/v1/follows/{animeId} returns the caller's subscription for one title. A title without an owned subscription returns 404.
- DELETE /api/v1/follows/{animeId} removes only the caller's subscription.
- GET /api/v1/notifications returns a materialization object with created (notices inserted by this poll, 0–100) and hasMore (another eligible event was observed beyond that batch). It materializes up to 100 eligible events and returns the newest 100 owned in-app notices with nextCursor when older materialized notices exist. GET /api/v1/notifications?cursor=... returns the next history page without materializing new events and omits materialization because it does not check the backlog. Invalid cursors return 400; cursors select a time/ID boundary and never an account. Every page rechecks the authenticated verified owner.
- PATCH /api/v1/notifications/{id}/read marks an owned notice read idempotently. Foreign and missing IDs both return 404.

Administrator-imported release and eligible linked-season announcement events can become automatic notices. Elapsed schedules create no notices. A newly ingested confirmed first release for a title classified as a movie is labeled Movie released. The classification is captured with the event, and a later format correction cannot relabel it. Older release events without a recorded format keep the episode label. Track preferences must match, or be ALL. Subscriptions start at their creation time; earlier releases do not replay. Updating a track retains that time, allowing newly selected tracks since the original follow. Removing/recreating a follow begins a new subscription. Removing a follow does not delete existing notices.

Materialization occurs on authenticated polling; it is not background mail, push or guaranteed immediate delivery. It has no cross-account worker identity or RLS bypass. Unique notification keys make retries and concurrent sessions safe. Account export includes subscriptions/preferences and notices through existing resources; account deletion removes them through existing cascades.

## Dashboard

Verified accounts can open Manage release alerts, subscribe library titles, select a release track, stop alerts and mark notices read. The visible dashboard polls every minute while viewing the latest page, including while the panel is collapsed. Collapsed polls request notification state only and show the unread total beside the panel button. Opening the panel refreshes the current subscriptions page and inbox. Subscriptions use pages of up to 50. Newest follows and Older follows navigate the subscriptions without polling the inbox. With multiple pages, choose a library title to read and manage its current subscription even when it falls outside the displayed page. The panel has a manual refresh button. Older notifications opens one history page at a time; automatic refresh pauses there until Back to latest alerts is selected. Failed page requests preserve the current page and can be retried. Marking a historical notice read preserves the page. It resets on account changes and rejects stale results. Local mode and unverified accounts do not expose the panel. Credentials and notices are never stored in browser storage.

The inbox and subscriptions remain usable if only the other request fails.
The dashboard does not show an empty inbox on a failed read or assume that a
title is unfollowed when subscriptions could not be loaded. **Retry release
subscriptions** only reloads those settings. Saving a follow does not check
another inbox batch, and marking an alert read does not reload subscriptions.

After importing a watch list, **Open release alert settings** in **My Library** opens and focuses the same panel. Use **Release settings** on a specific library entry to jump straight to that title, even when its existing follow is on a different settings page. Importing a watch list or opening either shortcut does not create or change a follow. A verified account can also open a title's **Release settings** from catalog details, including after navigating to a linked film or season. This opens the exact current edition's settings without adding it to the watch list or starting a follow. Choose the title, track and scope, then select **Follow releases** to opt in.

## Remaining work

Operator backlog metrics, franchise curation/retractions, region/language availability and background delivery channels remain pending. Network source synchronization is not enabled. Ingestion still requires explicit reviewed offline snapshots. Public deployment remains unauthorized.

## Linked-season follows

PUT follows now accepts scope=ANIME (default, this title/season) or FRANCHISE (all canonical titles connected through PREQUEL/SEQUEL relations). Changing scope replaces the previous scope for that title while retaining subscription time. DELETE accepts a matching scope query parameter; it defaults to ANIME for compatibility. The dashboard exposes **Only this title** and **All linked seasons and films**.

After a provider's initial baseline, a newly observed ANNOUNCED title (or UNKNOWN-to-ANNOUNCED transition) creates one durable canonical SEASON_ANNOUNCED event. First provider baselines do not generate announcement floods. Franchise followers receive eligible linked announcements and confirmed matching-track episode releases, including transitive sequels. Single-season followers do not expand scope. Other relation types do not establish franchise membership.

A newly announced theatrical continuation linked by PREQUEL/SEQUEL appears
as **New movie announced**, not a new season or a confirmed release. The
event records the movie format at import. Later catalog edits cannot
reclassify that notice, and older untyped events retain their wording.
The event keeps the existing key and announcement filter, follow window
and scope. A recap linked only by SUMMARY does not notify franchise
followers. No release is implied by a premiere plan or a film announcement.
The narrow reviewed season-announcement merge still accepts only its
existing untyped season events; moving typed movie announcements is not
part of that workflow.

Polling deduplicates events reachable through multiple follows/paths. Per-account advisory locks serialize subscription changes/materialization after account/session locks. A two-second database statement timeout bounds polling query work. An account may follow up to 1000 titles; existing track/scope preferences can still change at that limit. Notification times reflect event occurrence.

Graph corrections can change membership; historical notices remain. Announcement text reflects source claims, not guaranteed production or release dates. Explicit franchise curation, cancellations and production-scale performance evaluation remain pending. A synthetic PostgreSQL fixture exercises 80 overlapping follows through a 128-title chain. Calendar traversal coalesces equivalent title/track paths, and alert matching uses the earliest qualifying follow and consent boundaries per reachable title, track and scope.

See [followed schedule calendar](RELEASE_CALENDAR.md) for a separate owner-scoped view of upcoming unconfirmed schedules. Calendar reads never create or confirm release events.


## Catching up after a large event batch

The latest-page query selects at most 101 distinct eligible events in occurrence-time/ID order and inserts at most 100. Insertion and materialization status share that single statement under the existing owner/advisory locks and transaction. The extra candidate sets hasMore; overlapping follow paths cannot inflate it because candidates are distinct events. Existing notices, nonmatching tracks, unrelated titles and pre-subscription events are excluded before the cap.

hasMore describes eligibility at this poll's query snapshot, not an exact backlog count or a promise about later arrivals. created counts successful new inserts, not unread/returned notices. nextCursor continues to mean older already materialized history; it is independent of pending events. If another eligible event exists, `oldestPendingAt` is its occurrence time. It reflects the first event beyond the batch from that snapshot. History pages omit materialization and never drain the backlog. All status is owner scoped and verified-email protected.

The dashboard displays a catch-up notice on the latest page when hasMore is true. Manual Refresh alerts or the existing one-minute polling continues with another bounded batch. It does not loop immediately or create a background delivery channel. Successful polls replace the status; failed refreshes preserve the previous page/status for retry. History hides the catch-up notice and account changes reset it. Returning from history checks one batch, then resumes the one-minute poll without an immediate second request.

## Marking all alerts read

PATCH /api/v1/notifications/read-all marks the caller's existing unread in-app notices read across all pages and returns the number updated. Repeating it after all existing notices are read returns zero. The endpoint only updates materialized notices. The dashboard refreshes the current page after the action.

## Unread notifications

Use GET /api/v1/notifications?unreadOnly=true for an unread-only view across all pages. Keep the filter when requesting nextCursor. The latest page still checks for new release events. History pages only read stored notifications. The dashboard starts at the latest page when changing the filter and keeps the filter during refresh and pagination.

Notification pages include `unreadCount`, the number of the caller's unread in-app notices across all materialized pages. It is computed from the same database snapshot as the page, regardless of filters or cursors, and excludes release events awaiting materialization.

The dashboard pauses scheduled polling while its tab is hidden. Returning
to an open latest page checks one batch immediately if the last latest check
was at least a minute ago. The current filters stay selected; the
visibility check and scheduled timer cannot check the same minute twice.
An open history page stays in place without automatic refresh. With the
panel closed, the dashboard checks the unread badge as soon as the verified owner signs in on
a visible tab, then at most once per minute, including after closing an older
page. It refreshes on return to a visible tab if a summary is due. Delivery
when the app is closed still requires a background channel.

GET /api/v1/notifications/summary performs the same bounded latest-page materialization and returns only the unread total and materialization status. Collapsed dashboard polling uses this endpoint and does not download individual notifications.

## Opt into schedule changes

Schedule notices are off for new follows. Select **Schedule changes and cancellations** and save the release settings to enable them for an existing or new follow. The follow API exposes `scheduleNotices` and preserves existing consent when an update omits it. Changing track or scope starts a new schedule notice window. Clearing consent stops new notices and preserves previously materialized history. Verified email and owner scope apply.

Migration 000024 adds the consent timestamp. The upgrade keeps existing follows opted out. Rollback refuses to discard retained consent. Schedule notices still use the per-poll batch cap and the existing notification ledger. They state whether a published schedule moved earlier or later and include the before and after times and source. A change is an unconfirmed schedule revision.

Enable source publication only for a reviewed offline snapshot with permission for this notice use. Pass `-schedule-change-events` to `catalog-import`, with `-preview` for an atomic rehearsal. Two known observed schedules on the same title, episode and track must differ, and the release must still be unconfirmed. A baseline, newly known time, removed time, unchanged time or confirmed release creates no schedule notice event. Events use the snapshot observation time and canonical revision key. Runtime polling checks the later of follow start and schedule notice consent, so a new consent does not replay earlier moves. Queued providers do not enable this option.


## Publish explicit title cancellations

For a reviewed offline primary-source snapshot that supports cancellation notices, `catalog-import -cancellation-events` records at most one cancellation per canonical title. The previous primary observation must be announced, releasing or on hiatus, and the incoming primary status must explicitly be cancelled. Initial historical cancellations, missing episodes, schedule moves and metadata overrides do not establish cancellation. Preview rolls back the event. Schedule-only imports cannot publish title cancellations.

Verified followers who opted into schedule updates receive an in-app notice with the source. Cancellation applies to the title across release tracks and can reach linked-season follows. Follow and consent timestamps still apply. Email delivery remains limited to confirmed releases and linked-season announcements.

## Release email consent

Verified accounts can read and set their preference through `GET` and `PUT /api/v1/releases/email-consent`. Send `{"enabled":true}` to record consent and `{"enabled":false}` to withdraw it. The response gives the opt-in timestamp or null. Repeated opt-in preserves the timestamp. Account export includes active consent and the offline recovery fence clears restored consent. Migration 000026 defaults existing accounts to opted out and guards rollback while consent remains.

## Background email delivery

The dashboard exposes the same consent under Release alerts. The SMTP worker is off by default. An authorized operator can enable it in a PostgreSQL API instance with `RELEASE_EMAIL_ENABLED=1` and a complete separate SMTP configuration using `RELEASE_EMAIL_SMTP_ADDR`, `RELEASE_EMAIL_SMTP_USERNAME`, `RELEASE_EMAIL_SMTP_PASSWORD` and `RELEASE_EMAIL_SMTP_FROM`. For a private test CA, set `RELEASE_EMAIL_SMTP_CA_FILE`. Apply migration 000027 and refresh runtime grants before startup. It backfills jobs for prior opt-ins. Stop email workers before rolling back.

The worker sends a generic notice to the verified account address without including title names or provider data. It considers confirmed episode and movie releases and eligible linked-season announcements from the last 24 hours, after both the follow and consent boundaries. It respects release tracks and scopes. A five-minute gap after completion limits each account's delivery rate.

Jobs store canonical event IDs and lease metadata. A replica claims one account at a time, rechecks current consent and eligibility, and then sends using verified implicit TLS. An expired lease can be retried and completion checks the lease token. There are at most five attempts per event, with a terminal record for successful or exhausted delivery. An ambiguous SMTP acceptance or process crash between delivery and acknowledgement can produce a duplicate. Opt-out cancels pending jobs. A message already in flight may still arrive. Account deletion cascades jobs and the offline recovery fence drops restored jobs and consent.

### Inspect the release email scheduler

Run `go run ./cmd/release-email-status` with the restricted runtime database connection. It prints a read-only JSON snapshot of enrolled accounts, due scans, active leases, delayed scans, persisted attempts and the oldest due time. Use `-format=prometheus` for fixed-label gauges. An account can be due for a scan without having eligible mail. Output contains aggregate counts and timestamps. The command makes no SMTP connections.

For a node_exporter textfile collector, use `-format=prometheus -output-file=/absolute/path.prom`. The command stages the complete snapshot in the destination directory, sets mode `0640` and atomically replaces the previous file. Use one collector per shared release database and a trusted directory that the collector can write and node_exporter can read. The example `anime-release-email-metrics` systemd units run once a minute when enabled by an operator. They need a protected database environment file. SMTP credentials are unnecessary.

## Correct a published title cancellation

Use `catalog-import -cancellation-correction-events` for a primary-source observation explicitly reviewed as a correction. The prior primary status must be cancelled, and the new primary status must be announced, releasing or finished. The earlier cancellation must have been published by the same source. Apply records one correction for that cancellation. Preview rolls back the change and includes the proposed correction count. The regular import and scheduled provider workers leave correction publication off.

The correction reaches opted-in in-app followers within the existing follow and consent window. It includes the source and revised status, and the earlier notice stays visible in history. Corrections are in-app only.

### Retract a published episode notice

Refresh the catalog merge reviewer grants after applying migrations 000063 and 000065. Run `catalog-release-retract -list-title=<active-title-id>` to find candidate event and revision IDs. The listing shows public schedule facts and a pending-delivery flag. Pass `nextCursor` as `-after-event` to continue a listing.

To preview a retraction, run `catalog-release-retract -event=<published-event-id> -revision=<latest-revision-id> -reference=<public-https-review>` with `CATALOG_PLACEHOLDER_MERGE_DATABASE_URL` set to the restricted reviewer connection. The latest revision must contradict the original confirmation and come from the same approved provider. Review the returned digest and pass it with `-expected-digest` and `-apply`. A changed revision or pending delivery requires another review.

The retraction preserves the original event, notice text, read status and completed delivery history. Existing notices show a retraction label and the source. A reviewed revision with a revised confirmation also shows its release time. Pending delivery blocks the operation, and later in-app, email and browser push delivery of the original event is suppressed. Catalog schedule revisions remain unchanged. The command records the correction without publishing a replacement alert.

Migration 000070 also lets reviewers find and retract a release notice preserved by an earlier catalog merge. List candidates using the surviving title. The original event and confirmation must be recorded in the same redirect review. A newer conflicting revision on the survivor must come from the original provider. The retraction keeps the notice linked to the surviving title and binds the redirect audit to the review digest.

## Publish an explicit episode delay

Use `catalog-delay` for a public delay statement from the source responsible for an episode and track. Provide the approved provider key, exact provider title ID, expected canonical title UUID, episode, track, current schedule revision, source observation time and public HTTPS reference.

```sh
catalog-delay -provider=reviewed-source -external-id=example-title \
  -anime-id=10000000-0000-4000-8000-000000000001 -episode=1 -track=SUB \
  -revision=2 -observed-at=2026-11-25T09:00:00Z \
  -reference=https://example.test/reviewed-delay
```

The default preview checks the exact source, mapping, track and unreleased revision. Add `-apply` after reviewing the statement and the source's permission for notice publication. The operation records the public reference with the event and deduplicates retries for that episode and reference. It preserves the schedule revision and any predicted date.

Verified followers receive the in-app notice when their track and schedule-notice consent match and the observation falls within their follow window. A later predicted date alone cannot publish an explicit delay.

## Filter notifications by type

Choose **Notification type** to view confirmed releases, linked-season announcements or schedule notices. The schedule group includes moved dates, explicit delays, title cancellations and their reviewed corrections. The dashboard applies the filter with unread selection and starts at the latest page when it changes.

With the API, use `kind=release`, `kind=announcement` or `kind=schedule`. Keep the selection when using the next cursor. The unread count and mark-all action still apply across the account.

## Background browser alerts

A verified account can enroll one browser under **Background browser alerts**. Enrollment requires a secure browser context with Service Worker, Notification and Push APIs. The account owner can replace or remove the registration. A dashboard sign-out attempts to unsubscribe the current browser locally. The owner can separately remove the saved account registration, including while delivery is paused.

The worker sends a generic signal for verified episode releases and linked-season announcements after enrollment. It respects title follows and confirmed episode tracks. The browser shows generic text and opens the same-origin dashboard when the user selects the notice. A notice carries no title, account, watch history or source information. A fresh browser may display the newest pending alert in place of a previous one.

The database stores an authenticated encrypted browser subscription and a stable registration ID. The worker leases due work, rechecks the live registration before sending and retries a bounded number of times. The scheduler honors supported provider cooldowns. A provider response indicating that an endpoint is gone removes that registration. After withdrawal or replacement, a send already in flight can finish. The provider can acknowledge an alert before delivery to the device, so accepted jobs do not confirm that a notice was displayed.

### Operator configuration

Apply migration 000032 and reapply the restricted runtime grants. Browser push is disabled by default. An explicitly authorized deployment can set `RELEASE_PUSH_ENABLED=1` with the following values supplied outside source control:

- `RELEASE_PUSH_PUBLIC_KEY` and `RELEASE_PUSH_PRIVATE_KEY` contain matching VAPID P-256 keys encoded as unpadded Base64URL. The server provides the public key to verified clients for browser enrollment.
- `RELEASE_PUSH_CONTACT` is the deployment's HTTPS contact URL for the VAPID signature.
- `RELEASE_PUSH_STORAGE_KEY` is a separate 32-byte key encoded as canonical standard Base64. Share it across replicas running the scheduler. Changing the VAPID key pair requires clearing or re-enrolling existing device subscriptions because the browser registration binds to that public key.

Outbound requests accept the fixed FCM, Mozilla and Apple service hosts and reject redirects, local/private IP resolutions and explicit ports. Use approved HTTPS egress and an HTTPS dashboard origin. Full account export includes the consent time. Account deletion and offline recovery fencing remove stored device subscriptions. Synthetic tests use a mock transport, disposable PostgreSQL and mocked browser permissions.

The optional API loopback listener configured by `HTTP_METRICS_ADDR` exposes `anime_release_push_events_total` with fixed outcomes for provider acceptance, retry and expiration, plus errors while claiming, rechecking, opening or finishing a subscription. Provider acceptance records a transport response. One attempt can also produce a subsequent completion error. Counters reset on process restart and contain no provider endpoint, registration, owner or title labels.

### Stage a browser storage key change

Set the optional `RELEASE_PUSH_ALTERNATE_STORAGE_KEY` to a distinct, canonical Base64 key. New subscriptions are always sealed with the primary key. Reads accept both keys. First deploy the new value as the alternate across every replica while keeping the original primary. Once all replicas can read both, promote the new key to primary and retain the original as alternate on every replica. This also permits reverting the primary while both keys remain installed. During its regular scans, the worker reseals an alternate-key registration with its primary key in the transaction that already holds the owner and registration locks. This covers dormant registrations as they become due, while preserving consent and existing work. During the mixed-primary phase, either configured generation can read what the other writes. After every worker uses the new primary, allow the queue to revisit deferred registrations and retain the old key until live registrations and required backups are ready for retirement.

## Correct a follow

In **Release alerts**, choose **Correct follow**, search for the intended title, and review the destination and saved settings before selecting **Move follow**. After a successful move, the list returns to the newest follows.

The verified owner can also move an existing follow to another active title through `POST /api/v1/follows/{id}/relink`. Review the source follow using its read endpoint and submit the destination UUID, its source `createdAt` as `expectedCreatedAt`, and the reviewed track, scope, and schedule notice setting. After reviewing an existing destination, choose **Keep destination follow** to retain its settings and eligibility and remove the source follow. The API accepts the reviewed destination settings and timestamp as `keepDestination`. For matching settings, the API also accepts `keepDestinationCreatedAt` on its own. Changes to either reviewed follow block the correction.

The move is atomic and keeps the selected track, scope, and schedule notice preference. The new follow starts fresh notification eligibility, including the schedule consent timestamp when enabled. An existing destination keeps its original eligibility and consent timestamps. Existing notices remain in history.

Some older data can contain both a season and a franchise follow for one title. Dashboard corrections review the displayed source scope and any retained destination scope. Other scopes stay in place. The API opts in to scoped correction with `reviewSelectedScopes`.
