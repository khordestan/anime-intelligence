# Reviewed canonical identity links

catalog-map replaces ad hoc SQL for adding an exact provider identity to an existing canonical anime title. It does not compare names, create/merge/delete titles, remap existing identities or transfer metadata authority.

Use a reviewed version-1 JSON file:

```json
{"version":1,"provider":"synthetic","reviewedAt":"2026-11-16T00:00:00Z","reference":"https://example.test/identity-review","mappings":[{"externalId":"work-1","animeId":"10000000-0000-4000-8000-000000000001"}]}
```

The file is capped at 1 MiB and 1000 links. Provider/external IDs use the same bounded identifier character set as feeds. Canonical UUIDs must already exist. One source ID per provider/title and one canonical title per provider/source ID are enforced. Duplicate mappings, unknown fields, future review times and credential/query/fragment-bearing or non-HTTPS review references are rejected. Reference syntax is not factual or licensing approval; review the match and source rights independently.

## Run

Provision deployments/catalog-mapper-role.sql and its password out of band. Use a separate CATALOG_MAPPING_DATABASE_URL; DATABASE_URL/CATALOG_DATABASE_URL are not fallbacks. The CLI rejects elevated/owner/member roles or any private-table/column privileges, including watch-cycle history. Existing roles require a privilege review; provisioning does not revoke pre-existing extras.

```sh
go run ./cmd/catalog-map -input=/path/to/reviewed-identities.json
go run ./cmd/catalog-map -input=/path/to/reviewed-identities.json -apply
```

The default performs transactional writes/constraint checks and then rolls everything back. linked/unchanged/auditRecords are projected counts and applied=false. Only -apply commits. The one-minute command prints aggregates and fixed failures, never connection values, raw source content or supplied IDs.

The source must already be administrator-enabled with a policy URL. All links and audit records share the catalog transaction advisory lock with import/curation. A late conflict/missing target rolls back the full batch. Identity changes and approved-source edits outside these tools must honor that lock too.

Applied reviews append bounded IDENTITY_MAP evidence (record_type IDENTITY_MAP) to source_records: provider, exact IDs, microsecond review time and reference. Normalized per-link hashes suppress identical replays; a new reviewed time/reference retains another review without changing identity. No reviewer names, account IDs, private notes or arbitrary provider bodies are accepted.

The restricted mapper role can select public identity/source metadata and append identity/audit rows. Narrow external_url/display_name UPDATE grants support PostgreSQL row locks; it cannot update the canonical/provider/ID columns, enable a source, read audit payloads, modify anime metadata, delete rows or access private resources.

## Authority boundary

A first factual import can enrich a pre-linked canonical title that has no source authority. Linking a second provider to an already authoritative title does not authorize a takeover: the importer still rejects that provider's metadata/schedules. Field arbitration, correction/retraction and merging duplicate canonical entities remain separate reviewed work. This command performs no network requests, private mutations, source activation or deployment. Existing schema suffices; mapping itself changes no API write grants.

## Public read boundary

GET /api/v1/anime/lookup?provider=synthetic&externalId=work-1 resolves an exact case-sensitive identity to its canonical public title. Both query fields are required bounded identifiers; missing/unknown identities return 404 after validation. No account lookup or title-name inference occurs. JSON demo mode has no invented provider links and returns 404.

Catalog details include a provider/externalId array in the same public snapshot as metadata/relations/schedules. Source still names the authoritative metadata provider; the identity list does not transfer that authority. The dashboard renders IDs as text, with no unvalidated external links. Audit payloads, review references and external_url are not returned.

Reapply deployments/runtime-role.sql for SELECT(anime_id,provider,external_id); readiness checks the narrow read grant. No new migration is needed. Relinking/retraction and canonical entity merges remain unsupported. Mapping does not resolve retained relation claims immediately; the next import revalidates resolution and graph continuity.

