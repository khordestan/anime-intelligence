# Anime Intelligence

A Go and Next.js foundation for a detailed anime catalog, personal tracking, and explainable recommendations.

Start with [PROGRESS.md](PROGRESS.md) for the verified checkpoint, [ROADMAP.md](ROADMAP.md) for product scope and [AGENTS.md](AGENTS.md) for development rules. See [architecture](docs/ARCHITECTURE.md) and the [API contract](api/openapi.yaml).

## Implemented

- Sourced catalog details, genres/themes/demographics/tags/studios, canonical season relations and per-track episode schedules; [bounded linked-title browsing](docs/CATALOG_CONTINUITY.md) exposes transitive prequel/sequel connections and source labels.
- Reviewed offline provider ingestion with external ID mapping, latest structured provenance, schedule revision history and unique release/announcement events; offline Jikan v4 conversion and bounded CC0 Wikidata factual fetching. Scheduled collection remains disabled; comprehensive availability sources still require approval.
- Complete transactional catalog-import previews, optional selected-metadata observation archives and a restricted read-only field-change history command; historical storage remains a separate opt-in rights/retention decision. See [catalog history](docs/CATALOG_HISTORY.md).
- Combined [catalog metadata filters](docs/CATALOG_FILTERS.md) for sourced genres/themes/demographics/studios and format/status/year/quarter, with dashboard apply/reset, retry and bounded result expansion.
- Tracker create/list/update/remove, aggregate or exact episode selections (including gaps), 1–5 ratings and a dashboard episode editor.
- Verified PostgreSQL private notes with conditional saves, completed-pass archives, explicit rewatches and guarded current-pass edits, with dashboard controls and account isolation.
- Verified PostgreSQL watch-list import with preview, export and atomic bulk statuses and ratings.
- Verified-owner followed schedule calendar with bounded date windows, track/season scope and current schedule revisions, explicitly labeled as unconfirmed.
- Individual-season or linked-franchise follows, release-track preferences and owner-scoped in-app episode/season-announcement notifications, polled from the dashboard with an unread filter/count, bulk read, bounded catch-up status and oldest pending release. The follows API offers opt-in pagination.
- Optional PostgreSQL runtime with registration, login, current account, logout, and atomic session rotation.
- Active-session listing, individual remote revocation, and sign-out of every other session; refresh keeps a stable logical session ID.
- Optional SMTP-backed password recovery and email verification use short-lived, single-use hashed challenges, explicit confirmation, and fragment-only mail links. Delivery is disabled without explicit SMTP and outbox-key configuration; accepted requests and issued messages use encrypted, leased PostgreSQL inbox/outbox queues with a bounded decryption keyring for planned rotation.
- Password changes require the current password and atomically invalidate every existing session, including the caller.
- Account-data export from a consistent snapshot and password-confirmed deletion with session/data cascades, available from the signed-in dashboard.
- Persisted password-failure budgets shared by login, password changes and deletion, with a bounded observation window and temporary account locks; responses remain generic.
- Argon2id password hashes; random 256-bit bearer credentials stored only as SHA-256 digests, expiring after 24 hours.
- PostgreSQL tracker/rating access requires verified email; unverified users retain account, recovery and data controls.
- User-scoped queries and transaction-local forced PostgreSQL RLS; runtime rejects superuser, BYPASSRLS, and table-owner connections.
- Embedded, checksummed, transactional migration runner with advisory locking.
- Single-user JSON development mode and a Next.js dashboard with PostgreSQL login/registration, logout, session expiry, and account-switch isolation. Browser tokens stay only in memory. Signed-in users can inspect active sessions, revoke a selected login, or sign out all other sessions.
- Canonical catalog/provenance schema, 40-feature taxonomy, reviewed evidence import, verified-owner Personal Match and feature-filtered Discovery, dismissals and planning actions.
- CI for Go race tests, vet/build, PostgreSQL runtime/HTTP isolation, migration apply/rollback, frontend transport/session tests, mocked and real-PostgreSQL browser tests, and frontend typecheck/build; CodeQL and dependency review.

