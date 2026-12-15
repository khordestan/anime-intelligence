# Anime Intelligence implementation status

Offline checkpoint updated 2026-12-11. Use [ROADMAP.md](ROADMAP.md) for the full milestone checklist.

## Current offline beta checkpoint

The disposable catalog now has 171 real editions, with 126 known totals
across 136 episode-format editions, 68 editions with a genre, and 27 with a
reviewed style. The [Code Geass pack](docs/evidence/preview-code-geass/README.md)
adds eight individually trackable films and the twelve-episode online
Rozé edition without changing either original TV count. The 2026 TV airing
of Rozé is not a new story or a separate tracker. The [Sword Art Online editions](docs/evidence/preview-sword-art-online/README.md)
add four independently trackable TV entries (25/24/24/23), two specials and
three movies. The Progressive films form their own branch; no release
evidence was added. The [Misfit and Tsukimichi TV packs](docs/evidence/preview-misfit-tsukimichi/README.md)
add six editions through the fresh seed and ordinary add-only refresh. Misfit
Season 2's second part displays the publisher range 13–24 alongside the
part-local range 1–12. Tsukimichi Season 3 is announced without a year,
date, episode total or schedule. The [returning fantasy TV pack](docs/evidence/preview-returning-isekai/README.md)
remains separately available for compatible retained rehearsals.
The new [theatrical continuations](docs/evidence/preview-theatrical-continuations/README.md)
link to the exact second TV seasons of Solo Leveling and Kaiju No. 8 without
becoming third seasons. Recaps and the Kaiju extras remain separate. Only the
Kaiju film has a recorded year-only plan; no notice is generated.
[Coverage and verification](docs/CATALOG_METRICS.md#audit-the-fresh-local-preview-catalog-readers-actually-see)
covers the local sample, not the production catalog.

The [private beta gates](docs/PRIVATE_BETA_READINESS.md) remain open.
On 2026-12-14 the owner [decided the source questions](docs/SOURCE_DECISION_BRIEF.md#recorded-decisions)
and approved gate 1's scope, on condition that source terms are reviewed before the first real
account. The beta will start without live alerts on managed PostgreSQL for fewer
than ten invited people, without an independent review. Migrations now apply
as a non-superuser owner with `BYPASSRLS` and `CREATEROLE` (migration 000078).
A [gate status ledger](docs/PRIVATE_BETA_READINESS.md#gate-status) now records
each gate's evidence. Gate 1 has a [proposed scope and field-rights table](docs/PRIVATE_BETA_SCOPE.md)
awaiting the owner's approval. The [source decision brief](docs/SOURCE_DECISION_BRIEF.md)
sets out the four source choices that unblock live catalog and alert work.
The [TVmaze second-source check](docs/evidence/private-beta-offline-cohort/TVMAZE_COMPARISON.md)
now records a result for all ten cohort editions.
TVmaze-derived data now carries its CC BY-SA 4.0 notice in the OpenAPI
description and, when present, in the account export's `dataNotices`.
An [independent security review packet](docs/SECURITY_REVIEW_PACKET.md) and a
generated [database security inventory](docs/evidence/security-inventory.md)
prepare gate 4's review.
The PostgreSQL API now [removes dead sessions and proofs](docs/POSTGRES_RUNTIME.md#expired-credential-cleanup-migration-000077)
seven days after expiry, revocation or use (migration 000077).
The preview has no timed release confirmations or real delivery. A limited
real-account beta still requires an authorized environment and independent
review of supported source rights, content coverage, isolation and recovery.
The 18 unchecked roadmap entries are not closed by this sample.

## What works

| Area | Implementation |
| --- | --- |
| Runtime | Go REST API, Next.js dashboard, loopback JSON dev mode and PostgreSQL multi-user runtime. Explicit migration runner and restricted runtime grants. |
| Identity | Registration, login, session refresh/revocation, password changes, export/deletion, verified-email product gates and persisted per-account failure budgets. Optional TLS SMTP verification/recovery through encrypted leased PostgreSQL queues. Forced transaction-local RLS, explicit owner predicates and encrypted-queue retirement cutoff diagnostics. |
| Catalog | Sourced details and staff credits, character credits behind an explicit spoiler disclosure, category and provider suggestions, and keyset browsing by exact staff or character name, confirmed release track or sourced season/part, exact provider lookup, linked continuity and per-track schedules. Reviewed offline ingestion, Jikan conversion, optional observation archive, field arbitration, unused-ID and reviewed continuity retractions, curated continuity additions, canonical merge impact reports with public field comparisons and guarded canonical merges with public redirects, including combined transfer of approved primary metadata and incoming side-story claims. Catalog details show reviewed non-spoiler styles, and catalog search can combine a reviewed style with existing filters. Wikidata and TVmaze jobs are opt-in and idle without explicit IDs and approval. |
| Library | Status, distinct series and season-part ratings, count/exact progress, notes, viewing passes and rewatches. Atomic bulk status, series rating, count-mode progress and reviewed removal actions. A private summary shows status counts, recorded episode progress, separate rating distributions and a comparison for titles with both ratings, and twelve months of archived viewing passes and rating averages. Verified owners can correct a first-pass Planning entry and explicitly carry over its note and compatible episode progress. Add-only [watch-list import with preview and export](docs/LIBRARY_BROWSING.md#move-a-watch-list-between-installations), including exact reviewed catalog redirects for older downloads. PostgreSQL library features require a verified owner. |
| Releases | Confirmed episode/movie releases, eligible linked-season and movie announcements, opted-in schedule moves, verified-source delay reports, and reviewed title cancellations and corrections, verified-owner calendar of unconfirmed schedules, track and scope settings that reset after unfollowing, notification history, event-kind and unread filters, and bulk read. Latest-page polling creates bounded batches and reports the oldest event left pending. The dashboard uses the paged follows API and supports opt-in background email and browser alerts when configured by operators. |
| Intelligence | Deterministic Personal Match with explicit, rating-derived and bounded Discovery reaction signals, contributing rating examples, owner dismissals and offline evaluation with paired comparisons grouped by reaction direction. Catalog analysis accepts direct evidence topics and questions, with attributed staff, installment, continuity, scoped episode/track facts and curated non-spoiler features. The answer displays its submitted release scope. Offline selector evaluation compares exact outcomes on paired model and deterministic cases and reports coverage by release scope. A separate deterministic tool answers verified owners’ questions about their viewing archives. Discovery lists untracked and unhidden evidence-backed titles, with keyset paging, unfamiliar feature labels and filtering, explicit feature preferences, editable saved title reactions, and an add-to-Planning action. Its offline evaluator reports ranking metrics by known library evidence and lists unjudged candidates for review. |
| Operations | Liveness and readiness probes, redacted request logging, queue and catalog diagnostics and reviewed timestamp scoring, loopback HTTP, browser delivery, SMTP stage and analyst quota metrics, inactive alert examples and staged browser-storage key rotation with transactional resealing, commit-pinned archive verification, a rollout and rollback runbook, two-replica workload and lost-response checks, and synthetic logical and physical database recovery drills. |

## Known issues and technical debt

- Dependency update pull requests require compatibility checks against the pinned Go and Node runtimes.
- The dashboard polls alerts only while visible on the latest page. Background release email requires explicit SMTP configuration and owner consent. Opt-in browser delivery is implemented and requires production provider configuration and owner consent. Identity SMTP serves account verification and recovery.
- Shoboi acquisition can prepare a single explicitly reviewed, cached Japanese broadcast prediction through a manual command. The source and periodic collection remain inactive; the command does not confirm release availability.
- Starter catalog, source coverage and curated feature coverage are limited. Discovery supports evidence coverage and unfamiliar-feature ordering. Global Essentials has an offline ranker, evaluator and opt-in PostgreSQL dashboard lane. The lane requires a reviewed canonical-ID manifest. Use catalog details to ask deterministic questions about sourced fields, continuity and recorded release facts. Model-assisted topic selection is available with explicit operator configuration and verified-owner opt-in. Private Discovery reactions can contribute to Personal Match when a feature has no declared or rating-derived signal. Representative evaluation and broader analyst tools remain open.
- Some historical runbook entries describe their original migration level. Apply all embedded migrations and current grants on new databases.
- Reviewed merges cover unused placeholders and compatible metadata, schedule, relationship and manual public style histories between identical public titles. The relationship review preserves incoming and outgoing side-story links with their original attribution; a new mode combines incoming side-story preservation with matching primary metadata. Conflicting owner records, other combined dependency cases and generalized event retraction remain open. Operator approval and source provenance are prerequisites for wider catalog activation.
- Recovery and restricted role behavior are exercised on synthetic databases. Public ingress controls, an independent security review, production monitoring, real backup/key distribution and recovery objectives remain open. See [security](SECURITY.md), [identity security](docs/IDENTITY_SECURITY.md) and [backup recovery](docs/BACKUP_RECOVERY.md).

## Remaining roadmap work

See [private-beta readiness](docs/PRIVATE_BETA_READINESS.md) for the shortest
path to a beta decision and the evidence applicable to each gate.

At this checkpoint the roadmap has **230 completed entries and 18 open entries** in [ROADMAP.md](ROADMAP.md). Seven open entries concern deferred hosting, operations, or live delivery. Eleven include pre-production work, and two of those also include operations.

| Open entries | Count | What is needed |
| --- | ---: | --- |
| Canonical merge and dependent records | 1 | Owners can combine compatible library entries and resolve conflicting current ratings before a catalog merge. Additional public dependency combinations and retractions still need concrete cases and review evidence. [Catalog merge and owner correction](docs/CATALOG_IDENTITIES.md) |
| Source use, metadata, release evidence, and synchronization | 4 | Approve sources for catalog-wide use and record permitted fields, attribution, retention, and release-evidence scope. The Wikidata approvals covered two one-time offline samples totaling 19 titles and a disposable local import of the 16-title expansion. Where-to-watch is deferred beyond pre-production. The Iran pilot research is retained for later. The release-evidence pilot verified ten publisher dates and their citations through the restricted API after an approved disposable local import. Broader imports still require review of source rights and exact title scope. [Provider status](docs/PROVIDERS.md) |
| Evidence and offline evaluation | 4 | Supply independently reviewed non-spoiler title evidence and eligible IDs with held-out judgments. Discovery, Global Essentials, and Personal Match reports identify missing judgments for their tested rankings. Representative retrieval and feedback assessments also require reviewed cases with a relevant judgment for the intended task. [Global Essentials](docs/GLOBAL_ESSENTIALS.md) · [Recommendation evaluations](docs/RECOMMENDATIONS.md) |
| Mixed app and production work | 2 | Supply independent catalog field snapshots with matching provider IDs and comparable observation dates. Supply representative analyst questions, expected evidence fields, and recorded model responses for paired comparisons. Target SLOs, alert routing, and deployment quota budgets come later. [Catalog accuracy](docs/CATALOG_METRICS.md) · [Analyst evaluation](docs/CATALOG_ANALYST.md) |
| Deferred production work | 7 | Hosting and ingress inventory, telemetry, secrets and key recovery, authorized live delivery, backup and recovery objectives, independent security review, representative traffic, and deployment rehearsal. |

## Pre-production app status

- **Fast local tool check.** `go run ./cmd/local-preview -check` diagnoses
  missing prerequisites and both PostgreSQL 17 executable versions together,
  before attempting any dashboard install or touching rehearsal data. It does
  not start a preview or establish beta readiness.

- **Disposable local first run.** `go run ./cmd/local-preview` opens a loopback dashboard with a temporary PostgreSQL database and synthetic account. Seven [reviewed classic TV records](docs/evidence/preview-tv/README.md) support tracker totals without implying current availability; alert rehearsal remains fictional. The database is erased at exit by default. The separate opt-in restart rehearsal keeps only its synthetic accounts and progress in a private local directory. A fresh preview also has [three linked Dorohedoro installments and eleven historical Season 2 episode dates](docs/evidence/preview-dorohedoro/README.md), with no inferred track, time, or alert. Fresh previews also show [the original Bleach and its Thousand-Year Blood War continuation](docs/evidence/preview-bleach/README.md) as linked but separately tracked 366- and 50-episode TV records. The [ten-title classic batch](docs/evidence/preview-classic-batch/README.md) adds eight reviewed continuations and two independent TV records without changing the existing originals. [Black Clover](docs/evidence/preview-black-clover/README.md) keeps the 170 original TV episodes separate from Season 2 and cites the original finale plus ten historical Season 2 episode dates. The next episode and season total remain unknown in this snapshot. [Six reviewed TV continuations](docs/evidence/preview-progression-continuations/README.md) extend the five style sample titles with separately tracked seasons; first-season style evidence is not transferred. An opt-in add-only update applies this exact batch to compatible retained synthetic rehearsals without changing existing notes, progress, ratings or follows. Neither mode is a beta for real accounts or a live source.

- **Preview movie catalog.** Ten [reviewed Studio Ghibli films](docs/evidence/preview-films/README.md)
  can be added to older retained synthetic rehearsals with `-add-reviewed-films`.
  It keeps existing owners' history and doesn't add schedules or alerts. Fresh
  previews already include the films.

- **Retained preview catalog refresh.** One explicit [local command](README.md#disposable-postgresql-preview) adds missing packs listed in the setup guide in a single transaction. It keeps existing accounts and tracking, verifies complete packs without rewriting them, and refuses conflicting or incomplete ones. It does not activate a live source.

- **Preview Jujutsu Kaisen editions.** The [bounded review](docs/evidence/preview-jujutsu-kaisen/README.md)
  links the 24-, 23- and 12-episode TV runs to the separately numbered, undated
  fourth season. The 2021 film is a distinct title outside the regular TV
  chain. Fresh preview coverage is 122 real editions, including 99 known totals
  out of 106 episode-format editions. Neither the added records nor the
  optional retained refresh creates schedules or enables a live source.

- **Publisher links for exact episode totals.** Catalog details link nine
  reviewed finished TV editions to the evidence for the displayed count.
  A different or overridden fact does not inherit the link. See
  [catalog evidence scope](docs/CATALOG_METRICS.md#follow-a-reviewed-episode-total-to-its-publisher).

- **Alternate TV adaptations.** [Hunter × Hunter and Fullmetal Alchemist](docs/evidence/preview-alternate-adaptations/README.md)
  keep two separate TV identities and exact totals apiece. An alternative link
  navigates between versions without importing the other edition's progress or
  including it in franchise follows. The release negative/positive control
  uses two fictional titles only.

- **Preview Demon Slayer.** Five [reviewed TV arcs](docs/evidence/preview-demon-slayer/README.md) keep their own episode totals. The seven-episode Mugen Train TV arc and its theatrical alternative have different IDs and separate tracking. No release evidence or live availability was added. The explicit local refresh also adds these records to an older synthetic rehearsal.

- **Preview Frieren seasons.** Three distinct [reviewed television records](docs/evidence/preview-frieren/README.md)
  keep the 28- and 10-episode seasons separate. The October 2027 plan for the
  third season is displayed with its source at month precision, separate from the day-precision Shangri-La Frontier plan. Neither creates an episode, schedule or alert, and Dorohedoro Season 3 stays undated. An
  [opt-in retained update](README.md#disposable-postgresql-preview) adds these
  three and two reviewed Black Clover records without resetting synthetic
  watch history. It verifies already installed sources and rolls back both
  batches on conflict.

- **Recovery rehearsal.** The offline fence requires an independently recorded, matching restore database name before it changes account state. A disposable PostgreSQL logical restore and fresh reset confirmed that the stock API still returns both exact episode selections and separate series/season-part ratings. This does not activate a backup service or certify production recovery. [Recovery runbook](docs/BACKUP_RECOVERY.md)

- **Preview protagonist style review.** Three exact works gain independently
  checked, cited protagonist observations. The previously audited preview cohort
  now retrieves all four protagonist matches, while Frieren's single trial stays
  outside the stricter repeated dungeon exploration style. No held-out quality
  claim or real account data. [Review](docs/evidence/preview-discovery-styles/README.md)

- **Reviewed narrative styles.** Six exact TV works gain sourced
  non-spoiler styles independent of the leveling cohort. For example,
  Mystery-driven story + Thriller finds Monster, and Hidden identity +
  Sci-Fi finds the original Code Geass without borrowing labels from R2.
  [Narrative review](docs/evidence/preview-narrative-styles/README.md)

- **Separate release-evidence diagnostics.** Catalog status breaks out
  historical primary dates, month/day premiere plans, and the latest
  scheduled predictions without inflating timed confirmation counts.
  [Metrics and scope](docs/CATALOG_METRICS.md#separate-historical-dates-and-plans-from-release-readiness)

- **Opt-in broadcaster pack for retained rehearsals.** An existing synthetic
  rehearsal can add the full pack or just the four missing drama editions
  from an exact earlier pack without creating a new rehearsal or losing
  progress. Conflicting or partial data fails closed. [Local preview](README.md#disposable-postgresql-preview)

- **Reviewed TV drama editions.** Fresh previews keep both Clannad seasons
  separately trackable at 22 regular episodes each. Your Lie in April has
  22 regular episodes and Violet Evergarden 13, excluding separately
  released extras. [Publisher and broadcaster evidence](docs/evidence/preview-broadcaster/README.md)

- **Blind Discovery review packets.** The offline evaluator can export
  every non-excluded exact catalog candidate, including those without
  ranking evidence. The packet hides features, rank and prior judgments.
  The six-work example is unjudged. [Review workflow](docs/RECOMMENDATIONS.md#prepare-a-blind-discovery-review)

- **Reviewed classic TV genres.** Nine existing editions gained scoped
  genres, including the original Cowboy Bebop and Evangelion under Sci-Fi
  and Hikaru no Go under Sports. Related unreviewed works do not inherit
  labels. [Edition evidence](docs/evidence/preview-genres/README.md#classic-television-batch)

- **Reviewed exact first-season totals.** Six existing preview TV editions
  now show their verified completed totals, including Wistoria 12, DanMachi
  13 without its OVA and Log Horizon 25. The public sweep now finds 67 of 70
  episode-format editions with a known total. Three unresolved seasons
  (including Black Clover Season 2) keep an unknown total.
  [Publisher evidence](docs/evidence/academy-dungeon/PREVIEW_TOTALS.md)

- **Fresh public catalog coverage audit.** Anonymous API reads reached all
  83 real editions, excluding two fictional fixtures from coverage. Only
  19 have genre labels and 16 have a reviewed style. There were no timed
  release confirmations.
  [Reproduce the measurement](docs/CATALOG_METRICS.md#audit-the-fresh-local-preview-catalog-readers-actually-see)

- **Reviewed broadcaster editions.** Nine works can be tracked in fresh local
  previews. Three Hajime no Ippo TV seasons and Champion Road keep distinct
  counts; Nana excludes three recaps. The historic Champion Road broadcast
  day is cited without release timing or alerts. Sports, Thriller, Music, Comedy
  and Horror filters now surface the exact reviewed editions.
  [Edition review](docs/evidence/preview-broadcaster/README.md)

- **Global Essentials review packet.** The offline evaluator can export all
  exact work IDs and display titles without rank, source evidence or judgments.
  The jury-selection film and TV controls stay in the review pool even when
  the ranker cannot return them. This prepares a blind review, not a quality
  result. [Review workflow](docs/GLOBAL_ESSENTIALS.md#prepare-a-blind-relevance-review)

- **Discovery evidence gaps.** The offline evaluator can now keep independently
  judged relevant titles in the recall denominator when they lack catalog
  reviews. In a frozen two-intent preview probe it found 1/4 relevant titles
  for a dominant protagonist and 3/4 for a substantial dungeon arc, without
  changing ranking or importing the judgments. [Catalog-gap probe](docs/RECOMMENDATIONS.md#independently-judged-catalog-gap-probe)

- **Preview Attack on Titan finale editions.** A bounded producer/licensee
  audit found four missing identities. Fresh previews and an explicit retained
  upgrade distinguish the two regular parts (16 and 12), the original two
  long specials with cited Japanese broadcast days, and the separately tracked
  theatrical alternate cut. No release events or notices are generated.
  [Finale edition review](docs/evidence/preview-titan-final/README.md)

- **Stock API private-beta rehearsal.** A repeatable loopback test covers ordinary
  verification, attributed offline catalog reads, and isolated exact tracking
  and ratings across stock API restarts. A separate fictional sequel creates
  exactly one in-app alert for the franchise follower. It stays private,
  unread and unique across re-observation and restart. Real calendar days
  remain silent; no live catalog or release delivery is enabled. [Rehearsal and remaining launch gates](docs/RELEASE_BUNDLE.md#rehearse-the-stock-private-beta-path)

- **Recorded finale evidence.** The deterministic dashboard can answer a bounded
  Persian or English finale-date question using the exact finished installment's
  last episode and a dated source. The latest known episode is not a fallback.
  Four reviewed television records have cited examples; Black Clover Season 2
  remains unknown. No release or alert is generated. [Finale evidence](docs/evidence/preview-finales/README.md)

- **Preview watch-list portability.** Fresh local previews with the same reviewed catalog now preserve exact watch-list identities across disposable databases. A restricted PostgreSQL two-database regression checks preview, apply and idempotent replay with distinct owners. Version 2 preserves the separate current season rating only when its season, part and format match the destination catalog. Version 1 remains available. Older retained rehearsal IDs are not rewritten; the watch-list file is not a full data backup.

- **Preview Overgeared.** [The reviewed 2026 TV adaptation](docs/evidence/preview-overgeared/README.md) has a 12-episode count, public in-game progression citations, and two retrospective date-only streaming observations kept separate from later Japanese TV plans. No finale date, track or live alert is inferred.

- **Public style citations.** Catalog details and analysis link only explicitly published citations on current positive non-spoiler reviews. Unmarked and private legacy references remain hidden. Fresh previews show independently reviewed publisher references for the exact Solo Leveling and Shangri-La Frontier seasons. [Curated features](docs/CURATED_FEATURES.md)

- **Style filters and corrections.** Reviewed styles appear in the public title details and catalog filters, separate from provider categories. A separate [season-two review](docs/evidence/leveling-cases/README.md) makes the same contexts searchable on the exact Solo Leveling and Shangri-La Frontier sequels in fresh previews. Announced or unreviewed sequels do not inherit those styles. A five-title offline browser fixture distinguished Solo Leveling and Shield Hero progression outside a game from BOFURI and Shangri-La Frontier progression inside a game. The restricted PostgreSQL duplicate-retirement regression retained compatible style rows and citations, preserved a visible positive and suppressed a withdrawn observation through both title IDs. It rejected stale reviews, overlapping evidence and private dependencies. This is not a catalog coverage or production claim. [Catalog browser filter](https://github.com/khordestan/anime-intelligence/pull/312) · [Reviewed retirement](https://github.com/khordestan/anime-intelligence/pull/316)
- **Release alert consent.** The disposable Dorohedoro test began with an import of the completed first season. Only the account that explicitly chose all linked seasons received the three distinct new-season alerts; the season-one-only account, import-only account and a replay added no notices. The library links directly to the existing settings without following automatically. No sources or delivery channels were activated. [Import and alert regression](https://github.com/khordestan/anime-intelligence/pull/309) · [Library shortcut](https://github.com/khordestan/anime-intelligence/pull/310)
- **Analysis and recommendations.** The dashboard can retry without AI using the original question and release scope. Bounded deterministic Persian queries work for selected catalog topics. A frozen 34-case synthetic run before the Persian improvement scored 19/34 deterministic and 9/34 for the small CPU-local model; those figures are not a production provider or representative result. Withdrawn styles no longer consume Personal Match candidate slots. [No-AI retry and local model pilot](https://github.com/khordestan/anime-intelligence/pull/305) · [Persian questions](https://github.com/khordestan/anime-intelligence/pull/306) · [Personal Match correction](https://github.com/khordestan/anime-intelligence/pull/307)

- **Catalog correction.** Owners can review title corrections for library entries, release follows, and recommendation preferences. A reviewed catalog merge can keep matching metadata, schedule changes, resolved delays, and original and retracted release events from an approved provider. A later correction can also retract an original notice kept by a prior merge. Its notice history and link to the survivor remain available. [Metadata transfer](https://github.com/khordestan/anime-intelligence/pull/263) · [Schedule changes](https://github.com/khordestan/anime-intelligence/pull/265) · [Resolved delays](https://github.com/khordestan/anime-intelligence/pull/266) · [Retraction after merge](https://github.com/khordestan/anime-intelligence/pull/267)
- **Metadata.** The initial three-title Wikidata sample and all 16 titles in the approved expansion passed offline validation. The expansion verified the OVA and ONA series mappings and compared selected facts against seven independent references. The 16 saved records also passed a disposable local import and restricted API checks for exact IDs, title details, alias search, cursor pagination, format filters, and release evidence. The test database was removed. [Provider status](docs/PROVIDERS.md)
- **Secondary episode dates.** Restricted catalog details and analyst answers can show a separately attributed date for one missing episode after explicit review. The workflow preserves the primary source and suppresses ambiguous or stale secondary evidence. [Date approval and withdrawal](docs/CATALOG_SCHEDULE_AUTHORITY.md#approve-or-withdraw-one-missing-date)
- **Offline evaluation.** Discovery, Personal Match, Global Essentials, and the catalog selector have runnable synthetic fixtures. The catalog selector reports coverage by release scope. Catalog field accuracy can list exact missing and mismatched judgments, and Discovery reports gaps in judgment coverage by library evidence. The fixtures verify evaluator behavior. The [six-title publisher-premise probe](docs/RECOMMENDATIONS.md#publisher-premise-quality-probe) checks two different Personal Match intents and shows how losing one reviewed observation drops retrieval and ranking recall even when the title remains relevant. Representative quality metrics require the inputs listed above. [Analyst scope coverage](https://github.com/khordestan/anime-intelligence/pull/268) · [Catalog discrepancy report](https://github.com/khordestan/anime-intelligence/pull/269) · [Discovery judgment coverage](https://github.com/khordestan/anime-intelligence/pull/270)
- **Verification.** Local Go checks passed for the recent corrections and offline tools, with targeted disposable PostgreSQL checks for migrations and release history. Hosted backend, browser, database, and security checks passed on the relevant pull requests. The release display change also passed all 73 local dashboard browser tests. [Release display](https://github.com/khordestan/anime-intelligence/pull/261) · [Latest hosted CI](https://github.com/khordestan/anime-intelligence/actions/runs/47645174774)

## Verification checkpoint

- At `1cce034`, the local PostgreSQL integration suite passed with the race detector and the extended synthetic workload enabled. The dashboard passed 14 unit tests, type checking, an optimized build, and all 60 local Chromium tests with mocked API responses. The hosted checks also passed both browser suites against the Go API and PostgreSQL. [Hosted verification](https://github.com/khordestan/anime-intelligence/actions/runs/46872177917)
- Personal Match evaluation now compares retrieval with and without feedback and identifies unjudged top results for review. [Paired retrieval evaluation](https://github.com/khordestan/anime-intelligence/pull/224) · [Judgment coverage](https://github.com/khordestan/anime-intelligence/pull/225)

- At `cb8e760`, the catalog merge tests passed locally on disposable PostgreSQL with the race detector. Combined incoming side-story and primary metadata preservation also passed hosted [CI](https://github.com/khordestan/anime-intelligence/actions/runs/47088912980), [Security](https://github.com/khordestan/anime-intelligence/actions/runs/47088912925) and [release bundle](https://github.com/khordestan/anime-intelligence/actions/runs/47088913017) checks on commit `74558d9` in [#227](https://github.com/khordestan/anime-intelligence/pull/227).
- Owner reconciliation before canonical merges passed hosted CI and Security on [commit 9b1c398](https://github.com/khordestan/anime-intelligence/commit/9b1c398d9d6ab21f5557416b5d4b0371405d921b): [CI](https://github.com/khordestan/anime-intelligence/actions/runs/47086087761) · [Security](https://github.com/khordestan/anime-intelligence/actions/runs/47086087749).
- Metadata merge tests preserved source attribution through a later import and refused retirement when a private dependency was present. The migration passed local apply, reapply and rollback on an empty disposable database. [Metadata merge](https://github.com/khordestan/anime-intelligence/pull/147)
- The verified-owner Planning correction rejected stale or occupied destinations and invalidated the old entry ID. [Planning correction](https://github.com/khordestan/anime-intelligence/pull/146)
- Private archive questions used owner-scoped monthly aggregates and rejected unsupported questions without returning archive facts. Loopback metrics distinguished analyst quotas and SMTP stages. [Private archive analyst](https://github.com/khordestan/anime-intelligence/pull/144) · [Analyst quotas](https://github.com/khordestan/anime-intelligence/pull/145) · [SMTP CI](https://github.com/khordestan/anime-intelligence/actions/runs/45935569998)

- Direct evidence selection and the schedule attribution regression passed the hosted browser suites. [Analyst CI](https://github.com/khordestan/anime-intelligence/actions/runs/45931278135)
- The two-replica rehearsal included exact staff-name browsing alongside concurrent library writes with 24 synthetic owners and 10,000 credit-bearing titles in the extended local run. [Workload CI](https://github.com/khordestan/anime-intelligence/actions/runs/45931601105)
- Browser rollout tests verified that replicas can read both key generations while writing only the configured primary. [Key rollout CI](https://github.com/khordestan/anime-intelligence/actions/runs/45931817570)

- The pinned `0cbd2e3` release archive passed hosted image integrity, startup, ingress and migration checks. [Hosted bundle](https://github.com/khordestan/anime-intelligence/actions/runs/45899153589)
- Credit diagnostics count presence and missing fields. The offline report separates missing credits from reviewed name-and-role mismatches. [Quality CI](https://github.com/khordestan/anime-intelligence/actions/runs/45898953735) · [Coverage CI](https://github.com/khordestan/anime-intelligence/actions/runs/45899066891)

- Opt-in browser release alerts passed hosted PostgreSQL, browser and recovery checks. The loopback scrape exposes fixed delivery outcome and worker error counters. [Browser delivery CI](https://github.com/khordestan/anime-intelligence/actions/runs/45897674061) · [Browser metrics CI](https://github.com/khordestan/anime-intelligence/actions/runs/45898683471)
- Reviewed credits retain their primary source. Hosted tests covered the spoiler disclosure and browsing by exact staff name. [Catalog credits CI](https://github.com/khordestan/anime-intelligence/actions/runs/45897854771) · [Staff browsing CI](https://github.com/khordestan/anime-intelligence/actions/runs/45898416344)
- Canonical merge review now compares bounded public fields, including known zero episode totals, in the same read-only snapshot as its dependency counts. [Merge review CI](https://github.com/khordestan/anime-intelligence/actions/runs/45898268371)

- Separate season ratings and guarded bulk removal passed hosted PostgreSQL and browser checks, including owner isolation and a stale selection rolling back every removal. [Season ratings CI](https://github.com/khordestan/anime-intelligence/actions/runs/45819022717) · [Bulk removal CI](https://github.com/khordestan/anime-intelligence/actions/runs/45819976580)
- The replica rehearsal rejected a stale retry after the first replica committed and lost its response. The image workflow verified the exact commit and all three image identities before checking startup and migration. [Replica CI](https://github.com/khordestan/anime-intelligence/actions/runs/45820004623) · [Release bundle](https://github.com/khordestan/anime-intelligence/actions/runs/45818993601)
- The HTTP metrics scrape was parsed by promtool and remained absent on the public router. PostgreSQL checks verified the retirement cutoff during synthetic key rotation. [HTTP metrics CI](https://github.com/khordestan/anime-intelligence/actions/runs/45894425612) · [Rotation CI](https://github.com/khordestan/anime-intelligence/actions/runs/45894682951)
- Scoped analyst evidence was verified before the result cap, with local Chromium browser coverage and hosted CI. [Analyst CI](https://github.com/khordestan/anime-intelligence/actions/runs/45894683749)

- The bundled non-root migrator applied and reapplied the embedded migrations on disposable PostgreSQL. The released API archive then reached readiness with restricted credentials. [Release bundle](https://github.com/khordestan/anime-intelligence/actions/runs/45815549546)
- The two-replica HTTP workload passed on disposable PostgreSQL. Local extended coverage used 24 synthetic owners and 10,000 catalog rows. [Hosted CI](https://github.com/khordestan/anime-intelligence/actions/runs/45815684649)
- The unused-placeholder merge verified stale mappings, private dependency refusal, replay and old-ID lookup. The confirmed-track filter verified latest revisions, future-time exclusion and cursor binding. [Placeholder merge CI](https://github.com/khordestan/anime-intelligence/actions/runs/45816727193) · [Confirmed-track CI](https://github.com/khordestan/anime-intelligence/actions/runs/45817025773)

- The release bundle passed image reload, identity, non-root startup and same-origin ingress checks in its [hosted workflow](https://github.com/khordestan/anime-intelligence/actions/runs/45623784315).
- Reviewed continuity withdrawal, stale-review guards and logical restore with an exact migration ledger passed [CI](https://github.com/khordestan/anime-intelligence/actions/runs/45621832418).
- The catalog provider filter and additional analyst topics passed their full hosted checks before merging. [Provider filter CI](https://github.com/khordestan/anime-intelligence/actions/runs/45625482233) · [Analyst topics CI](https://github.com/khordestan/anime-intelligence/actions/runs/45625810430).

- Reviewed title cancellation publication passed [CI](https://github.com/khordestan/anime-intelligence/actions/runs/45617693989) and [Security](https://github.com/khordestan/anime-intelligence/actions/runs/45617694054).
- The committed container build passed [Container smoke](https://github.com/khordestan/anime-intelligence/actions/runs/45618401345), [CI](https://github.com/khordestan/anime-intelligence/actions/runs/45618401237) and [Security](https://github.com/khordestan/anime-intelligence/actions/runs/45618401232). The local dependency build used the Cloud certificate through temporary BuildKit secrets.
- The confirmed-release filter passed focused local PostgreSQL and browser checks, plus [CI](https://github.com/khordestan/anime-intelligence/actions/runs/45619023571) and [Security](https://github.com/khordestan/anime-intelligence/actions/runs/45619023618).
- Three local runs of the mixed HTTP workload passed with the race detector. The same PostgreSQL test passed in [CI](https://github.com/khordestan/anime-intelligence/actions/runs/45619025346), and [Security](https://github.com/khordestan/anime-intelligence/actions/runs/45619025331) passed.
- Release-email alert rules and atomic collector output passed local Prometheus verification. Hosted checks verify the [alert rules](https://github.com/khordestan/anime-intelligence/actions/runs/45618970795) and [collector unit syntax](https://github.com/khordestan/anime-intelligence/actions/runs/45619529062).
- Discovery feature filtering [CI](https://github.com/khordestan/anime-intelligence/actions/runs/45384609599) and [Security](https://github.com/khordestan/anime-intelligence/actions/runs/45384609592) passed on the PR #38 head.
- Release backlog timestamp [CI](https://github.com/khordestan/anime-intelligence/actions/runs/45385322503) and [Security](https://github.com/khordestan/anime-intelligence/actions/runs/45385322497) passed on the PR #39 head.
- Follow pagination [CI](https://github.com/khordestan/anime-intelligence/actions/runs/45385684810) and [Security](https://github.com/khordestan/anime-intelligence/actions/runs/45385684474) passed on the PR #40 head `da89cbf`. Those links verify the PR workflow, while the implementation snapshot above names its squash merge.