The common catalog/curator/mapper role guard now fails closed for privileges on unexpected relations, RLS tables, other application schemas, views/materialized views/foreign relations, and executable user-schema SECURITY DEFINER routines. This metadata-only check supplements role provisioning; it does not revoke privileges. New legitimate public catalog tables must be reviewed into the supported table contract before a writer can use them.

Reviewed identities may now be used for explicit [schedules-only imports](CATALOG_SCHEDULE_AUTHORITY.md). That separate operation preserves metadata authority and rejects conflicts with existing episode/track ownership. Identity mapping itself still changes no facts or authority.

Incorrect unused links now have a separate [reviewed retraction workflow](CATALOG_RETRACTIONS.md) with exact-row preconditions and a permanent database retirement fence. Mapping itself still cannot remap or restore an existing/retired source identity. Apply migration 000022 and refresh mapper/writer read grants before upgrading. Use the guarded merge operations below to retire eligible canonical titles.

## Preview canonical merge impact

Run `catalog-merge-impact -source=<canonical-id> -target=<canonical-id>` against an isolated review database with `CATALOG_MERGE_REVIEW_DATABASE_URL`. Use an authorized operator connection capable of reading a complete snapshot across forced row policies. The command rejects partial visibility and uses a bounded, read-only transaction.

Recommendation overlap counts distinguish matching and opposing Discovery reactions and count owners who hide both titles. These counts support planning for owner-reviewed corrections and contain no account identities.

The JSON report counts direct foreign-key references for both titles. It includes known indirect references through release events, notifications, pending email and browser push jobs, provider archive records, catalog fetch jobs and retained provider relation claims. The relation count includes claims whose provider identity matches a reviewed title even when no canonical edge has been resolved. It reports aggregate conflicts for overlapping provider mappings, schedules and confirmed releases, tracker ownership and watch history, and follows. Follow counts distinguish different scope sets, release tracks within a shared scope, and enabled versus disabled schedule notices within a shared scope. Tracker counts distinguish unequal watched counts, unequal exact episode selections, mixed count-only and exact progress, and conflicting stored episode totals when both totals are known. Continuity counts flag incoming and outgoing relation collisions, equivalent prequel and sequel links, matching side-story links, paths that would become cycles, and links that would recreate a reviewed retraction on the surviving title. The direct dependency counts include reviewed continuity additions and retractions, which retain their original title IDs and review history. A matching side-story pair has the same direction, counterpart title, provider provenance and other stored relation facts. This count does not determine eligibility to apply the merge. The report contains no owner IDs, account content or raw source records.

The `releaseEvents` counts distinguish direct episode releases, announcements, schedule changes, delays, cancellations and corrections from events preserved under earlier reviewed redirects. The retained counts include only the events recorded by those reviews. Event IDs, payloads and notice contents are excluded. The conflict counts also flag when a published episode’s timestamp differs from the latest confirmed revision on its title or when the latest matching revision has no confirmation. The inventory leaves published notices and delivery history intact.

The same read-only snapshot compares the public title, native title, format, status, release year, airing quarter, episode total and primary provider. The report distinguishes unknown, one-sided, equal and different values. Known zero episode totals remain literal values. It does not include synopsis text, archives or private records. Counts and field differences describe the inspected snapshot. Before applying any canonical merge, separately review field authority, differing watch histories and ratings, release event handling and audit retention. The command has no apply option.

Owner data has no automatic precedence rule. Any owner-scoped tracker or follow row directly attached to the retired title blocks every merge mode, including when that owner also has a record on the survivor. The impact report exposes only aggregate counts, never owner identities or private values. Each affected owner must explicitly reconcile or remove their own retired-title tracker/follow state before an operator retries; a preview count is not consent. The merge transaction rechecks dependencies and rolls back without changing owner data if any remain.

