# Rehearse release images

The **Release bundle** workflow builds API, dashboard and migrator images from the selected commit. It bundles the three images, their image IDs, commit and checksums. The dashboard uses same-origin `/api/v1`, so a rehearsal ingress must route that path to the API and other dashboard requests to the web container.

An operator can run the workflow manually to retain a seven-day GitHub artifact. Prepare the bundle locally from a clean checkout with Docker.

```sh
scripts/package-release-images.sh /tmp/anime-review-release
```

Set `APPROVED_COMMIT` to the independently reviewed 40-character commit SHA.
Preflight the downloaded bundle on macOS or Linux without a Docker daemon:

```sh
scripts/verify-release-images.sh --integrity-only /tmp/anime-review-release "$APPROVED_COMMIT"
```

This checks the two file checksums and the exact manifest fields. It does
not load images, inspect image metadata, establish authenticity or approve
a rollout. Keep all files from the same trusted workflow run and verify the
reviewed commit independently. Only full verification checks loaded
images; do it separately against a disposable Docker daemon:

```sh
scripts/verify-release-images.sh /tmp/anime-review-release "$APPROVED_COMMIT"
```

The verifier checks both archive files, the manifest, each loaded image ID, and its `org.opencontainers.image.revision` label against the supplied commit. Use a disposable Docker daemon where the expected tags are absent. The hosted workflow exercises this round trip and checks non-root startup and same-origin ingress routing from the loaded images. The ingress exercise runs in an isolated network namespace. Keep the archive and checksum file from the same trusted workflow run.

The standalone migrator runs as a non-root user and requires an explicitly supplied `MIGRATION_DATABASE_URL`. Migration, migration-runner and runtime-grant changes trigger the hosted rehearsal. It applies the migrations twice in an isolated PostgreSQL container, compares the recorded names and checksums to the candidate source on both passes, provisions a synthetic restricted runtime role, and checks API readiness. On pull requests it then stops the candidate API, starts the exact base-commit API against the same upgraded database, checks readiness and public catalog reads, and compares the ledger again. A production rehearsal needs separately provisioned PostgreSQL, approved migration and runtime credentials, ingress and secrets. Keep the migration credential out of long-running API containers. Image readiness and checksum verification are useful inputs to deployment review.

Set `REQUIRE_POSTGRES=true` on the hosted API so missing database configuration stops startup before the service binds a port. Provide the restricted runtime connection through `DATABASE_URL`.

## Exercise the synthetic dashboard workload

Set `TEST_DATABASE_URL` to a disposable PostgreSQL administration connection and run:

```sh
ANIME_LOAD_EXTENDED=1 go test -count=1 -v ./internal/platform/postgres -run '^TestConcurrentDashboardWorkload$'
```

The default workload uses eight verified synthetic owners and 1,000 titles. The extended workload uses 24 owners and 10,000 titles. Both run two API replicas with independent connection pools and check that each competing pair of progress updates commits exactly once. The report includes request counts and client-side p50 and p95 latency by route. Use a comparable environment and fixture when comparing runs. Production workload and capacity still require environment-specific measurements.

The concurrent dashboard rehearsal exercises title search, exact staff, reviewed style, and their combined filter against two API instances while owner-scoped progress updates race. Every browse route checks the exact sorted page, not just HTTP success. The synthetic style histories include a later withdrawal and a still newer ineligible model row, so neither mistaken resurrection nor leaking a decoy may pass. The test logs p50 and p95 by route; the local fixture timings are not production SLOs.

The reviewed-style filter first applies the other catalog filters. It uses an indexed probe for up to 64 remaining titles and a grouped query for wider sets. Both select the newest eligible observation before testing for a positive value, and keep each matching title once. In one sequential local PostgreSQL 17 before/after comparison with the same extended fixture, style-only p95 was about 1.04 s before and 0.38 s after, and combined staff/style p95 was 0.45 s before and 0.27 s after. A separate narrow-query check rose from about 5 ms to 10 ms p95. These synthetic timings do not establish production latency.

The PostgreSQL reliability test `TestDashboardProgressRetryAfterReplicaResponseLoss` drops an HTTP response after the first replica commits, then takes that replica offline. The second replica remains ready, rejects the stale retry and accepts the next update after the dashboard rereads progress.

The separate `TestNotificationCatchUpAfterReplicaResponseLoss` closes the
connection before the client sees the first 100 notices committed for a
synthetic sequel. It stops that API replica and its connections. The surviving
replica creates only the remaining 25 notices, then serves all 125 exactly once
across the latest page and older history. A second owner following the same
franchise for DUB sees only their three matching episodes and cannot mark the
other owner's notice read. Repeated polls add nothing and no email is queued.

```sh
go test -race -count=1 -v ./internal/platform/postgres \
  -run '^TestNotificationCatchUpAfterReplicaResponseLoss$'
```

This checks API replica recovery against a single disposable PostgreSQL cluster,
not database failover, real traffic or delivery.

### Rehearse a database restart with the stock API still running

```sh
LOCAL_PREVIEW_INTEGRATION=1 go test -count=1 -v   -run '^TestStockPrivateBetaDatabaseRestart$' ./cmd/local-preview
```

This drill builds the stock API and starts its own disposable PostgreSQL 17
cluster with two synthetic owners. It stops that database without restarting
the API. Health stays live, readiness reports PostgreSQL unavailable, and
private reads and writes fail without returning account data or falsely
rejecting the bearers. The same API process reconnects to the same restarted
database. Still-valid sessions recover their own distinct lists and follows;
the revoked session stays unusable. A new owner-scoped progress write succeeds
only after recovery. The eligible owner's previously read fictional notice
keeps its ID and read state with no duplicate, cross-account notice or
outgoing work. CI runs this alongside the stock private-beta browser rehearsal.

