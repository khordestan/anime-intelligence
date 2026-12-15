# Independent security review packet

**Prepared 2026-12-13 for a reviewer who has not worked on the project.**
The roadmap and [private-beta gate 4](PRIVATE_BETA_READINESS.md#gate-status)
both require an independent security review before real accounts. This
packet gives that reviewer the scope, the trust boundaries, where each
control lives, a generated database inventory and the open questions.
It is not itself a review and claims no result.

## Scope

| In scope | Entry point | Notes |
| --- | --- | --- |
| REST API, PostgreSQL mode | `cmd/api`, `internal/httpapi`, `internal/platform/postgres` | Multi-user mode. Startup fails closed if the database contract is not met |
| Dashboard | `web/app`, `web/lib/api.ts` | Next.js client. Bearer and proof values are kept in memory only |
| Identity mail and release delivery | `internal/platform/identitymail`, `internal/platform/releasepush`, release email queue | Optional. Encrypted payloads in leased PostgreSQL queues |
| Catalog worker | `cmd/worker`, `internal/platform/catalogsync`, `internal/providers` | Idle by default. Explicit-ID Wikidata and TVmaze jobs only |
| Schema, roles and migrations | `migrations/`, `deployments/*-role.sql`, `cmd/migrate` | See the [inventory](evidence/security-inventory.md) |
| Release artifacts | `Dockerfile`, `scripts/*release*`, `deployments/ingress` | Non-root images and an example same-origin ingress |

Out of scope for now: JSON mode (single-user, loopback-only development), the
local preview command's synthetic accounts, and any hosting environment,
which does not exist yet.

## Assets and actors

| Asset | Where it lives | Protection |
| --- | --- | --- |
| Passwords | `users.password_hash` | Argon2id (64 MiB, t=3, p=2), with a bounded profile accepted on verify |
| Bearer sessions | `auth_sessions` | Random opaque tokens. Only SHA-256 digests are stored. 24-hour expiry, single-use refresh. Dead rows are deleted after seven days |
| Recovery and verification proofs | `auth_challenges`, `identity_outbox` | Digests in challenges. Proofs exist only inside AES-256-GCM outbox envelopes, with keys outside PostgreSQL |
| Private library, ratings, notes, follows, feedback | 19 private tables | Forced RLS, explicit owner predicates, verified-email product gates |
| Push subscriptions | `release_push_subscriptions` | Encrypted payloads, two-key staged rotation, endpoint digests |
| Catalog integrity | Catalog, provenance and audit tables | Separate writer, curator, mapper, retractor and merge-reviewer roles. Most changes go through reviewed security-definer functions |
| Model spend | Analyst budget tables | Per-owner and global PostgreSQL budgets |

| Actor | Can do | Must not be able to |
| --- | --- | --- |
| Anonymous client | Read the public catalog. Register, log in, request recovery | Read or infer private data, or exhaust others' password budgets indefinitely |
| Unverified account | Manage its own sessions, password, export and deletion | Use library, alert or recommendation features |
| Verified owner | Use their own private features | Touch another owner's rows, by API or by guessing IDs |
| Catalog operator roles | Run the narrow reviewed operations each role is granted | Read private data or escalate to the owner |
| Migration owner | Apply schema changes | Be used by the API at runtime. Startup rejects owner, superuser and BYPASSRLS connections |
| External services (SMTP, push, model, providers) | Receive only what each request needs | Receive bearer tokens, raw proofs in logs, or private data beyond the request |

## Controls and where to verify them

| Control | Implementation | Tests and drills |
| --- | --- | --- |
| Runtime role contract | `validateRuntimeRole` in `internal/platform/postgres/database.go`; `checkRuntime` in `readiness.go` | `TestMissingForcedRLSRejectsStartup`, readiness tests |
| Identity from verified sessions only | `internal/platform/postgres/sessions.go`, `auth.go`. Transaction-local `app.user_id` | `TestPostgresRuntime`, `TestConcurrentSessionRotation`, `TestHTTPPostgresIsolation` |
| Lock ordering (account → session or proof → owner) | `sessions.go`, `identities.go`, release follow and poll paths | Concurrency regressions in `internal/platform/postgres` |
| Password hashing and budgets | `internal/platform/password`, `login_budget.go` | Password and lock-window tests |
| Encrypted queues and key rotation | `internal/platform/identitymail/cipher.go`, `request_cipher.go`, `release_push_queue.go` | Queue tests and the [key rotation runbook](IDENTITY_KEY_ROTATION.md) |
| Request-log redaction and response headers | `internal/httpapi/router.go` | `request_logging_test.go`, `response_security_test.go` |
| CORS | `corsMiddleware` in `router.go`: local development origins only | `router_test.go` |
| Export and deletion | `internal/platform/postgres/account.go` | Export and deletion integration tests and the full-stack identity browser suite |
| Dead credential removal | `credential_cleanup.go` in `internal/platform/postgres` and `cmd/api`; migration 000077 policies | `TestPurgeExpiredCredentialsRemovesOnlyStaleRows`, `TestPurgeExpiredCredentialsIsBounded`, `TestReadinessRequiresCredentialCleanupPolicies` |
| Recovery and credential fencing | `deployments/recovery-fence.sql`, [backup recovery](BACKUP_RECOVERY.md) | Synthetic logical and physical recovery drills in CI |
| Supply chain | Pinned Go and Node versions, `npm ci`, CodeQL, dependency review, `govulncheck` | The `Security` and `CI` workflows |

The full contract is in [identity security](IDENTITY_SECURITY.md) and the
[PostgreSQL runtime guide](POSTGRES_RUNTIME.md).

## Database inventory

Generate it on a disposable PostgreSQL server:

```sh
INVENTORY_ADMIN_URL='postgres://admin@127.0.0.1:5432/postgres?sslmode=disable' \
  scripts/security-inventory.sh --disposable-server > inventory.md
```

The checked-in [inventory](evidence/security-inventory.md) was generated on
2026-12-15 from 78 migrations and 11 role scripts on PostgreSQL 16.15, built
by a schema owner without superuser, as on a managed host. CI uses
PostgreSQL 17, so regenerate it there for the review. In summary:

- 11 application roles. None is a superuser, none bypasses RLS, none can
  create roles or databases, and none inherits.
- 19 tables have RLS enabled and forced, with 31 policies between them. The
  remaining public tables hold catalog, operator and audit data, and their
  access is controlled by grants.
- 38 security-definer functions, none owned by a superuser. All pin `search_path`, and no application
  role can create objects in `public`. 10 of them run with
  `row_security=off`. 31 can be executed by one operator role, the other 7
  only by their owner.
- `anime_runtime` holds grants on 28 tables, and each operator role holds
  grants only for its own task.

## Findings from preparing this packet

These came up while building the inventory. They are for the reviewer to
weigh, not conclusions.

1. **Migrations required a superuser owner. Resolved on 2026-12-15.** A
   non-superuser owner failed at `000027`, because forced RLS applies to the
   owner while that migration disables row security. With `BYPASSRLS` added,
   it failed at `000033`, because attaching a custom parameter to a function
   needs a superuser. With the owner's approval, the redundant function-level
   setting was removed from 13 applied migrations under a checksum allowlist,
   and migration 000078 converges older databases. See
   [the runtime guide](POSTGRES_RUNTIME.md#non-superuser-schema-owner-migration-000078).
   The schema owner now needs only `BYPASSRLS` and `CREATEROLE`, so
   security-definer functions no longer run as a superuser. They still run as
   an owner that bypasses RLS, so the existing mitigations remain essential:
   pinned `search_path`, no `CREATE` on `public` for application roles,
   `EXECUTE` revoked from `PUBLIC`, and grants to single operator roles.
2. **The global password gate can be exhausted.** The process-wide burst of
   ten attempts bounds hashing cost, but one client can deny logins to
   everyone on that instance. Per-account locks can also lock out a known
   address. Both are documented. Distributed source limits belong at the
   ingress, which is not configured yet.
3. **Ambiguous SMTP failures can duplicate a message.** Delivery is
   at-least-once by design. A duplicate contains the same proof, which
   stays single use.
4. **No production ingress or TLS termination exists.** The nginx example is
   for same-origin rehearsal only. HSTS, request size limits at the edge and
   source-IP rate limits are open.

## Owner decisions (2026-12-14)

- **No independent review before the first beta.** The owner accepted the
  risk of starting a private beta of fewer than ten invited people without an
  independent reviewer. Nobody independent of the agent that wrote the code
  will have checked account isolation and authentication before real data
  exists. This packet stays ready for a later review, which is still required
  before any wider audience.
- **Managed PostgreSQL.** The intended host is a managed service (Supabase or
  Neon), which provides no superuser. Finding 1 blocked the beta until
  migrations applied under a non-superuser owner. That is now resolved.

## Questions for the reviewer

1. Is the security-definer model acceptable with an owner that has
   `BYPASSRLS`? If not, which functions should move first?
2. Do the RLS policies, together with the explicit owner predicates, close
   cross-owner access on every private route, including bulk and relink
   endpoints?
3. Are bearer tokens in browser memory, without cookies, adequate for the
   dashboard's threat model, given XSS exposure?
4. Is the encrypted-queue key handling (keys outside the database, bounded
   decryption keyring, staged rotation) sound for the intended host?
5. What ingress controls should be mandatory before any real account?

## Known gaps already tracked

Distributed rate limiting, TLS and ingress
configuration, live monitoring and alert routing, automated secret rotation,
real backup and key storage with measured recovery objectives, and
post-snapshot deletion reconciliation. See the [roadmap](../ROADMAP.md),
milestones 1 and 7.