For release history, review overlapping episode and track pairs against the latest revisions. Different known providers and absent provider attribution are reported separately, including when both revisions agree on a release timestamp. A release-history transfer requires review of provider attribution and retained revisions. Published event keys depend on the original title ID, and notices and delivery jobs depend on those event IDs. Schedule movement therefore requires explicit event-preservation and replay rules before the operator can apply it.

## Merge a reviewed canonical placeholder

Apply migration 000031, reapply runtime grants and provision the dedicated `deployments/catalog-merge-reviewer-role.sql` role. With its connection supplied through `CATALOG_PLACEHOLDER_MERGE_DATABASE_URL`, run `catalog-merge-placeholder -retired=<placeholder-id> -survivor=<canonical-id> -reference=<public-review>` to preview. Review the returned mapping IDs and add `-apply` with a repeated `-expected-mapping-id=<uuid>` for each returned ID.

The operation transfers only exact provider identity rows that fit unoccupied provider slots. It refuses retirement when the placeholder has tracker, rating, continuity, review, release, source archive or other dependent records. Owners must reconcile their own private records before the operator can retry; the merge never chooses between duplicate owner values. It checks references and the expected mapping IDs again during apply. It reserves the retired UUID and keeps a public redirect to the survivor. Public title, details, continuity and schedule-history reads through that UUID use the survivor. For new writes, use the canonical ID returned by those reads. An exact review replay is idempotent.

Use a maintenance window for apply because the operation briefly takes an exclusive catalog-title lock to fence new dependencies. Run the impact inventory separately for a placeholder that fails these checks. The merge reviewer only receives mapping IDs on success and a generic dependency refusal on failure.

### Merge a placeholder with earlier redirects

Migration 000061 adds `-retain-redirects` for otherwise unused titles with matching public fields. It redirects up to 100 earlier placeholder IDs directly to the new survivor, preserving the original review record and recording the ordered affected IDs with a new digest. Preview with the same retired, survivor and reference flags. Apply with `-expected-redirect-digest` and the mapping IDs from preview. Earlier redirects that retain catalog facts or release events block this mode. Refresh the dedicated reviewer grants after migrating.

Migration 000062 adds `-include-primary-metadata` to this mode for one matching approved observation with no episode or relationship claims. Earlier redirects from metadata-only reviews can move too. Preview binds the observation, provider policy, original redirect records and exact mappings to the digest. The destination must have an unused authority slot and no schedule or field decisions. Earlier redirects that retain release events, schedule history, relationships or reviewed field choices still block this mode.

### Transfer a reviewed primary metadata observation

Migration 000033 adds an operator mode for two active titles with identical public display fields and an otherwise unused destination authority. The retired title must have one approved primary observation that matches its retained base, with an exact provider identity and no schedule, relation or reviewed field claims.

Use the same command with `-retain-metadata` to preview the mapping IDs and observation digest. With migration 000034, the preview checks for retired-title dependencies outside the approved observation and mapping transfer. If it refuses the merge, use the separate impact inventory to identify which dependency counts need review. Add `-apply`, the repeated preview mapping IDs and `-expected-metadata-digest=<digest>` to apply the matching review. The transaction moves both copies of the observation and exact mappings, records the redirect and digest, and rolls back when the existing merge checks find any remaining retired-title dependencies. Reapply the dedicated merge reviewer grants after migrating.

### Preserve a reviewed side-story link

Migration 000035 adds a merge mode for identical public titles when the retired title has exactly one approved provider-backed side-story relation. The command keeps the relation ID, provider attribution, and confidence. It refuses overlapping provider slots, conflicting or self-referential links, and other dependencies, including retained provider claims or continuity review records that would need a separate decision.

Reapply the dedicated merge reviewer grants. Preview with `catalog-merge-placeholder -retain-side-story -retired=<id> -survivor=<id> -reference=<public-review>`. Review the returned mapping IDs, relation ID, and relation digest. Apply with `-apply`, the repeated mapping IDs, and `-expected-relation-digest=<digest>`. The transaction rechecks the digest and conflicts, updates the relation endpoint, and records the redirect and relation evidence together. Replaying the same review returns the recorded result.

