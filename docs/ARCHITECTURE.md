# Architecture

The first release is a modular monolith. The API and worker are separate processes that share domain packages. Avoid microservices until scale or deployment boundaries justify them.

## Current runtime
- `internal/httpapi` wires versioned REST routes. Domain handlers and ranking logic live in `internal/modules` (`catalog`, `tracker` and `intelligence`). Source-specific normalization lives in `internal/providers` (Wikidata, TVmaze, Jikan, MADB and Shoboi).
- `internal/platform/store.Repository` is the request-aware persistence boundary; a local JSON adapter is available for single-user development.
- `internal/platform/postgres` implements catalog, tracker, release follows and notifications, recommendations, analyst budgets, credentials and session persistence. Every private repository operation resolves a verified bearer token and runs inside a transaction with local RLS context.
- Next.js consumes the versioned REST API.
- The catalog worker is idle by default and runs approved, explicit-ID Wikidata or TVmaze jobs when configured. Identity mail runs in the API through an encrypted PostgreSQL request inbox (committed before HTTP 202) and an encrypted mail outbox, with leased issuance/delivery workers. Opt-in release email and browser delivery use their own leased queues.
- Embedded, checksummed PostgreSQL migrations (`migrations/`, 77 numbered up/down pairs at this checkpoint) define the canonical data model, auth/session primitives, release, recommendation and curation state, and forced row-level security. Startup and `/readyz` require the restricted runtime role and forced RLS on 19 private tables. The API selects PostgreSQL when `DATABASE_URL` is configured and establishes transaction-scoped identity from server-verified session digests. Count the files in `migrations/` rather than relying on this snapshot.

## Target architecture
- Go REST API with explicit modules: identity, catalog, tracker, preferences, recommendations, notifications.
- PostgreSQL as the system of record; parameterized pgx queries and embedded checksummed migrations currently implement the persistence boundary. Reconsider sqlc when the query surface grows.
- Redis only when caching, rate limiting, or durable job coordination is justified.
- Provider adapters normalize external data into canonical entities with provenance.
- LLMs receive constrained application tools and evidence; they never query the database directly.

## Identity and security boundary
- Migrations `000004_auth_sessions` and `000005_row_level_security` add case-insensitive email uniqueness, password-hash storage, account security metadata, hashed session-token records, and forced per-user RLS policies.
- The intended password format is Argon2id PHC; the database stores only an encoded hash, never plaintext.
- Raw random session tokens are returned once and only SHA-256 digests are persisted.
- Account export uses a repeatable-read snapshot; password-confirmed deletion uses an exclusive account lock and foreign-key cascades. All session-backed transactions acquire account state locks before session locks.
- PostgreSQL mode implements login, registration, token rotation/revocation, authorization, and a bounded process-wide password gate. Cookie authentication is unsupported; explicit bearer headers avoid ambient-cookie CSRF. Production abuse controls and independent review remain pending.
- User identity must come from a verified server-side session, never a client-supplied user ID.
- User-owned data must be scoped by authenticated user ID in every query. Migration `000005_row_level_security` installs forced RLS policies using `app.user_id`; the PostgreSQL runtime sets this trusted context within each session-verified private transaction. RLS is defense in depth, not a substitute for correct application authorization.

See [IDENTITY_SECURITY.md](IDENTITY_SECURITY.md) for the application security contract.

## Important boundary
The current JSON store is single-process and single-user. It is not safe for public deployment or multiple API replicas. PostgreSQL mode is covered by authentication/isolation tests, but production release still requires security hardening and review.

## Catalog and release pipeline

Offline provider conversion feeds the validated neutral snapshot contract. An explicitly approved administrator source import serializes catalog writes, resolves exact provider IDs and atomically records latest structured provenance, continuity relations, schedule revisions, canonical event keys and source high-water marks. Title-level prior observations determine release backfills; unrelated partial-feed updates cannot hide a title's eligible release. There is no name-based entity merging. Bounded Wikidata and TVmaze network adapters require opt-in configuration, source approval and explicit reviewed inputs where applicable.

Public catalog details use a repeatable-read snapshot. Private progress distinguishes aggregate counts from exact episode sets on the existing forced-RLS table. Verified owners follow individual titles or transitive prequel/sequel components. Polling materializes only the current user's eligible events; a unique event/channel key suppresses duplicates, and existing RLS/export/deletion boundaries apply. Account → session → per-account advisory lock ordering serializes subscription changes and polling. PostgreSQL statement timeout bounds graph query work. This is in-app polling, not asynchronous mail/push.

## Viewing passes, notes and followed schedules

Completed-pass history uses a forced-RLS private table. Conditional rewatch starts archive current count/exact progress and rating, then reset/increment the owned tracker pass atomically. Runtime has SELECT/INSERT only on archives, which cascade with tracker/account deletion and participate in export/recovery. Current dashboard progress/status edits carry expectedCycle; legacy omission retains unconditional semantics.

Private notes use existing tracker storage and optimistic timestamp checks under the tracker lock. They remain across viewing passes and do not enter model/taste features. Catalog JSON retains themes and demographics as separate provider labels. The followed calendar reads one verified-owner snapshot, expands only canonical continuity, selects latest schedule revisions before date filtering and bounds work/results. It does not materialize notifications or infer availability.
