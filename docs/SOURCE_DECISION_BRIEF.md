# Source decision brief

**Status: decided by the project owner on 2026-12-14. Prepared 2026-12-13.** The
decisions below approve source use in principle. They don't activate a
provider, network job or deployment. Activation still requires an authorized
environment and the registration steps described under each decision.

## Recorded decisions

| # | Owner decision (2026-12-14) |
| --- | --- |
| D1 | **Approved as recommended.** Wikidata structured data (CC0) is the catalog-wide baseline for identity, labels, year, format and genres, with field-level provenance. Reviewed totals and season numbers keep authority. Imports stay bounded, previewed batches of explicit items |
| D2 | **Accepted, predictions only.** TVmaze CC BY-SA 4.0 schedule data may be used for reviewed seasons as unconfirmed predictions, never as confirmations. Exports and public API documentation carry the attribution and ShareAlike notice |
| D3 | **Beta without live alerts, plus a manual pilot.** No confirmed-release notices for real titles at beta start, and the beta notes say so. A separate pilot reviews official release records for the frozen cohort and measures the effort per episode |
| D4 | **Keep all off.** Jikan, AniList, Annict and the Bangumi platform API and archive stay off. Revisit only with a written agreement or changed terms |

This is the owner's business decision, not a legal review. Gate 1 records the
condition that a qualified review of source terms happens before the first
real account.

Every live-catalog and live-alert item on the [roadmap](../ROADMAP.md) waits on
one decision: which sources the product may use catalog-wide, for which fields,
under what attribution and retention. This brief condenses the existing
[provider registry](PROVIDERS.md), [source policy](DATA_SOURCE_POLICY.md) and
offline comparisons into the choices that unblock the work. It summarizes the
terms the registry already records. It is not legal advice, and a qualified
review of the current terms is still needed before activation.

## The decisions

| # | Decision | What it unblocks | Recommended starting point |
| --- | --- | --- | --- |
| D1 | Approve Wikidata structured data as the catalog-wide baseline for identity, labels, year, format and genres | Scale beyond the 171 hand-reviewed editions. The adapter and opt-in worker already exist | Approve for those fields with field-level provenance. Reviewed totals and seasons keep precedence |
| D2 | Decide whether to accept TVmaze's attribution and ShareAlike terms for schedule predictions | A followed-season calendar for more titles | Decide after confirming what ShareAlike means for the public catalog API and exports. If accepted, use TVmaze for predictions only, never confirmations |
| D3 | Choose how confirmed releases are sourced, which live alerts require | Live in-app alerts, later email and push | Start the beta without live alerts. Pilot manually reviewed official release records for the frozen cohort |
| D4 | Keep restricted or unverified sources off | Avoids rework | Keep Jikan, AniList, Annict and the Bangumi platform API off |

Each decision is independent. D1 alone moves the "comprehensive metadata" and
"broad synchronization" roadmap items. D3 alone decides whether live alerts can
be claimed.

## Sources against the beta's promised fields

Fields follow the [proposed beta scope](PRIVATE_BETA_SCOPE.md#proposed-promise).
"Yes" means the source supplies the field in the shape the product needs.
The rights column restates what the registry records.

| Source | Identity, title, format, year | Episode total | Seasons and links | Episode dates | Confirmed release | Terms recorded in the registry | In-repo support |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Manual review of producer, publisher and broadcaster pages (current) | Yes | Yes, with citation | Yes, by review | Date-only historical days | Only when a record says the release occurred | Rights to retain and display not yet reviewed (see the scope's field table) | Neutral feed import and evidence packs |
| Wikidata | Yes, for explicitly classified items | Partial. Conflicts stay unknown | No | No | No | Structured data CC0. Media and prose excluded | Explicit-ID fetcher plus an opt-in durable worker |
| TVmaze | Season label and premiere year | No (unknown) | No | Season-local airstamps, unknown track | No. Airstamps are schedule evidence | CC BY-SA 4.0. Attribution and ShareAlike apply to distributed derived data | Reviewed show and season fetcher plus an opt-in worker |
| Media Arts Database (MADB 1.2.22) | Labels and unambiguous years, offline | Not projected | No | No | No | Freely reusable under the publisher's dataset notice | Checksum-pinned offline converter |
| Shoboi Calendar | No | No | No | Japanese broadcast predictions for one reviewed channel | No | Copying and automated retrieval permitted, with access limits | Offline converter and a one-shot lookup |
| bangumi-data | Labels | No | No | No per-episode completion | No | CC BY 4.0 | Offline comparison only |
| Bangumi Wiki archive and API | Not used | Not used | Not used | Not used | No | Third-party provision and deletion terms unresolved | None |
| Annict | Not used | Not used | Not used | Account-scoped program records | No | Display allowed. Dataset or API republication and commercial AI use need separate authorization | None |
| Jikan | Rich, offline converter only | Nullable | Anime relations | Aired timestamps, unknown track | No | Terms page not retrievable at review. Underlying rights unverified | Offline converter only |
| AniList | Not used | Not used | Not used | Not used | No | Terms restrict competing trackers and mass storage | None, excluded |

The [TVmaze scope](TVMAZE.md) has the attribution details.

## What the evidence says

- **No screened source supplies confirmed releases.** Every schedule source
  provides predictions or airstamps. A confirmed release needs a record that
  the release occurred, for the exact edition, episode, track and territory.
  Today only manually reviewed official records meet that bar.
- **Wikidata is sparse but clean to reuse.** In the 16-title expansion,
  every title had a native label, year and genres, but only seven had an
  episode total. A spot check matched format and year on seven titles and
  three of four judged totals. It omitted FLCL's total, and conflicting
  totals stay unknown. It works as a baseline, not as the authority for
  totals or seasons.
- **Archives don't backfill recent editions.** The pinned MADB file predates
  all six finished TV editions in the frozen cohort, and it corroborated one
  of four alternate-TV totals. Keep it as an offline cross-check.
- **TVmaze agrees on the slice it covers.** It matched first year, regular
  numbering and counts for the six completed cohort TV editions and six
  preselected calendar days. It did not evaluate announced or online
  editions, and its season ordinal differed for one Sword Art Online part.

Sources: [provider registry](PROVIDERS.md), [MADB scope check](evidence/private-beta-offline-cohort/MADB_REGULAR_TV.md),
[TVmaze comparison](evidence/private-beta-offline-cohort/TVMAZE_COMPARISON.md),
[bangumi-data comparison](evidence/bangumi-data-0.3.239/README.md).

## What happens after each decision

- **D1 approved.** Register the source with its policy URL in the target
  database. Choose a bounded list of Wikidata items per batch, preview and
  import with the existing tools, and track freshness with `catalog-status`.
  Reviewed manual totals and season numbers keep authority through reviewed
  field choices.
- **D2 accepted.** Add the attribution and ShareAlike notice to exports and
  public API docs (done on 2026-12-15: the OpenAPI description and the
  account export's `dataNotices`). Enable TVmaze schedules-only imports for reviewed seasons.
  The calendar keeps labelling them unconfirmed.
- **D3: beta without live alerts.** Keep notices off for real titles and say
  so in the beta notes. The [pilot runbook](RELEASE_CONFIRMATION_PILOT.md)
  is ready. For the pilot, review official release records for
  frozen-cohort episodes after they air. Use the existing date-review and
  confirmation paths, and measure the effort per episode before committing
  to a schedule.
- **D4.** No change. Revisit only with a written agreement or changed terms.

Record each decision, the reviewer and the date in [the provider registry](PROVIDERS.md),
then update the [roadmap](../ROADMAP.md) items it unblocks.