Migration 000036 also accepts a matching side-story link already on the survivor when its provider, confidence, and other relation facts are identical. Review both links before applying. With migration 000037 and refreshed reviewer grants, the preview returns the surviving link as `relationId` and the link to archive as `archivedRelationId`. The digest binds both records. Apply keeps the survivor’s link and stores a snapshot of the removed duplicate in the redirect audit. Any foreign key to the relation table blocks duplicate removal.

Migration 000055 adds `-retain-side-stories` for up to 100 approved side-story links, including incoming and outgoing links. Review the sorted `relationIds`, the relation digest, and the mapping IDs before applying with the same mode. Each link keeps its ID, direction, provider and confidence. This mode requires unoccupied destination slots for every link. Use the single-link mode to review an equivalent duplicate.

Migration 000056 adds `-include-primary-metadata` to `-retain-side-stories`. Each outgoing side-story claim must resolve through an exact mapping to one of the preserved links from the same approved provider. The relation digest also covers the primary observation and the mappings that resolve its claims. This review requires an unused destination metadata slot and excludes incoming links, schedule claims, and field decisions. Later imports can refresh the surviving title and keep the original link IDs.

Migration 000057 adds `-retain-incoming-side-stories` for otherwise unused duplicate titles whose incoming side-story links are backed by matching provider claims. Preview lists the link and mapping IDs and binds the claims to the digest. Apply moves each exact provider mapping and link endpoint together. The neighboring titles keep their original claims and can refresh normally. Other retired-title dependencies can still block apply and roll back all changes.

Migration 000058 adds `-include-primary-metadata` to `-retain-incoming-side-stories`. It transfers one matching approved primary observation with the links and mappings, but only when the observation has no episode or relation claims, the destination has no metadata authority, and neither title has schedule or reviewed field decisions. Preview with both flags, then apply with the reviewed mapping IDs and `-expected-relation-digest`. The combined digest binds the incoming claims and metadata. Reapply the merge-reviewer grants before using the combined mode.

Migration 000059 combines `-retain-side-stories -retain-incoming-side-stories -include-primary-metadata` when the retired title has provider-backed links in both directions. Review the relation IDs, mapping IDs and digest before applying. The digest covers the primary observation, both sets of claims and the exact mappings. Refresh the dedicated merge reviewer grants before using the combined mode.

Migration 000060 checks for other dependent records and published events during preview in the three modes that preserve incoming claims. Private blockers produce an aggregate error. Apply repeats the dependency checks before retirement.

The merge command reports known blockers on standard error, including dependencies outside the selected review mode, changed review data, overlapping provider mappings, and unavailable reviewer access. For dependency failures, use `catalog-merge-impact` to see aggregate counts.

### Preserve an unpublished schedule prediction

Migration 000038 adds a review mode for identical public titles when the retired title has exactly one first-revision prediction from an enabled provider with a reviewed policy and an exact mapping. Both titles must have no published events. The destination must have no schedule rows, and the prediction must have no confirmation. The existing dependency guard also checks for other references to the retired title.

