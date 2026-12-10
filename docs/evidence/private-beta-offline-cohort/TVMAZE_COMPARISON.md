# Second-source check for the six finished television editions

Observed 2026-12-10. This is a fixed, manual comparison of public TVmaze
episode-guide listings against the existing publisher-backed [ten-edition
manifest](https://github.com/khordestan/anime-intelligence/blob/721d2adb8653442c619aaf83c5754dadf2addd2a/docs/evidence/private-beta-offline-cohort/expected.json). It does not import provider data or grant release
authority. The TVmaze listings are a different collection from the local
publisher evidence, but can themselves draw on the same broadcasters. This
is a second-source check, not independent observation that a release occurred.

## Rule and results

Keep the denominator at ten. Compare only the six finished TV editions that
were eligible for the [MADB regular-series check](MADB_REGULAR_TV.md). Require
the exact show and season links together, the same first listed year, and
contiguous regular season-local numbers starting at one. Use the actual guide
rows, not the season header's count. Count specials separately and never turn
a series-wide number into a season total. Compare only the six frozen selected
day fields already present for eligible TV entries. Do not compare timestamps
or a website's streaming listings, or fill any other missing field.

| Frozen edition | Exact TVmaze listing | First listed year agrees | Regular rows match local total | Specials excluded |
| --- | --- | ---: | ---: | ---: |
| Dorohedoro | [Show 44383 / season 101427][doro] | 2020 | 12 | 1 |
| 86 Eighty-Six | [Show 53961][86guide] / [season 121205][86season] | 2021 | 23 | 3 |
| Kaiju No. 8 Season 2 | [Show 73362 / season 187052][kaiju] | 2025 | 11 | 0 |
| Frieren: Beyond Journey's End Season 2 | [Show 69956 / season 191260][frieren] | 2026 | 10 | 0 |
| Solo Leveling Season 2: Arise from the Shadow | [Show 64632 / season 178257][solo] | 2025 | 13 | 0 |
| Shangri-La Frontier Season 2 | [Show 69007 / season 166494][shangri] | 2024 | 25 | 0 |

All six eligible entries agree on numbering, regular count and initial year
(94 regular listings and four excluded specials). For 86, the single listed
season includes regular numbers 11 and 12 on either side of the cour break
and all 23 regular rows; the local entry intentionally has no season ordinal.
Kaiju uses local 1–11 here, not the publisher's cumulative 13–23. No totals were
inferred for an announced installment. The other four manifest editions are
**not evaluated**: Dorohedoro Season 2 is online (ONA); Dorohedoro Season 3,
Frieren Season 3 and Shangri-La Frontier Season 3 are announced.

All six selected displayed calendar days agree: Frieren Season 2 episodes
1, 5, 6 and 10 (including the gap before 6), and Shangri-La Frontier Season 2
episodes 24 and 25. This compares the TVmaze NTV/MBS listed days to the same
day fields in the [Frieren publisher review](../preview-frieren/README.md)
and [Shangri-La broadcast review](../preview-progression-continuations/README.md).
It does not establish a timestamp or language/territory release. The other
historical day fields were not scored. Solo Leveling's late-night Japanese
slot uses the 24:00 convention; do not reconcile that listing to a calendar
day or add a historical date without scoped first-party evidence.

## Source and next decision

The observations above are a small manual adaptation credited to TVmaze
through the linked guides. This report's TVmaze-derived table and aggregates
are provided under [CC BY-SA 4.0][cc]; no raw episode lists, images, descriptions
or feed snapshots are redistributed. See TVmaze's [copyright policy][copyright]
and [API license][license]. The existing [reviewed-season adapter](../../TVMAZE.md)
has separate controls: it accepts explicit mappings, does not ingest a final
total, and represents past and future airstamps as schedules with unknown track
rather than confirmed releases. No API call, new mapping, source row, job or
delivery was made for this comparison.

**Beta decision:** retain this as a reproducible second-source check of the
limited TV list. Do not treat it as a pass for all ten editions, complete
catalog coverage, or the real-release source gate. To close that gate, review
a source that actually confirms an exact edition, episode, geography and
track; test that unconfirmed listings and revisions cannot become notices.
Keep public and private production activity off.

[doro]: https://www.tvmaze.com/seasons/101427/dorohedoro-season-1/episodeguide
[86guide]: https://www.tvmaze.com/shows/53961/86/episodeguide
[86season]: https://www.tvmaze.com/seasons/121205/86-season-1
[kaiju]: https://www.tvmaze.com/seasons/187052/kaiju-no-8-season-2/episodeguide
[frieren]: https://www.tvmaze.com/seasons/191260/frieren-beyond-journeys-end-season-2/episodeguide
[solo]: https://www.tvmaze.com/seasons/178257/solo-leveling-season-2/episodeguide
[shangri]: https://www.tvmaze.com/seasons/166494/shangri-la-frontier-season-2/episodeguide
[cc]: https://creativecommons.org/licenses/by-sa/4.0/
[copyright]: https://www.tvmaze.com/site/copyright
[license]: https://www.tvmaze.com/api#licensing
