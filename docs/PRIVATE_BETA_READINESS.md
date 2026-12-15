# Private beta: evidence and remaining gates

The local preview is available for synthetic testing. A private beta with real
accounts is **not ready or authorized**. Even an invite-only environment
handles personal data; it is not the local preview with different ports.
The [product scope](PRODUCT_SPEC.md) and [full roadmap](../ROADMAP.md) are
unchanged. Passing a small cohort would not establish full catalog coverage,
recommendation quality, or public launch readiness.

## What we can verify now

| Critical workflow | Evidence on a clean, disposable setup | What the check does not prove |
| --- | --- | --- |
| Track a series and its separate seasons | The local catalog exposes exact editions and separate totals. The stock API/browser rehearsal verifies two test owners’ separate progress and ratings after restart, and checks exact private exports, deletion and session invalidation without affecting the other owner. | Durable operations on the intended beta host, or isolation against an independently reviewed target configuration. |
| Find and explain matching titles | The fresh preview has 171 real editions, 126 known totals among 136 episode-format editions, 68 editions with a genre, and 27 with a reviewed style. The reviewed filters and deterministic analyst can return source-backed answers for specific cases. | Missing genre/style coverage, representative discovery or model quality, or a full and current catalog. |
| Follow a past series for a new season | In the stock rehearsal, reviewed Dorohedoro historical days create no notice. Only the test owner following a different fictional franchise across seasons gets its simulated sequel notice. Replay and restart preserve exactly one notice. | A permitted, current source with exact title/season/episode/track confirmations, or any real delivery. |
| Operate and recover | The repository rehearses migrations, restricted roles, synthetic recovery, and application rollback checks. The stock API also resumes verified private sessions after a disposable database restart. | A target-specific backup or key recovery, monitoring, launch approval, or a safe restoration of real account state. |