Reapply the dedicated reviewer grants. Preview with `catalog-merge-placeholder -retain-prediction -retired=<id> -survivor=<id> -reference=<public-review>`. Review the returned `scheduleId`, `scheduleDigest`, and mapping IDs. Apply using the same inputs with `-apply`, `-expected-schedule-digest=<digest>`, and one `-expected-mapping-id=<uuid>` per mapping. The transaction preserves the prediction row, timestamp, source, and revision, records the redirect and review digest, and emits no release event. Exact apply replays return the original review. Migration 000039 extends the same mode to a contiguous, unpublished history of up to 100 revisions for one episode and release track. All revisions must be predictions from the same approved provider. After refreshing the reviewer grants, review the ordered `scheduleIds` together with the digest. Migration 000040 allows multiple episode and release-track pairs under the same approved provider, with at most 100 total rows and a complete revision sequence per pair. The ordered `scheduleIds` cover every transferred row. The singular `scheduleId` is the final ID in that order, sorted by revision number and then ID. Migration 000041 adds a separate `-retain-confirmed-schedule` mode for the same bounded history when it includes at least one confirmed release. Each track keeps a consistent actual release time after confirmation. Neither title can have published events, and the destination must have no schedule rows. Transfers preserve confirmed timestamps and publish no notices. Apply with the same mode, schedule digest, and mapping IDs. Migration 000042 adds `-retain-published-release` for one original episode-release event matching a reviewed confirmed schedule. The survivor must have no events or schedule rows. Queued or leased delivery blocks the merge. Review the returned `eventId`, schedule IDs, digest, and mapping IDs before applying with the same mode. The event keeps its original title ID and key. Existing notices keep their identity, text and read state, while new delivery continues to use the original event aggregate. Migration 000043 extends the same mode to up to 100 matching episode-release events. After refreshing the reviewer grants, review the complete sorted `eventIds` list. The singular `eventId` remains the first ID for older report readers. Queued delivery on any listed event blocks apply. Migration 000044 also permits published schedule-change events in the same transfer when their provider, direction, key, and both prediction timestamps match consecutive stored revisions. The history must still contain a confirmed release. Migration 000045 also retains an episode-delay event when its original review key, provider, episode, track, and revision match the stored prediction and a later revision confirms that same release. The confirmation prevents a repeat delay publication after the merge. Migration 000046 adds `-retain-published-predictions` for schedule-change notices when the reviewed history contains only unconfirmed predictions. It uses the same schedule and event IDs, digest, and mapping review. The event stays tied to its original title ID, and a later confirmation can still publish normally under the surviving title. Migration 000047 carries the provider's per-title schedule observation timestamp along with the reviewed history when present. The timestamp is part of the approval digest and becomes the surviving title's baseline for later schedule refreshes. An existing observation on the destination or another provider's observation on the retired title blocks apply. Cancellation histories use the metadata review modes below. Existing in-app notices now resolve their catalog details through a title redirect when one exists. Their stored notice text, original event ID, and delivery eligibility are preserved.

Completed email and browser push delivery records remain tied to their original events. Pending delivery blocks the merge. The offline PostgreSQL regression verifies that neither worker claims a preserved event after the merge and that both can still claim a new release on the surviving title.

### Preserve an announced season and its original event

Migration 000048 adds `-retain-announcement` for two identical titles when the retired title has one matching announced metadata observation and its original season event. Both copies of the provider observation and the provider mapping move. The event stays tied to its original title and existing notices continue to resolve through the redirect. The destination must have no metadata authority, schedule, or published events. Any queued delivery for the original event blocks apply.

Refresh reviewer grants and review `eventId`, `observationDigest`, and the mapping IDs from preview. Apply using the same mode, expected metadata digest, and mapping IDs. A later provider refresh can update the title normally. The event ledger suppresses a duplicate season announcement for this reviewed redirect.

### Preserve an already-corrected cancellation

Migration 000049 adds `-retain-corrected-cancellation` for two identical titles when the retired title has one matching metadata observation and an original cancellation and correction from its approved provider. The correction must reference the original event, match the observed provider status, and precede or coincide with the latest observation. Queued delivery, destination events, and other retired-title dependencies block apply.

Refresh the reviewer grants and review the cancellation and correction in `eventIds` together with the mapping IDs and `observationDigest`. Apply with the same mode, expected metadata digest, and mapping IDs. The two events keep their original title ID and notice history. Later refreshes update catalog status without replaying either event.

