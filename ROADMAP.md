# Anime Intelligence roadmap

Build one product for anime tracking and discovery. [PROGRESS.md](PROGRESS.md) describes the verified runtime and the next work. The [product specification](docs/PRODUCT_SPEC.md) defines the feature areas and the [source policy](docs/DATA_SOURCE_POLICY.md) governs catalog expansion.

## Product requirements

| Area | Target |
| --- | --- |
| Catalog | Comprehensive, current metadata with canonical titles, seasons, franchises, relations, staff, characters, studios, genres, subgenres, themes, demographics and nuanced styles. Preserve reviewed provenance and scope. Keep scheduled airings distinct from confirmed releases and track regional/language availability where licensed. |
| Library | Personal statuses, aggregate and exact per-episode progress, season and series ratings, notes, rewatches, bulk actions and portable data. |
| Release intelligence | Follow seasons or franchises and notify on newly announced seasons, episodes, movies and revised schedules or delays when explicitly confirmed by an approved source. Support delivery with the dashboard closed. |
| Taste and discovery | Separate declared and inferred taste signals with confidence and supporting evidence. Offer Personal Match, Global Essentials independently of personal fit, and Discovery Picks that broaden exploration. Learn from explicit feedback and evaluate retrieval and ranking. |
| Hybrid AI | Keep retrieval, permissions and deterministic ranking inside the application. Provide a natural-language analyst over typed tools with sourced explanations, spoiler controls, model provenance and usage controls. |
| Launch quality | Verified ownership, secure multi-user isolation, export and deletion, licensed sources, bounded and idempotent processing, resilience, observability, reproducible backups and recovery, and explicit authorization for public launch. |

## Partial capabilities

| Capability | Available | Remaining |
| --- | --- | --- |
| Catalog freshness and coverage | Reviewed imports and credits, exact mappings, sourced browse filters, review/retraction tools and quality gates | Licensed comprehensive sources, broader release evidence, active operations and quality objectives |
| Season-level library | Canonical title-level progress, separate series and sourced season-part ratings, viewing passes and reviewed bulk edits | Franchise corrections |
| Alerts | Verified-owner release, announcement, delay, schedule-change and cancellation/correction notices, plus opt-in background email and browser delivery and an upcoming schedule calendar | Production email and browser delivery activation |
| Recommendations | PostgreSQL Personal Match with bounded reaction feedback, paired feedback evaluation, opt-in Global Essentials and paginated Discovery with evidence and unfamiliar-feature exploration | Reviewed Essentials corpus and representative retrieval, ranking and feedback judgments |
| Catalog analyst | Deterministic questions or direct topic selection, two-title comparisons, scoped release evidence and optional model topic selection | Broader application tools and representative model evaluation |
| Production operations | Security tests, synthetic recovery and two-replica rehearsals, loopback API metrics, inactive monitoring examples and verified release artifacts | Independent review, distributed ingress controls, representative load testing, live monitoring, real backup/recovery and deployment automation |

## Milestone 0 — Runnable foundation
- [x] Go API process and graceful shutdown
- [x] Local persistent development store
- [x] Catalog search and detail endpoint
- [x] Tracker create/list/update, episode progress and ratings
- [x] Next.js dashboard
- [x] Go tests, race tests, vet/build and frontend CI
- [x] PostgreSQL canonical schema draft
- [x] Provider-neutral starter catalog seed
- [x] Curated 40-feature product taxonomy
- [x] Authentication credential/session schema foundation (migration 000004; no runtime auth)
- [x] Live PostgreSQL migration execution and runtime repository
- [x] Authentication endpoints and secure bearer-session lifecycle (production security review pending)
- [x] Enforced runtime authorization and tested user isolation