This is a graceful local database restart, not failover, crash durability,
a capacity claim, or a recovery-time objective. The command creates its own
numeric loopback connections; it does not use a supplied database or send mail
or push notifications.

## Rehearse the stock private-beta path

From the repository root with Go and PostgreSQL 17 tools on PATH, run:

```sh
LOCAL_PREVIEW_INTEGRATION=1 go test -count=1 -v   -run '^TestStockPrivateBetaRehearsal$' ./cmd/local-preview
```

This builds and starts the stock `cmd/api` executable, not the local preview
router. It creates a new local database, uses the restricted API role, and
adds the already reviewed offline Dorohedoro broadcast sample to the default
migration data. It uses
real registration and email verification for two disposable `example.test`
accounts through the loopback TLS mailbox. It stops the API and checks that
both owners' different exact progress and scores for the same title survive
restart, while attempts to read or mutate the other owner's entry fail.
The franchise follow remains private, and historical source dates do not
generate release or delivery jobs. In the same disposable database, a
separate fictional franchise exercises the positive notification path.
Both owners complete the original season, but only the owner who follows the
whole franchise receives the SUB debut of the sequel. The other owner
follows just the original and cannot change the alert's read state. A
replay and a newer observation of the same episode leave one notice with
the same ID after another stock API restart. It then imports a contradictory
timestamp for that same fictional episode and track. The restricted reviewer
lists the exact revision and previews, records and replays its digest-bound
correction. After another API restart the original owner sees the same read
history item marked retracted with the revised time, not a second notice; the
other owner's inbox remains empty. No release emails, push subscriptions or
catalog jobs are produced. After the reviewed correction, the stock API
exports both accounts' exact private notes, watched episode numbers and own
notification state. It refuses an owner override and a wrong password, then
deletes one disposable account with its password. A restart must reject
both of that account's sessions and its login, preserve shared release
history, and keep the surviving owner's private export unchanged. The
database check confirms the erased account's owned rows are gone. No host
configuration or existing database is used; the disposable database and
proof mailbox are removed at exit.

With the pinned web dependencies and Playwright's Chromium installed, set
`STOCK_BETA_BROWSER=1` on the same command and keep loopback port 3000 free.
The optional phase builds the stock dashboard and signs both owners in through
separate clean browser contexts after the API restart. It checks each owner's
own progress, ratings and inbox before and after the reviewed correction,
and verifies the exact Dorohedoro source link. It then downloads and checks
both private account exports, deletes only the selected disposable owner
through the password-confirmed form, and verifies that the browser returns
to sign-in. Test downloads are removed.
Use `PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH` or `PLAYWRIGHT_BROWSERS_PATH` to point
to the installed browser, and optionally `STOCK_BETA_NPM_CACHE` for an
existing private npm cache outside the checkout and temporary test data.

This is not proof of dashboard deployment, production email delivery, or
catalog-wide coverage. Before a private environment can be used with real
accounts, review its data scope and backing sources,
operator and access boundaries, identity delivery, monitoring and recovery.
No source, delivery worker or deployment is enabled by this test.
See [private-beta readiness](PRIVATE_BETA_READINESS.md) for the requirements
that this rehearsal does not satisfy.

## Plan a controlled rollout

The runbook assumes a separately authorized environment with private database access, a deployment operator and an approved application commit. Rehearse the sequence on disposable or authorized staging infrastructure before scheduling a production change.

1. Record the candidate and previous application commits, their workflow runs, image digests, configuration versions and the database migration ledger. Retain both verified image bundles so application rollback can use the previous artifact.
2. Confirm that PostgreSQL is recoverable under the environment's recovery objectives. Record the backup reference and recovery point alongside the change. Verify that required encryption keys and the post-snapshot account reconciliation procedure are available to the recovery operator. [Backup and recovery](BACKUP_RECOVERY.md)
3. Rehearse the candidate migration and role grants against an isolated copy of the supported schema. Test the previous application against the migrated schema with the intended grants if the rollout requires overlapping replicas or application rollback. When overlap is incompatible, schedule a maintenance window and fence writers before the migration.
4. Run the candidate bundle's one-shot migrator with the separately provisioned migration credential. Refresh the candidate runtime grants using the SQL from the same commit. Recheck the migration ledger and runtime role before starting application replicas. The API credential belongs only to the runtime.
5. Start a candidate API replica with `REQUIRE_POSTGRES=true` and its matching dashboard. Check API liveness, database-backed readiness and the dashboard's same-origin API route from within the approved environment. Verify that configured routes work through the intended ingress and that monitoring observes the candidate.
6. Move traffic only after those checks pass. Compare readiness, request errors and latency to the environment's acceptance thresholds. Check queue freshness when delivery is already enabled. Verify a read and a retry with a dedicated test account. Retain the previous images and record the final commit, ledger and checks.

If a migration fails, keep traffic on the last verified compatible application or keep it fenced. Compare the ledger with the rehearsal and inspect the failed migration before retrying; earlier migrations in the same run may have applied. If an application rollout fails after migration, route traffic to the previously verified application only when the schema and grants remain compatible. Database downgrade or restore requires its own reviewed procedure and recovery decision. Keep delivery workers fenced during recovery until account reconciliation and credential fencing are complete. [PostgreSQL runtime](POSTGRES_RUNTIME.md) · [Backup and recovery](BACKUP_RECOVERY.md)
