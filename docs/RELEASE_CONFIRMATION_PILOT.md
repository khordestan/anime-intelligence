# Manual release confirmation pilot

Status: planned. No episode has been reviewed yet. The first planned broadcast
in the frozen cohort is Shangri-La Frontier Season 3 on 2027-01-10 (Japan).

## Why this pilot exists

Under [decision D3](SOURCE_DECISION_BRIEF.md#recorded-decisions) the private
beta starts without live release alerts, because no approved source confirms
that an episode was actually released. The owner asked for a separate pilot
that reviews official release records for the frozen cohort by hand and
measures what that costs per episode. The result tells the owner whether
manual review could ever support alerts for a small, fixed set of titles.

The pilot measures effort and lag. It does not turn on alerts, change the
beta promise, or approve a source.

## Scope

Only exact canonical editions from the
[frozen cohort](evidence/private-beta-offline-cohort/README.md), and only once
they air:

| Edition | Canonical ID | What is known today | When the pilot can start |
| --- | --- | --- | --- |
| Shangri-La Frontier Season 3 | `12e9dd22-de52-85eb-97b2-b202181e5d51` | The producer's [on-air page](https://anime.shangrilafrontier.com/onair/) plans the Japanese network premiere for 2027-01-10. The total is unknown. TVmaze shows one placeholder row on that day | From 2027-01-10 |
| Frieren: Beyond Journey's End Season 3 | `750cce62-710f-8d24-9f0b-36cfc4a2e4b6` | Month-only plan, 2027-10, from the [official news](https://frieren-anime.jp/news/5417/) | From October 2027 |
| Dorohedoro Season 3 | `82a2ed06-3752-8632-b714-213cb0debf94` | Announced with no year, format or total | Once an official date exists |

Recheck each plan shortly before the date. A moved plan is schedule
evidence, not a reason to start or skip the pilot.

The other seven cohort editions have finished airing and are out of scope.

## What counts as a confirmation

A record counts only if it states that the episode was **released or aired**,
not that it will be. Use, in order of preference:
1. The official site's episode page or news post for the exact season and
   episode, published after the broadcast.
2. A broadcaster or distributor page that marks the exact episode as aired,
   such as a programme page or an "Aired on" field that is separate from a
   viewing window.
3. The publisher's own cumulative numbering, to confirm which season-local
   episode a broadcast covered.

These do **not** count as confirmation:
- schedules, plans, countdowns and "next episode" notices;
- TVmaze airstamps, which stay schedule evidence under decision D2. Record
  them for comparison only;
- fan wikis, aggregators and social posts that the official account didn't
  publish.

Each record gives a **calendar day in Japan** for one numbered episode. It
does not establish a release time, a SUB or DUB track, or availability in any
other territory. Record those as unknown.

## Where the pilot runs

Run it only on a **disposable local preview** with no real accounts. Seed the
preview fresh, never reuse a retained database. Real calendar dates may not be
retained in a beta or production database until the qualified source-terms
review required by [gate 1](PRIVATE_BETA_SCOPE.md) is recorded.

No step may create a release event, a timed confirmation, a notification, an
email job or a push job. Date-only evidence does not create any of these. The
[secondary date review](CATALOG_SCHEDULE_AUTHORITY.md#approve-or-withdraw-one-missing-date)
writes no tracked release, availability or schedule.

## Per-episode procedure

Start a timer when you begin looking for the record. Stop it when the date
is recorded or you give up.

1. **Find the record.** Search the sources above for the exact season and
   episode. Note the UTC time you found it.
2. **Check the scope.** Confirm the season, the season-local episode number
   and the Japanese broadcast day. Where the publisher numbers episodes
   cumulatively, convert and cite the numbering source.
3. **Check reuse.** Confirm the page may be cited and its fact displayed for
   the rehearsal. If unsure, record the date as `withheld` and stop.
4. **Record the date in the preview.** Use one of the existing paths:
   - **As reviewed editorial evidence.** Add the day and citation to the
     edition's reviewed pack, the way Season 2's broadcast days were added
     ([review notes](evidence/preview-progression-continuations/README.md)).
     The dates travel as `confirmedEpisodeDates` in a reviewed primary
     snapshot ([contract](CATALOG_FEEDS.md#date-only-episode-release-evidence)).
     Preview the change with `catalog-check -confirmed-date-changes` first.
     This changes the frozen cohort, so record it as a **new manifest
     version** and keep the current baseline.
   - **As a secondary date for a mapped source.** Prepare a single-date
     file and run `catalog-date-review -prepare`, check the comparison,
     then `-accept`. This needs an approved, exactly mapped source in the
     preview ([runbook](CATALOG_SCHEDULE_AUTHORITY.md#approve-or-withdraw-one-missing-date)).
5. **Verify.** Read the edition through the anonymous catalog details route
   and check the date and citation appear, unconfirmed by time and track.
   Check that the notification and delivery tables are unchanged.
6. **Log it.** Add one row to the pilot log below.

If no qualifying record exists 7 days after the broadcast, log the episode
as `missing` and move on. Don't fill the gap from a schedule.

## What to measure

For each episode:
- **Lag:** hours from the planned broadcast day (Japan) to finding a
  qualifying record.
- **Effort:** reviewer minutes, including scope and reuse checks.
- **Outcome:** `recorded`, `missing`, `withheld` or `conflict`. A conflict
  means two official records disagree, or a record disagrees with the plan
  by more than a day.
- **Record type:** official episode page, official news, broadcaster page or
  distributor page.
- **TVmaze comparison:** `agrees`, `differs` or `absent`, for information
  only.

## Readout

After six consecutive aired episodes of Shangri-La Frontier Season 3, or
four weeks, whichever comes first, write a short readout here with:
- median and worst lag, and median and worst effort;
- the share of episodes recorded within 24 hours and within 7 days;
- every conflict and missing episode, with the reason;
- whether TVmaze ever differed from the confirmed day.

The readout is input for the owner, not a decision. As a starting point for
discussion, manual confirmation might support in-app alerts for the frozen
cohort if most episodes are recorded within 24 hours at about ten minutes of
review each, with no unexplained conflicts. Email and push delivery would
still need their own authorisation.

## Pilot log

| Edition | Episode | Planned day (JST) | Record found (UTC) | Lag (h) | Minutes | Outcome | Record type and citation | TVmaze | Notes |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| | | | | | | | | | No episodes reviewed yet |