## Milestone 1 — Identity and persistence
- [x] Authentication/session data model and constraints
- [x] PostgreSQL repository interfaces and implementation (catalog, tracker, identity)
- [x] Versioned migration runner and runtime integration tests
- [x] Argon2id password hashing and verification
- [x] Registration, login, logout, session refresh/revocation
- [x] Authorization and user-scoped queries
- [x] PostgreSQL RLS policies and transaction-scoped user context contract (migration 000005; PostgreSQL runtime context implemented)
- [x] Browser authentication UI with in-memory tokens and account-switch isolation
- [x] Session listing and remote session revocation (PostgreSQL API)
- [x] Session-management dashboard controls
- [x] Authenticated password changes with current-password verification and revocation of all existing sessions
- [x] Hashed, purpose-bound password-recovery/email-verification challenge model and redemption
- [x] Recovery/verification delivery, API and dashboard flows with verified-TLS SMTP and mail-enabled browser CI
- [x] Mandatory verified-email policy for PostgreSQL tracker and ratings, with account/recovery access preserved
- [x] Bounded volatile identity-delivery retries with proof-expiry/shutdown handling
- [x] Encrypted durable delivery of issued identity challenges, leased claims and persisted retries
- [x] Encrypted durable request acceptance before challenge issuance, shared queue capacity and atomic consumption
- [x] Bounded inbox/outbox decryption keyring and planned rolling-rotation runbook
- [x] Read-only queue diagnostics command without private data with consistent aggregate snapshots
- [x] Allowlisted queue terminal outcomes with conservative legacy classification
- [x] Bounded Prometheus text export from the queue diagnostic CLI
- [x] Atomic collector snapshots, disabled systemd/Prometheus examples and promtool-tested alert rules
- [x] Queue diagnostics for the database-time key retirement cutoff
- [x] Loopback identity and release SMTP transport outcomes by fixed stage
- [ ] Host activation/target inventory/receiver routing and broader provider telemetry, automated secret rollout and key/backup recovery exercises
- [x] Persisted per-account password-failure window shared across login, password changes, deletion and API instances
- [ ] Production ingress/distributed abuse controls and monitoring
- [x] User data export and password-confirmed deletion (PostgreSQL API)
- [x] Account export/deletion dashboard controls

## Milestone 2 — Catalog and data platform
- [x] Initial feature taxonomy covering story, protagonist, powers, tone, pacing and spoiler-sensitive endings
- [x] Provider capability/approval registry and initial primary-source review
- [ ] Production source-use permissions and licensed network activation (owner approved Wikidata and TVmaze predictions on 2026-12-14; activation needs an authorized environment)
- [x] Offline reviewed snapshot importer with exact external ID mapping
- [x] Bounded explicit-item Wikidata CC0 factual fetch adapter with reviewed OVA and ONA series classes and maxlag backoff
- [x] Bounded reviewed TVmaze season metadata/schedule adapter with attribution and durable source-isolated jobs
- [x] Reviewed staff and character credits with spoiler-gated character browsing
- [ ] Comprehensive approved metadata and release-evidence adapters
- [x] Display reviewed date-only episode release evidence with source links

The Shoboi converter and manual bounded lookup prepare one reviewed UNKNOWN-track broadcast prediction set. It is not a licensed production activation, periodic sync or confirmed availability adapter.

