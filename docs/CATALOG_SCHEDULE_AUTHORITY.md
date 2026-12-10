# Reviewed secondary episode sources

A title's metadata source and episode source can be reviewed independently. The explicit schedules-only mode imports episode facts for existing exact provider identities while preserving canonical names, synopsis, totals, categories, status, relations and metadata provenance. It never creates or name-matches a canonical title. Missing mappings and existing episode/track authority conflicts fail the entire transaction.

This is a limited source-facet separation, not general field arbitration or automatic source priority. Existing schedules are never transferred to another source. A secondary episode above the primary metadata's known total is rejected, including a known zero. Full metadata imports also reject totals that would invalidate retained episodes from another source. Unknown totals remain unknown.

## Operator workflow

1. Review source rights and independently approve the source using the existing administrator-controlled policy/enabled gate.
2. Review the provider title's exact canonical season match and apply it through [catalog-map](CATALOG_IDENTITIES.md). Identity linking does not change metadata or existing schedule authority.
3. Preview a lawfully obtained neutral snapshot, then explicitly apply the same scope:

```sh
go run ./cmd/catalog-import -input=/path/to/reviewed.json -schedules-only -preview
go run ./cmd/catalog-import -input=/path/to/reviewed.json -schedules-only
```

The feed remains strictly validated, including ignored metadata fields. The metadata archive flag cannot be combined with schedules-only mode. Episode schedule revisions, explicit confirmations, release-event deduplication, per-title observation and source high-water mark commit together. A preview rolls all of them back. No raw or ignored metadata payload is archived. The mode reads timing from `episodes`. Calendar confirmations in `confirmedEpisodeDates` belong to a primary observation. [Calendar date feed contract](CATALOG_FEEDS.md#date-only-episode-release-evidence)

The first schedules-only observation establishes each canonical title's baseline and suppresses historical confirmations, even when that provider has already observed another title. Later confirmations compare that title's own prior scoped observation. Unrelated partial updates cannot hide a new confirmation. After the first scoped baseline, an omitted but previously observed exact schedule can still qualify when the same-source explicit confirmation is dated after that schedule observation and no more than 24 hours before import. A schedule for another track does not qualify. Missing confirmations never retract an established release; timestamp corrections do not duplicate events. This mode does not turn predictions into confirmed availability: only explicit releasedAt facts can generate release events. The TVmaze adapter always supplies unconfirmed UNKNOWN-track schedules.

## Durable TVmaze jobs

Apply migration **000018** and reapply deployments/catalog-writer-role.sql. No new API/runtime grant is required. The existing worker configuration additionally accepts CATALOG_SYNC_SCOPE=schedules for TVmaze; empty/full preserves the prior full-import behavior. Wikidata's adapter has no schedule capability and rejects that worker configuration. Existing empty-ID configurations remain idle.

Every configured ID must already be mapped before scheduling or fetching. Jobs persist import_scope as FULL or SCHEDULES; configuration mismatch fails before HTTP, without resetting due times or retry budgets. The canonical identity captured during admission is rechecked before import, so an in-flight mapping correction cannot redirect the old response to another title.

A transaction-local app.catalog_import_scope marker fences updates to SCHEDULES jobs. Old queue binaries cannot claim or acknowledge that work as metadata imports. The marker is a compatibility protocol, not a reduced-privilege security boundary: the dedicated catalog writer retains its existing trusted public-catalog rights. It confers no account/private-table access and resets on commit/rollback.

For an existing job, stop the source workers and review pending work, mappings and retry outcomes before changing scope. Perform any administrator correction under the catalog advisory-lock contract, invalidate outstanding leases, preserve due times/provider cooldowns, and do not silently reset exhausted retry budgets. Configuration alone never promotes work to full metadata authority.

Acknowledgement remains atomic with the scoped import. Expired/replaced leases, changed scopes/mappings, revoked approval or late acknowledgement failures cannot leave partially imported episode facts or observation timestamps. Failures retain bounded retries and provider cooldowns.

## Provenance and rollback

The details API keeps provider as the metadata source and adds optional provider to each episode revision. The dashboard shows per-episode sources and retains TVmaze attribution even when the title's primary metadata came from another provider.

catalog_schedule_observations contains only public source/title IDs and observation times, without account data or raw content. API credentials cannot read it. Catalog writers cannot delete its baselines. Schema downgrade refuses while scoped jobs or observations remain, requiring explicit operational review/archive rather than discarding state.

This change enables reviewed secondary schedules on an existing catalog. Metadata field arbitration, entity merging/correction, comprehensive approved feeds and confirmed availability providers remain unfinished. No source activation, real catalog import, host process or public deployment was performed.

## Read-only review of a secondary calendar-date citation

Use this comparison when a second source supplies a calendar date for an exact installment. Independently check the source, reuse conditions, citation and episode scope. The command checks the existing source approval gate and requires the reviewed citation to match every proposed row. It does not fetch or authenticate a document. Use a dedicated public catalog writer connection in `CATALOG_DATABASE_URL`.

```sh
go run ./cmd/catalog-date-review -input=/path/to/reviewed.json \
  -anime-id="$REVIEWED_CANONICAL_ID" -reference="$REVIEWED_REFERENCE"
```

Supply one strictly validated neutral title with 1–1,000 confirmed episode dates and no timed episode records. The command requires an exact provider/external ID mapping to the supplied canonical UUID, distinct existing primary metadata, and episode numbers within any known canonical total. The schedule-only Shoboi source remains ineligible. A mismatch in any prerequisite rejects the entire review.

The JSON report identifies both providers and observation times and retains each side's date and reference. For each proposed episode it reports `agreement`, `conflict` or `missing_primary`. A conflict is a successful comparison requiring editorial judgment. The comparison uses the current served primary payload in a bounded read-only transaction. Repeating it against unchanged data returns the same report. The default comparison creates no persisted state.

## Approve or withdraw one missing date

Apply migration 000072 and reapply `deployments/runtime-role.sql` for the dashboard. The optional offline operator uses `deployments/date-reviewer-role.sql` and its own `CATALOG_DATABASE_URL`. Review the exact installment, episode, calendar date, citation and permission to display it before accepting. The ordinary read-only comparison continues to work with its existing login.

```sh
go run ./cmd/catalog-date-review -prepare -input="$SINGLE_DATE_FILE" \
  -anime-id="$REVIEWED_CANONICAL_ID" -reference="$REVIEWED_REFERENCE"
go run ./cmd/catalog-date-review -accept="$PREVIEW_RECEIPT"
go run ./cmd/catalog-date-review -withdraw="$PREVIEW_RECEIPT"
```

Preparation requires exactly one proposed date missing from the current primary observation. It persists a pending receipt and prints the comparison. Acceptance rechecks eligibility. A repeat preparation of the same current proposal returns its receipt. Replaying acceptance or withdrawal preserves its state. To supersede a source’s citation or date, withdraw its previous receipt and prepare and accept the replacement. Restoration after withdrawal requires a new receipt. The database enforces terminal withdrawals and rejects stale acceptance even for the dedicated operator. Withdrawal works even after the identity or source becomes ineligible.

Catalog details and unscoped or episode-scoped analyst answers can show an accepted date with its secondary provider and citation. A track-specific request excludes day-only evidence. Only a single eligible accepted source per episode is shown. Multiple eligible sources suppress the secondary result, even if they agree. Disabling a source or changing its policy invalidates its prior receipt, including after re-enablement. The approved mapping ID, mapping generation, canonical title, primary source and primary observation time must still match. Moving a mapping and moving it back invalidates the old receipt. Deletion and recreation under the normal mapping path also requires a new review.

Any primary refresh invalidates prior secondary approvals for that title, including a refresh that withdraws a primary date. A later primary correction takes precedence without reviving old secondary data. The operator may withdraw a stale receipt and review again against the new primary snapshot. Primary dates retain priority within the existing 1,000-row response bound.

No tracked release, availability or schedule is written. The migration can be rolled back on a clean database. Downgrade stops when review history exists, including withdrawn receipts, to prevent accidental loss. Archive and explicitly retire those rows under operator control before a schema downgrade.

## Rehearse the operator path without a provider

The PostgreSQL CI suite runs the actual `catalog-import` command with the
dedicated catalog-writer grants and an invented source and clock history. The
scheduled episode passes without a notice. A later exact SUB confirmation
behind a partial refresh previews one event but leaves the observations, release
ledger and inbox unchanged. If approval is withdrawn after review, apply is
rejected without writes. After the fixture restores its synthetic approval,
only the earlier linked-season SUB follow receives the notice. The DUB,
single-season and late follows see none. Reapplying the same file is rejected
as stale, and a newer observation of the same confirmation keeps the same
notice ID. No email delivery job is created.

Run only against a disposable provisioning PostgreSQL database:

```sh
go test -race -count=1 -run '^TestReleaseConfirmationAfterPartialTitleRefresh$'   ./internal/platform/postgres
```

See the [PostgreSQL test setup](../README.md#tests) for
`TEST_DATABASE_URL`. This rehearsal does not contact a provider, approve any
real source, or prove that a live source provides the required confirmation.