Migration 000050 adds `-retain-active-cancellation` for matching cancelled metadata and an original cancellation that has yet to be corrected. Refresh both the reviewer and catalog writer grants. Review the event ID, observation digest, and mapping IDs before applying. A subsequent approved provider correction publishes once under the surviving title and points to the original cancellation event ID. The original cancellation remains tied to the retired title, and later refreshes cannot repeat either event.

### Preserve metadata and predictions from a full import

Migration 000051 adds `-retain-metadata-predictions`. It transfers matching primary metadata and unpublished predictions from the same approved provider, preserving both metadata copies, their observation time, schedule revision IDs, and exact provider mappings. Any retained prediction claims must match schedule timestamps. The destination must have no metadata authority or schedule history. Relationship claims and reviewed field overrides are outside this mode.

Refresh the reviewer grants and review the schedule IDs, digest, and mapping IDs before applying with the same mode and `-expected-schedule-digest`. The digest also covers the retained metadata. Migration 000052 adds `-include-primary-metadata` for the regular schedule modes, including `-retain-confirmed-schedule`, `-retain-published-release`, and `-retain-published-predictions`. A retained schedule or confirmation claim must match a stored revision for the same episode and track. Original published events keep their title and event IDs. The same delivery and provider checks apply.

### Preserve reviewed catalog fields

Migration 000053 adds `-retain-reviewed-label` for otherwise identical public titles when the retired title has one selected label field and the surviving title has no catalog metadata or field choices. The review checks that the projected metadata matches the selection and that the issuing provider has an approved exact mapping. It moves the primary observation, projection, choice, and up to 100 audit revisions. Each audit payload stays intact, including the title ID used when it was written.

Refresh reviewer grants and review `reviewedField`, `observationDigest`, and the mapping IDs from preview. Apply with the same mode, expected metadata digest, and mapping IDs. Later provider imports still update the primary observation while keeping the reviewed label. The mode covers genres, studios, synonyms, themes, demographics, and tags.

Migration 000054 adds `-retain-reviewed-fields` for several reviewed choices, including scalar selections and fields restored to the primary observation. Preview returns the ordered `reviewedFields` list and a digest covering the combined projection and original revision history of each field. Review the list, digest, and mapping IDs before applying with the same mode and expected metadata digest. This mode requires a title without schedule or relationship records.

## Correct a library entry

Owners can review and explicitly replace an empty Planning destination from the library correction form. API clients can replace an empty Planning destination by supplying its current `updatedAt` as `replacePlanningUpdatedAt`. The destination must have no saved note, progress, rating, or archive. A changed destination version or incompatible move leaves both entries intact.

A verified account can correct its own library entry in any watch status by selecting the intended canonical title and reviewing the replacement. The operation uses the current entry version and creates a fresh entry ID, so stale controls for the original title cannot change the destination. A canonical season rating moves only with separate owner approval. Both titles must have the same title, format, and known release year, with matching season and part evidence from the same provider. The original score and rating timestamp carry over. Other season rating keys block correction. The owner can approve moving an existing series rating with its original rating time. The owner can explicitly carry over an existing note and recorded episode progress during review. A nonzero count or exact selection requires a known destination episode total that covers it. Exact selections keep their episode numbers. The correction also preserves a stored progress total when the owner approves keeping progress and the destination has the same known catalog total. A different or unknown destination total blocks the correction. The correction retains the original status and viewing dates. A rewatch in Watching, Completed, On Hold, or Dropped can also move when the owner approves keeping its complete archive. The destination total must cover all recorded episodes, including exact selections from prior passes. The archive keeps its original identifiers, totals, ratings, and timestamps. The workflow changes a private library entry, while provider mappings and canonical merge reviews use the operator tools above.

The impact report counts differing known predictions and differing known confirmed release timestamps separately. Each count compares the latest revision on both titles for the exact same episode and track. Each conflict requires two known timestamps.

The report also flags an indirect prequel or sequel path in either direction that would become a cycle if the two titles were combined. Each affected direction contributes one count. Direct links are reported separately as self-references.