Public source freshness and latest schedule counts are available through `go run ./cmd/catalog-status`; see [catalog operations](docs/CATALOG_OPERATIONS.md). Selected CC0 facts can be fetched with `cmd/catalog-fetch` before reviewed import; this does not enable scheduled availability collection.

Operator queue counts, outcomes and age are available through `go run ./cmd/identity-status` (JSON) or `-format=prometheus` with a restricted database connection; see [queue operations](docs/IDENTITY_QUEUE_OPERATIONS.md) and [disabled monitoring examples](deployments/monitoring/README.md).

API probes: `/healthz` checks process liveness; `/readyz` checks live runtime dependencies with a bounded, generic response. Readiness does not approve public deployment. Request logs use route templates rather than raw URL paths.

## Run locally

Use Go 1.26.12 or newer and Node.js 22 with npm. The Go version in `go.mod` sets the patched minimum used by CI. See the [Go 1.26.12 security release](https://go.dev/doc/devel/release#go1.26.12). PostgreSQL 17 and its client tools are needed for database-backed development and integration tests.

### Disposable PostgreSQL preview

To try the tracker, reviewed style filters and a simulated in-app release alert without configuring a database or mail service, run this from a checkout with Go 1.26.12 or newer, Node.js 22 or newer, npm and PostgreSQL 17's `postgres` and `initdb` on PATH:

```sh
go run ./cmd/local-preview -check
go run ./cmd/local-preview
```

The optional `-check` reports missing tools and unsupported versions together.
It doesn't run npm, build the dashboard, bind ports or touch any rehearsal
data. It does not test port availability or the npm cache. Go may need to
download Go modules on its first run. A normal preview also checks these
tools before installing the dashboard.

On macOS with Apple Silicon, put Homebrew's PostgreSQL 17 tools on your PATH
before starting the preview. With Go 1.26.12 or newer and Node.js 22 installed, run:

```sh
brew install postgresql@17
export PATH="$(brew --prefix postgresql@17)/bin:$PATH"
go run ./cmd/local-preview -check
go run ./cmd/local-preview
```

Leave PostgreSQL services stopped unless you need one for something else. The
preview starts its own disposable loopback database, so no Homebrew service,
external account or database credentials are needed. The
[Apple Silicon rehearsal](.github/workflows/local-preview-macos.yml) runs the
same preview with two synthetic accounts and a simulated release on macOS 26.

Open the loopback dashboard URL and use the disposable preview sign-in printed in the terminal. The command starts a fresh private PostgreSQL database, installs the pinned dashboard dependencies in a temporary directory, and loads the small built-in catalog plus five reviewed style samples and [seven classic TV titles with independently checked episode totals](docs/evidence/preview-tv/README.md). It does not read an existing database or dotenv file, start a worker, connect to a catalog provider, send email, or expose a public service. Use test data only. Ctrl-C stops the processes and deletes the temporary database; the preview is not persistent.

The local dashboard labels disposable and retained sessions separately,
directs you to the test sign-in, and labels alerts as simulated. The standard
dashboard and API are unchanged.

While a preview is running, a separate terminal can audit what its public catalog actually shows:

```sh
go run ./cmd/local-preview -audit-catalog -api-port=8080
```

This returns aggregate coverage without signing in or starting another
preview. Use the same API port as the running preview. To reject a count
different from a separately checked baseline, also pass
`-expect-catalog-editions=164` for the December 11 fresh seed. Run
`go run ./cmd/local-preview -audit-reviewed-cohort -api-port=8080` for
a separate [frozen ten-edition public evidence check](docs/evidence/private-beta-offline-cohort/README.md).
It does not start or enable a private beta.
[What the audit measures](docs/CATALOG_METRICS.md#audit-the-fresh-local-preview-catalog-readers-actually-see)

If another local service uses port 3000 or 8080, choose distinct unused ports above 1023, for example:

```sh
go run ./cmd/local-preview -dashboard-port 13000 -api-port 18080
```

Open the exact dashboard URL printed by the command. Both ports still bind only to `127.0.0.1`. The two options also work with retained rehearsal state.

If you plan to run the preview more than once, opt into a private npm cache.
The first run still installs the pinned packages. Subsequent runs can reuse
the downloads, including when the npm registry is unavailable:

```sh
mkdir -m 700 "$HOME/anime-intelligence-npm-cache"
go run ./cmd/local-preview -npm-cache "$HOME/anime-intelligence-npm-cache"
# After a successful first run, while using the same dependency versions:
go run ./cmd/local-preview -npm-cache "$HOME/anime-intelligence-npm-cache" -npm-offline
```

The cache is separate from the checkout and any retained rehearsal state.
It stores npm's cache, not the dashboard build, watch history or account data.
The preview still builds in a temporary directory, including in offline npm
mode. Go needs its own dependencies already downloaded if you are offline.
When the lockfile or platform changes and a package is missing, rerun without
`-npm-offline` to fill the cache.

To rehearse a restart **with synthetic data only**, explicitly choose a new state directory outside the checkout, under an existing private parent:

```sh
go run ./cmd/local-preview -rehearsal-state "$HOME/anime-intelligence-rehearsal"
```

Open the dashboard and use either of the two test accounts listed in that directory's private `synthetic-accounts.txt` file. Stop with Ctrl-C and rerun the same command to keep and verify each account's separate progress. State and credentials are local and must not be shared. This mode never adopts an unrelated or partially initialized database. If dashboard dependency installation or build fails before PostgreSQL starts, fix the error and retry with the same state path. If initial database setup was interrupted and left an incomplete directory, use a different new directory. After an unclean stop, only clear the empty `.active` directory if you have verified that the old rehearsal and PostgreSQL have stopped. Without the flag, the preview still discards its state. This is not a persistent beta for real accounts or a live source.

If you created your retained rehearsal before the three [reviewed Attack on Titan TV seasons](docs/evidence/preview-titan/README.md) were added, stop it and start the updated checkout with the same state path and this explicit add-only option:

```sh
go run ./cmd/local-preview -rehearsal-state "$HOME/anime-intelligence-rehearsal" -add-reviewed-titan
```

This bundled update preserves the existing original-series ID, synthetic accounts, progress and follows. It adds no schedules or notices, requires no provider connection, and safely does nothing on a second run. It refuses to guess if existing records conflict. Omit the option for normal starts. New rehearsal directories already include these seasons.

The [four reviewed Attack on Titan finale editions](docs/evidence/preview-titan-final/README.md)
are also included in fresh previews. To add them to an existing private
synthetic rehearsal that already contains the original-season bundle:

```sh
go run ./cmd/local-preview -rehearsal-state "$HOME/anime-intelligence-rehearsal" -add-reviewed-titan-finale
```

This opt-in retains existing accounts, progress and follows. The film is an
alternate cut, not another TV episode or sequel.

If your retained rehearsal already has the five reviewed first seasons for
Solo Leveling, Shangri-La Frontier, BOFURI, Shield Hero and One-Punch Man, stop it
and add the six reviewed continuations without replacing the state directory:

```sh
go run ./cmd/local-preview -rehearsal-state "$HOME/anime-intelligence-rehearsal" -add-reviewed-continuations
```

The opt-in update preserves existing accounts, entries, progress, notes,
ratings, and follows. It refuses to modify a missing or conflicting catalog
rather than guessing or partially adding the batch. Running the flag again
verifies the existing batch and makes no catalog changes. Use at most one
catalog update flag per run. Fresh previews already have the continuations.
No production sources, schedules or notices are added.

Existing retained synthetic rehearsals can also add the reviewed broadcaster
editions, including the two separate Clannad seasons, Your Lie in April
and Violet Evergarden:

```sh
go run ./cmd/local-preview -rehearsal-state "$HOME/anime-intelligence-rehearsal" -add-reviewed-broadcaster-editions
```

This separate opt-in adds all thirteen titles if the pack is absent, only
the four drama editions if the exact original nine are present, or nothing
if all thirteen already match. Conflicting or partial data rejects the
whole operation. Existing accounts, progress, ratings and follows are
preserved. New rows keep the same IDs as a fresh preview. The flag requires
an existing initialized synthetic rehearsal and cannot be combined with
another catalog update. It does not activate a source or send alerts.


To add [DanMachi's reviewed seasons and Sword Oratoria](docs/evidence/preview-danmachi/README.md)
to an existing synthetic rehearsal that already contains the reviewed
13-episode original, stop it and start the updated checkout with the same path:

```sh
go run ./cmd/local-preview -rehearsal-state "$HOME/anime-intelligence-rehearsal" -add-reviewed-danmachi
```

This opt-in adds six records with the same IDs as a fresh preview. It keeps
the original metadata and all existing accounts, progress, ratings, notes
and follows. If the pack is already exact, a repeat does not change it.
If the original cannot be verified or the pack conflicts or is partial,
it refuses without changing the catalog. Use the flag on its own with an
existing rehearsal, not on a new path. No schedules or notices are created.

To add six [reviewed Shield Hero and Mushoku Tensei editions](docs/evidence/preview-returning-isekai/README.md)
without starting a new synthetic rehearsal, stop the preview and restart it
with the same state path and this flag:

```sh
go run ./cmd/local-preview -rehearsal-state "$HOME/anime-intelligence-rehearsal" -add-reviewed-returning-isekai
```

This separate update requires the exact reviewed Shield Hero Season 3 entry.
If an older rehearsal has never received that entry, first run
`-add-reviewed-continuations` separately and stop that preview. The two
franchise packs are added together and existing accounts, progress, ratings,
notes and follows are kept. Missing anchors, partial or conflicting packs
refuse the whole update; an exact repeat is a no-op. No release schedules,
notifications, provider fetches or delivery jobs are created. Do not combine
this flag with another catalog update or use it on a fresh directory.

To bring an existing synthetic rehearsal up to date with the bundled review
packs in one run, stop it and start the updated checkout with the same path:

```sh
go run ./cmd/local-preview -rehearsal-state "$HOME/anime-intelligence-rehearsal" -refresh-reviewed-catalog
```

This refresh adds only missing packs: Frieren and Black Clover (five TV
records with up to 26 historical days), ten Studio Ghibli films, and the five
Demon Slayer TV arcs and one theatrical alternative, and six
[reviewed TV editions](docs/evidence/preview-tv-season-numbering/README.md)
(three Classroom of the Elite seasons, 86 Eighty-Six, and two Kaiju No. 8
seasons), nine [Fire Force and Dr. Stone editions](docs/evidence/preview-recent-franchises/README.md),
three [Dandadan seasons](docs/evidence/preview-dandadan/README.md), including
its year-only 2027 announcement, and four
[Jujutsu Kaisen TV seasons and the original film](docs/evidence/preview-jujutsu-kaisen/README.md).
Jujutsu Kaisen Season 4 is listed separately, with no known year or schedule.
The refresh also adds [two earlier TV adaptations](docs/evidence/preview-alternate-adaptations/README.md)
and links them to the existing Hunter × Hunter (2011) and Fullmetal Alchemist:
Brotherhood records as alternatives, not sequels.
It also adds the two [Cyberpunk: Edgerunners online installments](docs/evidence/preview-edgerunners/README.md)
with separate ten-episode totals and publisher-cited historical days, not
episode schedules or current availability.
The [fantasy franchise pack](docs/evidence/preview-fantasy-franchises/README.md)
links the existing Overlord TV entry to three more seasons and adds three
separate films. It also adds both The Eminence in Shadow TV seasons and the
Lost Echoes film. Its May 2027 Japanese
theatrical plan has no confirmed day and is not an episode release.
The refresh also adds [Misfit and Tsukimichi TV editions](docs/evidence/preview-misfit-tsukimichi/README.md).
Misfit Season 2 has two separately tracked 12-episode parts. Tsukimichi's
third season is listed as announced, without a year or count.
The [Sword Art Online pack](docs/evidence/preview-sword-art-online/README.md)
keeps the two named Alicization parts, three films, and two specials distinct.
It accepts a complete, exact previously installed or richer fresh
pack without reimporting or rewriting it. A new Demon Slayer pack includes
[reviewed genres](docs/evidence/preview-demon-slayer/README.md#reviewed-genres);
existing copies are left intact. If any pack conflicts or is only
partially present, none of the new records are installed. This keeps both
synthetic accounts and their progress, ratings, notes and follows; a repeat
on a complete rehearsal leaves it unchanged. It does not activate sources,
set schedules or send alerts. Fresh rehearsals already have these packs.
Do not combine this flag with another catalog update. The separate Attack
on Titan and progression-continuation options keep their existing exact
base-title requirements and are not part of this refresh.

To add the [thirteen reviewed TV genre labels](docs/evidence/preview-continuation-genres/README.md)
to an existing synthetic rehearsal without starting over:

```sh
go run ./cmd/local-preview -rehearsal-state "$HOME/anime-intelligence-rehearsal" -add-reviewed-tv-genres
```

Stop the old preview first. This separate opt-in updates only the genre
arrays on the thirteen exact editions already in the classic TV, Fire Force
and Dr. Stone packs. It does not create missing titles or relabel specials.
If a pack is absent, partial, older than the supported fixture or otherwise
different, the whole update is refused. Repeating an exact completed update
makes no changes. Existing progress, notes, ratings, follows, observations
and release records stay put. Do not combine with another update flag; the
usual `-refresh-reviewed-catalog` still leaves existing packs untouched.

To add [three Frieren seasons](docs/evidence/preview-frieren/README.md) and
[two Black Clover installments](docs/evidence/preview-black-clover/README.md)
to an existing retained synthetic rehearsal, stop it and run:

```sh
go run ./cmd/local-preview -rehearsal-state "$HOME/anime-intelligence-rehearsal" -add-reviewed-broadcast-catalog
```

This one-time update adds only missing, reviewed catalog records and their
up to 26 historical dates. It keeps existing accounts, watch progress, ratings,
notes and follows. If one exact source is already present, it checks that
source without rewriting it and adds only the other. An earlier Black Clover
pack keeps its original IDs and two date observations. It refuses conflicting
or partly matching catalogs without applying any of the update. A repeat on
the complete catalog makes no changes. Dates are not release availability,
and no schedules, reminders or live alerts are added. Fresh previews already
include these five installments; do not combine this flag with another update.

To add the [ten reviewed Studio Ghibli films](docs/evidence/preview-films/README.md)
to an older retained synthetic rehearsal, stop it and start the updated checkout
with the same state path:

```sh
go run ./cmd/local-preview -rehearsal-state "$HOME/anime-intelligence-rehearsal" -add-reviewed-films
```

Open the catalog and filter by **Movie** and **Studio Ghibli**. This optional
update keeps both accounts and their existing progress, ratings, notes and
follows. It refuses conflicting or incomplete film records, and a repeat on an
intact batch makes no catalog changes. It adds no release dates or notices.

In a fresh preview, search for **Dorohedoro** to try [three linked installments and all eleven cited Season 2 episode dates](docs/evidence/preview-dorohedoro/README.md). The future season is listed as announced, not scheduled. These facts do not represent current availability or create alerts.

In a fresh preview, [**Overgeared** (also searchable as **Tempal**)](docs/evidence/preview-overgeared/README.md) has one 12-episode TV record, reviewed in-game progression, and two historical distributor days. The separate Japanese TV plans do not appear as releases or create alerts.

In a fresh preview, search for [**Demon Slayer**](docs/evidence/preview-demon-slayer/README.md). The five linked TV arcs have independent totals of 26, 7, 11, 11, and 8. **Mugen Train** is also listed as a separate movie entry tracked by watch status rather than episodes. No release availability or alerts are added. The optional catalog refresh above also adds this pack to a compatible retained preview.

In a fresh preview, the [original Naruto, Shippuden, original Bleach and Thousand-Year Blood War finales](docs/evidence/preview-finales/README.md) show separately cited TV Tokyo broadcast days. Choosing a SUB or DUB track does not turn an untracked day into an availability claim.

In a fresh preview, compare **Solo Leveling** and **Shangri-La Frontier** using **Ask about catalog facts**. Try “Does leveling happen outside the game or inside the game?” or `لول‌آپش خارج از بازیه یا داخل بازی؟`. [The five reviewed first seasons](docs/evidence/progression/PREVIEW.md) show positive evidence by exact installment and leave unreviewed features unknown. This sample is not copied into an existing rehearsal.

Their [reviewed TV continuations](docs/evidence/preview-progression-continuations/README.md)
can be opened from the linked titles and tracked separately. Solo Leveling
Season 2 has 13 regular episodes, and Shangri-La Frontier Season 2 has 25.
The batch also adds BOFURI Season 2, Shield Hero Seasons 2 and 3, and One-Punch
Man Season 2. No first-season style review is copied to any sequel.

In a fresh preview, search for [**Bleach**](docs/evidence/preview-bleach/README.md) to see the original 366-episode TV series and its separate 50-episode **Thousand-Year Blood War** continuation. The latter uses the official 1–50 numbering across four parts. This does not add release times, availability or notifications.

Fresh previews include [ten additional reviewed classic TV records](docs/evidence/preview-classic-batch/README.md), including four separate continuations of the original Sailor Moon, Naruto Shippuden, Code Geass R2, and both later Mob Psycho 100 seasons. Each installment keeps its own progress total. No live release evidence is added.

In a fresh preview, open [**Black Clover**](docs/evidence/preview-black-clover/README.md) to track the 170 regular original TV episodes separately from **Season 2**. The second season’s premiere is episode 1 locally (Page 171 in the publisher’s numbering). The original finale and the first ten Season 2 episodes have cited historical dates. These are not playback, track or live alert confirmations. Episode 11 and the Season 2 total remain unknown in this snapshot.

To browse [ten reviewed Studio Ghibli films](docs/evidence/preview-films/README.md)
in a fresh preview, choose **Movie** and **Studio Ghibli** in **Catalog filters**.
English and Japanese title search select the same film record. A film can be
tracked without assigning it a TV episode count or a release track.

Watch-list downloads from a fresh preview can be imported into another fresh
preview with the same reviewed titles. Use **Download watch list**, then
**Import watch list** in the destination and check the preview before applying.
This transfers only current tracker entries, exact episode progress and series
ratings, not accounts, past rewatches, notes, follows or alert history.
Existing retained previews keep their original title IDs and progress. Files
made with an older random-ID catalog can still mismatch a fresh preview.
Keep the original rehearsal; do not delete it based on a watch-list download.

For the alert walkthrough, open **Local Preview: Sample Season 1** in the catalog, choose **Release settings**, and select **Follow releases** with **SUB** and **All linked seasons and films**. Type `release` in the preview terminal, then choose **Refresh alerts** in the dashboard. The fictional Season 2 episode is confirmed only in this disposable database and can notify only an eligible follow. Running `release` again does not create a duplicate. This is a local rehearsal, not a live availability feed or a public beta.

### Single-user development

From the repository root, start the API in a shell without `DATABASE_URL` or identity-mail configuration.

```sh
go run ./cmd/api
```

In a second shell, start the dashboard.

```sh
cd web
npm ci
npm run dev
```

Open [the dashboard](http://localhost:3000). The API defaults to `127.0.0.1:8080`, writes to `./data/local.json`, and exposes `/healthz` and `/readyz`. Set `DATA_FILE` or `HTTP_ADDR` in the API environment to override local defaults. The browser defaults to `http://localhost:8080/api/v1`. Set `NEXT_PUBLIC_API_BASE_URL` before starting or building the dashboard to change it. The development CORS configuration allows browser origins `http://localhost:3000` and `http://127.0.0.1:3000`.

The [local Compose file](deployments/docker-compose.yml) is an alternative for JSON mode. Run `docker compose -f deployments/docker-compose.yml up --build`. The host ports bind to loopback. Compose waits for the API readiness probe before starting the dashboard. The dashboard API URL is set at image build time with `NEXT_PUBLIC_API_BASE_URL`. Both application images run as non-root. Run `scripts/check-containers.sh` for isolated image startup and health checks.

### PostgreSQL development

1. Create an empty local PostgreSQL 17 database. Provide its owner connection as `MIGRATION_DATABASE_URL` and run `go run ./cmd/migrate` from the repository root.
2. Apply `deployments/runtime-role.sql` to that database as its administrator. Set the runtime role's password outside Git and supply the restricted connection as `DATABASE_URL`.
3. Start `go run ./cmd/api` and the dashboard. A bad configured database connection or missing schema/grants stops PostgreSQL startup. Reapply the runtime grants after schema upgrades as directed by the migration notes.
4. To exercise verified-account features locally, follow the test mailbox or TLS SMTP setup in the [PostgreSQL runbook](docs/POSTGRES_RUNTIME.md). With mail unconfigured, catalog and account controls work, but newly registered accounts cannot complete verification for private product features.

Keep the migration owner, API role and optional catalog roles separate. The [PostgreSQL runbook](docs/POSTGRES_RUNTIME.md) covers roles, mail and runtime verification.

### Tests

From the repository root:

```sh
make check
# With TEST_DATABASE_URL set to a disposable test administrator connection:
go test -race -count=1 -timeout=3m -v ./internal/platform/postgres
```

The PostgreSQL suite skips without `TEST_DATABASE_URL`. It needs permission to create/drop isolated databases and roles. Use a dedicated development/test server and synthetic data.

From `web`:

```sh
npm ci
npm test
npm run typecheck
npm run build
npx playwright install chromium
npm run test:e2e
```

Playwright runs mocked API suites by default. On Linux CI, install Chromium system dependencies with `npx playwright install --with-deps chromium`. For real PostgreSQL and identity browser suites, follow the [runbook](docs/POSTGRES_RUNTIME.md#full-stack-browser-verification) and the environment in the [CI workflow](.github/workflows/ci.yml). CI also runs vulnerability/dependency checks, migration rollback, recovery, monitoring and CodeQL.

The [backup recovery guide](docs/BACKUP_RECOVERY.md) includes a synthetic logical-restore CI drill and an offline recovery fence. Restored historical credentials and account changes must be reconciled before reopening; no backup service or deployment is activated.

## Development boundary

**Do not deploy publicly or use sensitive data yet.** JSON mode is single-user and unauthenticated. PostgreSQL authentication and isolation have automated coverage but still need independent security review, production abuse controls, operational mail/key configuration, queue monitoring, and operational hardening. Browser cookie authentication is not implemented; the API accepts explicit bearer headers only. The bounded Wikidata fact and reviewed TVmaze season/schedule workers are opt-in and idle by default, with durable per-title scheduling, bounded retries and atomic import acknowledgements; see [worker lifecycle and upgrade](docs/CATALOG_WORKER.md) and [TVmaze data scope/attribution](docs/TVMAZE.md). Real source activation, broad licensed metadata/availability coverage, broader provider adapters, background delivery channels and hybrid AI remain pending. See [catalog ingestion](docs/CATALOG_FEEDS.md), [provider approval registry](docs/PROVIDERS.md), [episode progress](docs/EPISODE_PROGRESS.md) and [release alerts](docs/RELEASE_ALERTS.md).

Only source code, synthetic fixtures, and permitted catalog assets belong in this public repository. Never commit secrets, real account data, personal watch histories, or database dumps.