[Fresh preview audit](CATALOG_METRICS.md#audit-the-fresh-local-preview-catalog-readers-actually-see)
· [Stock API and browser rehearsal](RELEASE_BUNDLE.md#rehearse-the-stock-private-beta-path)
· [Local setup](../README.md#disposable-postgresql-preview)

## Shortest path to a beta decision

1. **Freeze the supported cohort and evidence before scoring it.** Record
   exact edition IDs, geography/track when relevant, the fields the beta
   promises to cover, and how gaps will be shown. Verify the rights to retain,
   display and process each field, including permitted retention, attribution
   and access limits. The reviewed offline samples are not live-source
   authorization. No provider, network job or contact follows from this step.
2. **Prove the supported catalog and release paths offline.** Compare an
   independently reviewed reference to the exact candidate IDs and comparable
   observation dates. Include complete, split, returning and undated season
   cases, and record mismatches and missing rows rather than selecting only
   successful examples. For episode fields, consider a minimum rate of fully
   correct reviewed editions as well as a per-episode rate, so a long show
   cannot hide a failure on a short or returning season. Keep historical days
   and forecasts distinct from timed confirmations. For any live-alert claim,
   require an approved source with confirmed event observations and scope,
   and verify replay, correction,
   and no alert on absence or ambiguity. Existing guards and dry runs do not
   authorize activation. [Source policy](DATA_SOURCE_POLICY.md) ·
   [Offline comparison](CATALOG_METRICS.md#offline-field-accuracy)
3. **Keep the supported intelligence modes honest.** Freeze the question or
   search intent and exact cohort before scoring; use separate, blind judgments
   and report missing evidence and unjudged results. Validate deterministic
   sourced answers and abstentions first. An optional model may remain off
   until representative grounded and abstention cases are reviewed; a synthetic
   model replay does not pass that gate.
   [Discovery review](RECOMMENDATIONS.md#prepare-a-blind-discovery-review) ·
   [Personal Match review](RECOMMENDATIONS.md#prepare-a-blind-personal-match-review) ·
   [Analyst evaluation](CATALOG_ANALYST.md#evaluate-topic-selection-offline)
4. **Before allowing any real account, require an approved private
   environment.** Rehearse the exact candidate and access configuration:
   private ingress, verified identity, restricted roles, cross-account
   denial, export and deletion, monitoring, backup/key restoration and
   a stop or rollback procedure. Record the approved operator, commit,
   audience, source scopes and decisions to enable or withhold each
   delivery channel. Email/push require their own authorization, verified
   configuration and owner opt-in.
   [Security status](IDENTITY_SECURITY.md#implemented-limits-and-remaining-launch-work)
   · [Controlled rollout](RELEASE_BUNDLE.md#plan-a-controlled-rollout)

Record a passing artifact or an explicit blocked/not-evaluated result for
each gate. Missing evidence is not a pass. In particular, keep the preview
synthetic-only while the real-account gate is open. If current release
confirmations cannot be supported, report that gap rather than advertising
live alerts. Where-to-watch and the Iran pilot remain deferred.

## Gate status

Recorded 2026-12-13 and updated 2026-12-14 with the owner's decisions. Update this table whenever a gate's evidence changes.
"Open" means the gate has not passed. Missing evidence is never a pass.

| Gate | Status | Evidence so far | Next action |
| --- | --- | --- | --- |
| 1. Freeze the cohort and rights | Approved 2026-12-14, with a condition | [Approved scope and field-rights table](PRIVATE_BETA_SCOPE.md) over the frozen ten-edition cohort | Record a qualified review of source terms before the first real account. The frozen cohort check passed on a fresh preview on 2026-12-15 ([run](https://github.com/khordestan/anime-intelligence/actions/runs/49522647653)) |
| 2. Prove catalog and release paths offline | Open, partially evidenced | Frozen cohort audit; a TVmaze second-source result for all ten editions; MADB and bangumi-data cross-checks of slices | Independent reference comparison for the full cohort. Under [decision D3](SOURCE_DECISION_BRIEF.md#recorded-decisions) the beta makes no live-alert claim. A [manual confirmation pilot](RELEASE_CONFIRMATION_PILOT.md) measures review effort from the first broadcast on 2027-01-10 |
| 3. Keep intelligence honest | Not evaluated | Blind Discovery, Personal Match and Global Essentials packets; 16 frozen bilingual analyst questions | The owner is finding a reviewer who has not seen the rankings. Until judgments are scored, the beta labels Discovery, Personal Match and Global Essentials as experimental and unevaluated. Keep the model off |
| 4. Approved private environment | Open, direction chosen 2026-12-14 | Synthetic recovery, restricted roles and rollback rehearsals in CI; [security review packet](SECURITY_REVIEW_PACKET.md) | Owner chose managed PostgreSQL (Supabase or Neon) and fewer than ten invited people, and accepted the risk of no independent review before that beta. Migrations now apply without a superuser owner (migration 000078). Next, rehearse on the target and name the operator |

Source choices that affect gates 2 and 4 are summarized in the
[source decision brief](SOURCE_DECISION_BRIEF.md).

## Reproduce the offline starting point

The [frozen ten-edition offline cohort](evidence/private-beta-offline-cohort/README.md)
can be run against the disposable preview already running on your machine
with `go run ./cmd/local-preview -audit-reviewed-cohort -api-port=8080`.
It checks anonymous restricted PostgreSQL details and filters against existing reviewed
observations. The sample covers split numbering, returning seasons, day and
month plans, and explicit unknowns. It does not clear production source
rights, independent accuracy or the real-account gate.

An [independent archive scope check](evidence/private-beta-offline-cohort/MADB_REGULAR_TV.md)
found that the pinned MADB regular-series file predates all six finished TV
editions in the cohort, despite the November 2026 package date. Keep the
recent-edition accuracy and confirmed-release source gates open. A separate
[TVmaze listing comparison](evidence/private-beta-offline-cohort/TVMAZE_COMPARISON.md)
agrees on first year and regular numbering/count for the six completed TV
editions and on six preselected calendar-day fields. A [2026-12-13 addendum](evidence/private-beta-offline-cohort/TVMAZE_COMPARISON.md#addendum-the-four-remaining-editions)
covers the online edition and the three announced editions. Dorohedoro Season 2
agrees on count, year and four selected days, but TVmaze files it under a
broadcast network. Shangri-La Frontier Season 3 agrees on its day plan. The
other two announced editions have no conflicting listing. The result
corroborates that slice, not broad accuracy or a confirmed-release feed.

The [separate bangumi-data export comparison](evidence/bangumi-data-0.3.239/README.md)
found six unique label candidates among sixteen fixed editions and one
special/movie format disagreement. The snapshot does not contain the
episode evidence required here. Keep this as an offline cross-check; see
the [other screened metadata sources](PROVIDERS.md#additional-metadata-sources-screened-on-2026-12-11)
for storage and redistribution boundaries.

A [separate historical alternate-TV check](evidence/madb-1.2.22-alternate-tv/README.md)
could corroborate a regular episode total for just one of four frozen
publisher-reviewed editions. The archive had one conflicting total, one
omitted total, and one unresolved collection identity. Keep the manual TV
totals and do not use the archive to backfill missing totals automatically.

A [separate Sword Art Online comparison](evidence/preview-sword-art-online/TVMAZE_COMPARISON.md)
agrees on the four regular episode ranges but exposes a distinct source
ordinal for War of Underworld. Keep that manually reviewed canonical part
number and fail closed on aggregate or mismatched edition questions, rather
than adopting another collection's season label.

The [offline analyst evidence gate](CATALOG_ANALYST.md#verify-actual-bilingual-evidence-not-just-selected-topics)
complements topic selection by checking exact values, citations and unknowns
against the restricted PostgreSQL preview. Its 16 frozen questions are
targeted examples, not representative evidence for the intelligence gate.

Run these small probes from the checkout root. After Go dependencies are
available, the commands need no database, provider access, accounts or model.

```sh
go run ./cmd/catalog-check \
  -input docs/evidence/madb-1.2.22-episode-scope/candidate.json \
  -reference docs/evidence/madb-1.2.22-episode-scope/reference.json \
  -coverage -review-discrepancies
go run ./cmd/evaluate-discovery -k 5 \
  < cmd/evaluate-discovery/testdata/publisher-catalog-gaps.json
go run ./cmd/evaluate-catalog-selector \
  < cmd/evaluate-catalog-selector/testdata/publisher-release-intents.json
```

In the pinned archive comparison, one of two episode totals conflicts and
the other is missing; neither snapshot asserts release events. The frozen
Discovery fixture exposes missing supporting observations for relevant
titles. It preserves a **pre-review** baseline and must not be used as a
current preview count. The targeted 13-question deterministic selector
fixture passes, including three correct abstentions. That run does not
judge answer content, a live model, or questions from real users. Preserve
these distinctions when replacing the probes with a reviewed beta cohort.