Regional streaming offers and the where-to-watch feature are deferred beyond pre-production. The Iran pilot research is retained for later. [Streaming availability evaluation](docs/AVAILABILITY_SOURCES.md#iran-pilot)

- [x] Opt-in selected neutral metadata observations, full transactional import preview and bounded operator field-change history
- [ ] Raw source snapshots where licensing permits
- [x] Reviewed exact provider identity links with audit/replay protection and public lookup/display
- [x] Explicit reviewed secondary episode-source imports with per-title baselines and preserved metadata authority
- [x] Reviewed label-field choices with retained primary observations, source provenance, restoration and refresh-safe projections
- [x] Reviewed release-year/quarter/format/episode-total choices with atomic projection and retained-episode conflict checks
- [x] Reviewed title/native-name/synopsis/display-status choices with primary-only announcement baselines
- [x] Reviewed unused provider-link retraction with dependency checks, immutable audit and import resurrection fence
- [x] Read-only canonical merge impact inventory for dependencies and aggregate collisions, including differences in owner notes, ratings, progress, watch status, and viewing cycles, plus incoming and outgoing relation collisions and equivalent prequel/sequel links or links blocked by target retractions
- [x] Reviewed canonical placeholder merge with exact identity transfer and public ID redirects
- [x] Public field comparisons in canonical merge impact reviews
- [x] Canonical merge inventory of retained provider relation claims before edge resolution
- [x] Owner-scoped correction across library statuses, including eligible rewatches and reviewed replacement of empty Planning destinations, with exact title selection and explicit note, compatible episode progress, archived viewing passes, and preservation of series ratings and compatible season ratings
- [x] Owner-scoped release follow correction in the dashboard and API with reviewed settings and preservation of a reviewed destination follow with matching or differing settings
- [x] Reviewed correction of one release-follow scope when older records contain both season and franchise follows
- [x] Owner-scoped Discovery feedback and hidden-title corrections with reviewed destinations and preserved reaction timestamps
- [x] Owner-reviewed correction of matching or opposing Discovery reactions while preserving the chosen destination reaction and its timestamp
- [x] Reviewed canonical merge of identical public titles with one transferable primary observation and dependency validation during preview
- [x] Canonical merge reviews flag conflicting release times, predictions and indirect continuity cycles
- [x] Reviewed canonical merge preserving multiple approved side-story relationships, including matching provider metadata for outgoing or incoming side-story claims, or archiving a single equivalent duplicate
- [x] Reviewed canonical merge preserving prediction and confirmed schedule histories without published events, with their provider mapping
- [x] Reviewed schedule merge retaining matching published episode, schedule-change, and reviewed delay events, including schedule changes before confirmation and the provider's observation timestamp without replaying delivery
- [x] PostgreSQL verification that published release merges preserve completed email and push records, block pending delivery, and allow later releases
- [x] Reviewed metadata merge preserving an original season announcement without replaying delivery
- [x] Reviewed metadata merge preserving original cancellation and correction events, including corrections published after the merge
- [x] Reviewed merge preserving matching primary metadata, schedules, and eligible published events from a full provider import
- [x] Reviewed metadata merge preserving selected and restored catalog fields, including scalar choices, and their original audit payloads
- [x] Aggregate canonical merge review for opposing or matching Discovery reactions and overlapping hidden-title preferences
- [x] Aggregate canonical merge review for conflicting follow scopes, release tracks, and schedule-notice consent
- [x] Reviewed canonical merge preserving primary metadata and provider-backed side-story claims in both directions in one transaction
- [x] Preview dependency checks for claimed side-story merges, including private records and published events, with redacted operator diagnostics
- [x] Read-only canonical merge inventory for current and previously retained release events, including conflicts between published releases and latest confirmations
- [x] Reviewed retargeting of earlier unused placeholder redirects with preserved audit and direct public resolution
- [x] Reviewed retargeting with a compatible primary metadata observation and earlier metadata-only redirects
- [x] Reviewed retraction of a published episode notice contradicted by a newer revision, with candidate discovery, revised confirmation details, support for notices retained by earlier merges, preserved history and replay prevention
- [x] Reviewed merge preserving episode retractions, original public notices, revised confirmations across tracks, matching primary metadata, verified schedule changes and resolved delays from one approved provider
- [x] Owner-reviewed combination of duplicate library notes, progress, ratings, and archived viewing passes
- [ ] Canonical entity merges with dependent-data correction/retraction
- [x] Reviewed offline observation ingestion with evidence/confidence and conservative non-spoiler series scope
- [ ] Real evidence corpus and broader reviewed scope coverage
- [x] Read-only source/attempt/per-title freshness and metadata-presence diagnostics
- [x] Aggregate catalog freshness/metadata-presence Prometheus diagnostics with parser CI
- [x] Read-only catalog credit presence and missing-field counts in diagnostics and metrics
- [x] Offline catalog field accuracy scoring and discrepancy review against independent reviewed snapshots
- [x] Atomic catalog metrics snapshots and inactive collector service examples
- [x] Aggregate catalog fetch-outcome metrics and inactive failure alert
- [x] Offline catalog quality gates for reviewed accuracy and field presence, including per-track title coverage
- [x] Offline presence and reviewed accuracy gates for staff and character credits
- [x] Offline reviewed schedule and confirmed release accuracy gates by exact episode and track
- [x] Offline coverage and reviewed accuracy gates for source-backed confirmed episode dates
- [x] Offline preview of additions, corrections and removals to confirmed calendar dates and their source links, with retained and skipped date counts in database import previews
- [ ] Catalog SLOs/alert activation, field accuracy and completeness evaluation
- [x] Validated canonical prequel/sequel graph and named bidirectional direct continuity navigation
- [x] Bounded public transitive prequel/sequel API and dashboard browsing with source labels and cap warnings
- [x] Combined sourced-category/format/status/year/quarter catalog filters with explicit dashboard controls and bounded result expansion
- [x] Bounded available-value facets and explicit dashboard label discovery
- [x] Offset navigation hints and dashboard filtered paging with retry
- [x] Stable cursor pagination for the public catalog API
- [x] Dashboard cursor navigation with destination retry
- [x] Confirmed-release catalog filter based on latest observed episode and track facts
- [x] Exact primary metadata provider filter and catalog provider suggestions
- [x] Track-specific confirmed-release browsing with stable cursor boundaries
- [x] Exact sourced season and split-part filters for catalog browsing
- [x] Browse by exact reviewed staff name with source-backed suggestions
- [x] Broader catalog browsing by exact sourced character name with explicitly requested spoiler-labeled suggestions
- [x] Reviewed prequel-to-sequel retraction with reciprocal scope, immutable audit and import replay fence
- [x] Reviewed continuity additions with transactional cycle checks and source attribution

## Milestone 3 — Tracker completeness
- [x] Transactional owner-scoped tracker removal API with ratings/progress cleanup
- [x] Dashboard removal confirmation, retry/cancel and browser isolation coverage
- [x] Exact episode selections per canonical season/title, separate from aggregate count mode
- [x] Dashboard exact-episode editing
- [x] Completed-pass archives, conditional rewatch starts and dashboard history
- [x] Library title search, status/rating filters and explicit title/rating/episode ordering
- [x] Sourced season and split-part numbering in catalog details
- [x] Private tracker notes with conflict detection and dashboard editing
- [x] Separate ratings for sourced canonical seasons and split parts
- [x] Atomic, viewing-pass-guarded bulk status edit API
- [x] Dashboard bulk status editing with stale-entry recovery
- [x] Versioned current watch-list export and dashboard download
- [x] Atomic, add-only watch-list import API
- [x] Dashboard watch-list import and API preview
- [x] Atomic bulk series ratings API
- [x] Dashboard bulk series ratings
- [x] Atomic bulk one-episode progress for count-mode tracker entries
- [x] Atomic bulk update to reviewed known episode totals for count-mode tracker entries
- [x] Atomic bulk clearing of current series ratings
- [x] Atomic bulk library removal with explicit title review and current-entry checks
- [x] Transitive linked-season follows with explicit per-title scope

## Milestone 4 — Release intelligence
- [x] Transactional offline schedule ingestion and revision history
- [x] Public episode schedule revision pages with per-track source attribution
- [x] Offline schedule-move preview across reviewed snapshot pairs
- [x] Opt-in bounded Wikidata factual synchronization with persisted source due time
- [x] Durable explicit-ID Wikidata jobs, per-title scheduling, bounded retries and fenced atomic import acknowledgement
- [ ] Broad approved metadata synchronization and catalog discovery
- [x] Durable post-baseline season-announcement and confirmed episode-release detection
- [x] Owner-scoped polling in-app episode notifications and per-follow release tracks
- [x] Dashboard notification controls, unread filters/counts, bulk read and backlog catch-up timestamp
- [x] Keyset pagination for the verified follows API and dashboard, with per-title subscription lookup
- [x] Followed schedule calendar with latest revisions, track/scope filters and explicit unconfirmed labels
- [x] Verified-owner release email consent API
- [x] Opt-in background release email with a leased queue and bounded retries
- [x] Atomic release email metrics textfile and disabled collector service examples
- [x] Aggregate release email queue diagnostics in JSON and Prometheus text
- [x] Disabled release email scheduler freshness, overdue-scan and exhaustion alert rules with Prometheus tests
- [x] Opt-in durable background browser release alerts with encrypted device subscriptions
- [x] Loopback browser delivery outcome and worker error counters
- [x] Inactive browser delivery target and worker error alert rules with Prometheus tests
- [x] Two-key browser subscription reads for staged encryption-key rollout across replicas
- [x] Transactional browser subscription resealing during regular worker scans
- [ ] Production release email and browser delivery activation
- [x] Durable canonical release-event and owned notification duplicate suppression

## Milestone 5 — Taste intelligence
- [x] Owner-scoped declared preferences and bounded runtime rating-derived profile signals
- [x] Private library status and rating distribution summary
- [x] Private library progress estimates and separate season rating analytics
- [x] Explain inferred feature signals with contributing rating counts
- [x] Grounded comparison of shared genre and studio labels in catalog analysis
- [x] Explain inferred feature signals with recent contributing title ratings
- [x] Private comparison of paired series and season or split-part ratings
- [x] Private library summary of prior completed passes and active rewatches
- [x] Broader explainable analytics with verified-owner monthly viewing history and archived rating averages
- [x] Deterministic Personal Match ranking core (pure Go, explainable, unit-tested)
- [x] Verified-owner PostgreSQL Personal Match API with conservative curated non-spoiler evidence
- [x] Preference editing and evidence-backed Personal Match dashboard
- [x] Candidate retrieval by profile overlap with eligible curated evidence
- [x] Offline retrieval-cap evaluation on held-out judgments
- [ ] Richer curated evidence coverage and representative retrieval evaluation
- [x] Evidence-backed cold-start Discovery lane with keyset pagination, curated feature labels/filtering and add to Planning
- [x] Offline Global Essentials ranking rubric and evaluator
- [x] Optional Global Essentials API and dashboard lane for reviewed manifests
- [x] Discovery ranking and result labels for curated features missing from the caller’s library
- [x] Offline Discovery evaluation of coverage and unfamiliar-feature rankings against held-out judgments, reported by library evidence with judgment coverage and unjudged-result counts
- [x] Offline Global Essentials evidence and judgment coverage, including cohort diagnostics and a review list across both rankings
- [x] Reproducible synthetic fixtures checked through the four offline evaluation commands
- [ ] Reviewed Global Essentials corpus and representative Discovery ranking evaluation
- [x] Confirmed in-app movie release notices for eligible follows
- [x] Opt-in in-app notices for reviewed earlier and later schedule moves
- [x] In-app title cancellations backed by explicit reviewed primary evidence
- [x] Explicitly reviewed corrections of published in-app title cancellations
- [x] Explicit reviewed episode-delay notices backed by an approved source and exact schedule revision
- [x] Personal Match dashboard result-limit control using the existing API
- [x] Dashboard notification filtering by event type, combined with unread and history controls
- [x] Catalog details from in-app release notices, including canonical title redirects
- [x] Offline Personal Match ranking evaluator with repeatable fixtures and a baseline
- [x] Private Discovery title feedback with editable saved reactions and bounded explainable Personal Match learning
- [x] Paired offline Personal Match evaluation with and without title reactions
- [x] Paired feedback evaluation of ranking and capped retrieval grouped by reaction direction, with unjudged result counts and candidate IDs for review
- [ ] Representative feedback learning evaluation datasets

## Milestone 6 — AI and discovery
- [x] Read-only catalog evidence tool with bounded topic selection and source attribution
- [x] Opt-in model-assisted catalog topic selection
- [x] Deterministic and model-selected catalog topics for native title, release quarter and demographics with source attribution
- [x] Analyst scope for exact episode and release-track evidence
- [x] Choose a supported evidence topic directly with a bounded deterministic request
- [x] Tool-constrained analyst for public catalog questions and private viewing history and archive ratings
- [x] Two-title catalog comparison with sourced numeric explanations
- [x] Shared OpenAPI response schemas for deterministic and assisted catalog evidence
- [x] Analyst evidence for confirmed release observations and upcoming predictions with per-track attribution
- [x] Analyst evidence for confirmed calendar dates with source links and episode-only scoping
- [x] Analyst evidence for direct attributed prequel and sequel links
- [x] Analyst evidence for reviewed staff names and roles with primary source attribution
- [x] Analyst evidence for sourced season and split-part numbers, distinct from airing quarter
- [x] Evidence-grounded explanations across catalog facts, release observations, continuity and non-spoiler curated feature tools
- [x] Owner-scoped Personal Match dismissals and dashboard undo
- [x] Discovery hide/restore and add-to-Planning feedback
- [x] Explicit feature feedback from Discovery through the private Personal Match preference controls
- [x] LLM provider abstraction, OpenAI adapter and process-local usage controls
- [x] Shared PostgreSQL model budgets across API replicas
- [x] Offline analyst topic evaluation against reviewed judgments with recorded model output replay
- [x] Loopback analyst quota and provider outcome metrics with fixed stage labels
- [x] Paired offline model evaluation with a matched deterministic baseline and abstention diagnostics
- [x] Offline selector evaluation with the catalog analyst’s runtime release scope rules, paired exact outcomes, and coverage by scope
- [ ] Representative model evaluation and deployment quota tuning

## Milestone 7 — Production readiness
- [x] Request-log redaction and bounded live dependency/security-schema readiness checks
- [x] Loopback-tested ingress source limits for credential and model endpoints
- [x] Loopback API request counts, response classes, rate-limit counts and latency histograms
- [x] Browser delivery configuration gauge and inactive alert for disabled marked workers
- [ ] Production ingress configuration, independent security review and broader observability
- [x] Bounded removal of sessions and identity proofs seven days after expiry, revocation or use, enforced by forced RLS
- [x] Synthetic PostgreSQL logical restore/key recovery and offline credential-fencing CI drill
- [x] Isolated PostgreSQL physical base backup and archived WAL restore across segments to a named recovery point, verifying deletion replay
- [ ] Real backup/key storage, post-snapshot deletion/security reconciliation, PITR and recovery objectives
- [x] Synthetic PostgreSQL release backlog bursts, isolation and overlapping franchise-path performance test
- [x] Concurrent synthetic HTTP catalog and private library workload with atomic progress retry checks
- [x] Synthetic two-replica dashboard workload with route latency percentiles and a larger opt-in profile
- [x] Two-replica retry rehearsal after losing a committed HTTP response, including concurrent progress and shared logout after a replacement joins
- [x] Sourced catalog filters under concurrent two-replica dashboard load
- [ ] Representative load and reliability tests
- [x] Browser auth/account-switch/local-mode tests and transport race tests
- [x] Full-stack browser tests against the real PostgreSQL API (dedicated disposable CI database and restricted runtime role)
- [x] Non-root application container builds and isolated startup smoke checks
- [x] Commit-tagged application image bundle with checksums and isolated archive reload verification
- [x] Explicit PostgreSQL requirement for hosted API startup
- [x] Separate non-root migrator image with an isolated rehearsal of reapplication and restricted API readiness
- [x] Reusable release archive verification against an explicitly approved commit
- [x] Release bundle rehearsal checks the exact migration ledger against candidate source
- [x] Rehearse prior API startup against the upgraded schema without database rollback, and verify all migration pairs and the resulting public schema inventory in CI
- [x] Bounded ingress smoke-test requests and hosted job runtime
- [x] Release rollout and application rollback runbook
- [ ] Environment-specific deployment automation and operational rehearsal
