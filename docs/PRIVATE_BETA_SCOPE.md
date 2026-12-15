# Private beta scope and field rights (proposal)

**Status: approved by the project owner on 2026-12-14, with one condition.** The
owner accepted the promise, the ten-edition scored cohort and the gap rules
as written, and accepted responsibility for the project's editorial data.
The owner also accepted retaining and displaying the hand-reviewed official
facts for the beta. **Condition:** a qualified review of the source terms
behind those facts must be recorded before the first real account. The rest
of this document is the proposal as approved.

Originally proposed on 2026-12-13. This proposal covers step 1 of
the [shortest path to a beta decision](PRIVATE_BETA_READINESS.md#shortest-path-to-a-beta-decision).
It states what a first real-account beta would promise, which exact editions
are scored, how gaps appear and which rights each promised field still needs.
It authorizes no account, provider, network job, delivery channel or
deployment. The project owner approves or edits the scope, and someone
qualified to judge source terms completes the rights column. Until both
happen, gate 1 stays open.

## Proposed promise

A beta account can track exact editions in a reviewed sample catalog, with
honest unknowns. It does **not** promise a complete or current catalog, live
release alerts, recommendation quality or where-to-watch.

| Promised to beta users | Explicitly not promised |
| --- | --- |
| Exact edition identity: title, format, release status, release year and sourced season or part number | Completeness of the catalog or of any franchise |
| Regular episode total, or an explicit "unknown", excluding separately released extras | Synopsis, artwork, staff or character completeness, studios as a filter promise |
| Direct prequel and sequel links between reviewed editions | Watch order beyond the linked editions |
| Historical date-only episode evidence with its public citation, without time, track or territory | Timed release confirmations, territory or language-track availability |
| Announced premiere plans at their published precision (month or day) with citation | Any inferred date, episode count or format for an announced edition |
| Positive reviewed genres and non-spoiler styles, each scoped to one edition | Negative labels ("does not apply"), or labels inherited from related editions |
| Private library: statuses, count or exact episode progress, series and season ratings, notes, viewing passes, export and deletion | Live release notifications, background email or browser push |
| Deterministic catalog answers that cite evidence or abstain | Model-assisted answers (stay off until gate 3 passes) |

In-app release notices remain implemented. Without an approved confirmed-release
source they can't fire for real titles in this scope, so the beta must not
advertise them. Where-to-watch and the Iran pilot stay deferred.

## Scored cohort

The scored cohort is the [frozen ten-edition offline cohort](evidence/private-beta-offline-cohort/README.md),
unchanged. Beta claims and gate 2 accuracy scores apply only to these
editions. The rest of the reviewed preview catalog (171 real editions at the
2026-12-11 checkpoint) may be browsable, labeled as a sample, but stays
unscored.

| Exact edition (canonical ID) | Format and status | Regular episodes | Evidence promised |
| --- | --- | --- | --- |
| Dorohedoro (`bb73c19f-0b71-8762-83b1-a3d59fddf51c`) | TV · finished · 2020 · season 1 | 12 | Genre |
| Dorohedoro Season 2 (`4fa88146-aab6-8122-ae84-427bdb2c35f9`) | ONA · finished · 2026 · season 2 | 11 | 11 historical days, prequel link, genre |
| Dorohedoro Season 3 (`82a2ed06-3752-8632-b714-213cb0debf94`) | Unknown format · announced | Unknown | Prequel link. Year, total and plan are explicitly unknown |
| 86 Eighty-Six (`58b58ab0-7398-8992-882a-45b483517288`) | TV · finished · 2021 · one edition over two cours | 23 | Genres |
| Kaiju No. 8 Season 2 (`9218804c-4421-892c-9bc1-2beb79bd00fa`) | TV · finished · 2025 · season 2 | 11 | 11 historical days, prequel link, genre |
| Frieren: Beyond Journey's End Season 2 (`9bbb50d1-b3eb-85cb-83c0-28ab4ad8ac9d`) | TV · finished · 2026 · season 2 | 10 | 10 historical days, prequel link, genres |
| Frieren: Beyond Journey's End Season 3 (`750cce62-710f-8d24-9f0b-36cfc4a2e4b6`) | TV · announced · 2027 · season 3 | Unknown | Month-precision plan (2027-10) with citation, prequel link |
| Solo Leveling Season 2: Arise from the Shadow (`b63cb7d0-8ec4-8e9f-9011-d641a0dadb06`) | TV · finished · 2025 · season 2 | 13 | Genres, reviewed leveling styles |
| Shangri-La Frontier Season 2 (`410351eb-3f58-8bc5-826c-9e471969addf`) | TV · finished · 2024 · season 2 | 25 | 2 historical days, genre, reviewed leveling styles |
| Shangri-La Frontier Season 3 (`12e9dd22-de52-85eb-97b2-b202181e5d51`) | TV · announced · 2027 · season 3 | Unknown | Day-precision plan with citation. No inherited style |

[`expected.json`](evidence/private-beta-offline-cohort/expected.json) is the
machine-readable source for these values. If a publisher changes an
announcement, keep this baseline and review a new manifest version.

No geography or release track is promised. Every historical day is date-only,
and its territory and track stay unknown.

## How gaps appear

These rules describe the current dashboard and API, and any beta build must
keep them. Missing evidence must never look like a negative fact.

| Gap | Current presentation | Rule |
| --- | --- | --- |
| Unknown episode total | "Episode total unknown"; films say no total is recorded | `episodeCountKnown=false` is distinct from a known zero |
| Announced without a date | "Announced · Premiere date unknown" | Never infer a date, format or total |
| Plan with partial precision | The plan is shown at its published precision with its citation | No day for a month-only plan |
| Historical day | "Episode N · date · Time and track unknown" | Never shown as a confirmed timed release |
| No genre recorded | "Genres: Not available" | Absence means "not recorded", not "does not apply" |
| No reviewed style | The styles section is omitted. When it is shown, "An unlisted trait may not have been reviewed" | Positive reviews only, scoped to the exact edition |
| Analyst lacks evidence | "Unknown", or an edition-scope message asking for the exact edition | Abstain rather than borrow another edition's facts |

## Field rights to resolve

Every cohort value was entered after manual review against public producer,
publisher or broadcaster pages, or is the project's own editorial judgment.
No provider export or API response is stored for these fields. The local
rehearsal has used these citations, but [production retention, display and
processing are unreviewed](evidence/private-beta-offline-cohort/README.md).
"Process" means deterministic ranking, filters and the deterministic analyst.
Model processing stays off for the beta and needs its own clearance.

| Field | Origin of the cohort values | Retain | Display | Process | Decision needed |
| --- | --- | --- | --- | --- | --- |
| Canonical ID | Generated by the project | Project data | Project data | Project data | None |
| Display title | Producer or publisher title, reviewed by hand | Owner accepted, terms review pending | Owner accepted, terms review pending | Owner accepted, terms review pending | Confirm that storing and showing official titles is acceptable, and the attribution form |
| Format, status, year, season or part number | Reviewed facts from cited producer pages | Owner accepted, terms review pending | Owner accepted, terms review pending | Owner accepted, terms review pending | Confirm the rights to retain and display reviewed facts with citations |
| Regular episode total | Reviewed facts from publisher or broadcaster pages | Owner accepted, terms review pending | Owner accepted, terms review pending | Owner accepted, terms review pending | Same as above. Also confirm the "regular episodes" convention per edition |
| Prequel and sequel links | The project's editorial review | Project data | Project data | Project data | Owner confirms editorial ownership |
| Historical episode days | Dates read from cited episode or broadcast pages. Descriptions are not copied | Owner accepted, terms review pending | Owner accepted, terms review pending | Owner accepted, terms review pending | Confirm retention and display of dates and citation links |
| Premiere plans | Official announcement pages | Owner accepted, terms review pending | Owner accepted, terms review pending | Owner accepted, terms review pending | Same as above. Also decide how often a plan must be rechecked |
| Reviewed genres | The project's editorial labels citing producer pages | Project data | Project data | Project data | Owner confirms editorial ownership and the citation display |
| Reviewed styles | The project's curator observations with published citations | Project data | Project data | Project data | Same as above |
| Citation URLs | Links to public pages | Owner accepted, terms review pending | Owner accepted, terms review pending | n/a | Confirm that linking is acceptable for each publisher |

"Project data" marks values the project created itself. On 2026-12-14 the owner
accepted responsibility for them, and accepted the remaining cells for the
beta pending a qualified review of source terms before the first real
account. Every "Not reviewed"
cell needs an explicit decision before real accounts. A cell that is
withheld removes that field from the promise above, and the dashboard
shows its gap state.

Expanding beyond the cohort through a provider (Wikidata, TVmaze, MADB,
Shoboi, bangumi-data and others) is a separate decision. See the
[source decision brief](SOURCE_DECISION_BRIEF.md).

## To approve gate 1

1. The owner accepts or edits the promise, the scored cohort and the gap rules.
2. Each "Not reviewed" cell gets a recorded decision with the reviewer, date
   and any attribution form. Withheld fields leave the promise.
3. Record the approved version and date at the top of this file, and mark
   gate 1 in [private-beta readiness](PRIVATE_BETA_READINESS.md#gate-status).
4. Rerun the frozen cohort check on a fresh preview. Done on 2026-12-15:
   `TestFreshPreviewPrivateBetaOfflineCohort` passed on a freshly seeded
   preview in the [Apple Silicon workflow](https://github.com/khordestan/anime-intelligence/actions/runs/49522647653), on the commit that made
   migrations work without a superuser owner. Changing the scored
   cohort after scoring starts requires a new manifest version.
