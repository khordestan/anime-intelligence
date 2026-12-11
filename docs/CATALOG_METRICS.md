# Aggregate catalog metrics

Run cmd/catalog-status with -format=prometheus and the existing restricted catalog diagnostics connection. JSON remains the default; no HTTP endpoint, collector file, service, source or monitoring receiver is activated.

The fixed anime_catalog_ gauges report snapshot time, configured staleness threshold, canonical/observed/unobserved/stale/future title counts, stale enabled-source count, latest per-track schedule/confirmation counts and selected-metadata presence counts, including staff and character credits. There are no dynamic labels, provider IDs/URLs, metadata values or user records. Known zero episode totals count as present.

Presence is not accuracy, completeness or licensed availability. Confirmed episode counts are per canonical title/episode/track, not unique across tracks. Source freshness and per-title freshness remain independent. The snapshot timestamp lets operators detect stale collector output; process success alone does not keep old output fresh. Operational collection, atomic file replacement and alert routing require separate setup.

The renderer rejects invalid bounds/negative aggregates with the existing fixed diagnostic error and emits no partial text. Unit tests cover the fixed gauge contract and privacy boundary; monitoring CI validates synthetic real-renderer output with promtool. Local toolchains unavailable; exact follow-up CI pending.

## Separate historical dates and plans from release readiness

`catalog-status` reports a `releaseEvidence` object under the same read-only
diagnostics role and snapshot as the existing catalog counters. The five
fixed `anime_catalog_release_evidence_*` gauges expose the same counts:

- `prediction_rows` counts latest episode/track rows with a schedule and
  no timed confirmation. Older schedule revisions are not counted again.
- `primary_calendar_titles` and `primary_calendar_dates` count titles
  with historical date-only evidence and the corresponding date records.
  They read normalized primary observations, not the dashboard's secondary
  date overlay. These records have no implied time or track.
- `primary_month_plans` and `primary_day_plans` count recorded title-level
  plans by original precision. They are presence measures, not a calendar
  for upcoming events or proof of a release.

The existing `anime_catalog_confirmed_episodes` still counts only latest
episode/track records with a recorded release timestamp. A title can have
both types of evidence; do not sum them to estimate due alerts, coverage
or accuracy. The command does not query any user's follows or notifications,
activate a provider, configure an alert rule, or grant new table access.

## Offline field accuracy

Run `catalog-check -input=candidate.json -reference=reviewed.json` to compare a neutral candidate snapshot against an independently reviewed set of expected values. Both use the same provider key and exact external title IDs. Use comparable observation dates when judging status and other time-sensitive fields. The report records both timestamps and the number of reviewed IDs found.

The `accuracy.fields` object counts correct, missing and conflicting values for each reviewed field. Omit unknown reference values to leave them unjudged. A missing candidate title contributes missing values for its judged fields. Known zero episode totals are evaluated. Genres, studios and themes compare as normalized whole-label sets. Supply `-coverage` separately to see presence across the entire candidate. Use a representative, licensed sample before setting field targets.

The accuracy report also counts distinct exact reference installments by field
in `fieldTitleCoverage`: `reviewed` means the reference judged at least one
value for that title/field; `withEvidence` means the candidate supplied at
least one corresponding value, correct or not. For episode fields this is
per declared track (for example `releasedAt.SUB`); an unmatched title or an
unjudged candidate value does not supply evidence. To require breadth in
addition to the minimum number of judgments and the rate, set the optional
positive integer `minTitlesWithEvidence` on an accuracy rule:

```json
{"version":1,"minTitles":3,"accuracy":{"confirmedEpisodeDates":{"minJudgments":5,"minCorrectRate":0.8,"minTitlesWithEvidence":3}}}
```

This blocks many reviewed episodes of just one long show from standing in for
several titles. It does not show that the sample is representative, measure
catalog-wide availability, or change existing policies without that field.

For an equal-weight check, `fullyCorrect` counts only reviewed titles where
every judgment for that field matches. Use the optional
`minFullyCorrectTitleRate` (0–1) alongside the usual field rule. For example,
the overall episode rate can pass with 25 of 27 correct judgments, while the
title rate fails because only one of three reviewed titles has every judged
value correct. A missing title or a single missing or conflicting judgment
prevents that title from counting as fully correct. A title with no judgments
for the field is outside the denominator, and zero judged titles cannot pass.
A correct DUB record cannot repair a SUB judgment. The result appears under
`quality.accuracy.<field>.fullyCorrectTitles`. This gate does not score
unjudged episodes or establish representative accuracy on its own.

Add `-review-discrepancies` to an offline comparison to locate individual missing or mismatched judgments. The optional `accuracyReview` lists the external title ID, field, outcome, and the episode and track for schedule fields. It lists up to 1,000 discrepancies in reference order and counts the rest in `omitted`. The aggregate accuracy report and quality thresholds still use all judgments. The review output excludes field values.

### Historical cross-source check for Detective Conan Episode “ONE”

The [MADB candidate](evidence/madb-1.2.22/candidate.json) and [producer-reviewed reference](evidence/madb-1.2.22/reference.json) cover one selected 2016 Japanese television special. Both files use the collection ID C15944 as the comparison key. Its program record M131417 explicitly links to C15944. The broader Conan work is C1849. The producer identifies the special by its full Japanese title and broadcast date. The shared ID is a reviewed crosswalk, so the CLI's one matched ID does not measure automatic identity resolution. [Collection](https://mediaarts-db.artmuseums.go.jp/id/C15944) · [Program](https://mediaarts-db.artmuseums.go.jp/id/M131417) · [TMS production catalog](https://www.tms-e.co.jp/alltitles/conan/entry-087202.html)

| Field | MADB 1.2.22 observation | Independent TMS evidence | Offline result |
| --- | --- | --- | --- |
| Historical date | Collection publication and start dates both give 2016-12-09 | TMS records the broadcast on 2016-12-09 | Calendar dates agree on manual inspection. The CLI scores the projected release year as correct. |
| Format | The collection class is `AnimationTVRegularSeries`, mapped to `TV` | TMS describes a standalone two-hour special | Format mismatch, retained for review |
| Title | The label has an extra space before the opening quote around ONE | The TMS heading omits that space | Exact-string mismatch on the same work |
| Episode total and dated episode | The collection has no explicit total. The linked program has no broadcast date or episode number. | TMS records one episode and the broadcast date | Both fields are missing in the candidate. The projection keeps collection dates at title scope. |

The reference uses the [TMS production catalog](https://www.tms-e.co.jp/alltitles/conan/entry-087202.html) for the title, broadcast and total, and the [producer's December 2016 announcement](https://blog.tms-e.co.jp/archives/2016-12.html) for the special classification. Both are producer sources. The candidate uses only MADB. All other fields are unjudged, including runtime, status, tracks and current availability. The observation timestamps label this review batch. No release time was inferred.

Run from the repository root:

```sh
go run ./cmd/catalog-check \
  -input docs/evidence/madb-1.2.22/candidate.json \
  -reference docs/evidence/madb-1.2.22/reference.json \
  -coverage -review-discrepancies
```

Source: Media Arts Database dataset 1.2.22, provided by the Media Arts Database. Its metadata is freely reusable under the publisher's dataset notice. This project's editors selected factual fields, mapped the format and projected the year. MADB credits its underlying collection record to SRPDY2016. The review includes no source archive, artwork or descriptive text. The SHA-256 digests of the downloaded JSON archives matched the publisher's release assets: `metadata207_json.zip` (collection), `329af44cd6ae30650d5302a15a96cacc812ae55b3a3b63686066e37e054b8129`; `metadata201_json.zip` (program), `576756be10037a0ba10b7cb7c02815abaf0ebd4b2542cdd6d8683e8aebb54bff`. [Versioned reuse notice, §1.2](https://github.com/mediaarts-db/dataset/blob/1.2.22/README.md) · [Versioned release](https://github.com/mediaarts-db/dataset/releases/tag/1.2.22)

### Historical episode-scope and broadcast-midnight review

A [second MADB 1.2.22 comparison](evidence/madb-1.2.22-episode-scope/README.md) checks two exact Attack on Titan season collections. One explicit archive total includes a separately labelled program outside the main episode count; the other collection omits its total even though it links episodes for both parts. Dorohedoro's partial program rows are not a season crosswalk. The same review found examples where archived dates paired with a late-night Japanese `24:xx` broadcast notation cannot be blindly advanced to the next day. No release timestamp or availability event is imported by this sample.

A [four-candidate identity check](evidence/madb-1.2.22-identity-holdout/README.md)
matches both Clannad TV editions and the original Monster against studio
references. It rejects the proposed ID for original Hajime no Ippo: the
pinned archive row instead points to the 2003 Champion Road special.
An exact supplied ID and a regular-series archive class do not establish
an edition link. No catalog mapping or release fact was changed.

### Audit declared archive episode totals without importing them

The pinned MADB converter has an explicit [episode-total audit](evidence/madb-1.2.22-regular-totals/README.md) with nine actual TV editions. Its output distinguishes three agreements, five conflicts, and one missing declaration against publisher-reviewed counts. It cannot be used as an import snapshot, and the normal title/year projection does not promote those counts. The sample is intentionally nonrepresentative.

### Original Japanese theatrical-date audit

The pinned [MADB 1.2.22 theatrical comparison](evidence/madb-1.2.22-theatrical/README.md)
checks explicitly reviewed collection/item pairs for ten films. Nine matched
both the archive publication and start dates to the studio's original
Japanese release day; one had no reviewed pair or exact label in these two
files. The audit is not an import or a current-availability source and is
separate from the regular-episode check.

## Reviewed style coverage

Run `go run ./cmd/catalog-style-coverage` with `CATALOG_DATABASE_URL` set to the read-only diagnostics role provisioned by `deployments/catalog-reader-role.sql`. After the migration, reapply the diagnostics grants before using the command. It returns one JSON snapshot with the canonical total and three disjoint groups:

- At least one currently visible positive reviewed style.
- Only latest eligible zero observations, with no visible positive style.
- No eligible review. This includes titles with only model, future, inactive, spoiler-sensitive or unreferenced observations.

The latest eligible observation wins by time and then ID, matching catalog visibility. A zero withdraws earlier positive evidence. The view and command return counts and the snapshot time, with no title, feature, citation, user or provider keys. The reader needs no direct observation or private-table access. These counts measure public evidence presence, not the accuracy or completeness of a title's style coverage. The existing `catalog-status` output and collectors are unchanged.

## Audit the fresh local-preview catalog readers actually see

With a local PostgreSQL preview already running, audit its public catalog
from a separate terminal. This uses the numeric loopback API port only,
with no proxy, redirects, credentials or private endpoints. It never
starts a preview, builds the dashboard or reads the database directly.

```sh
go run ./cmd/local-preview -audit-catalog -api-port=8080
# Optional: require the separately verified count for this exact seed.
go run ./cmd/local-preview -audit-catalog -api-port=8080 -expect-catalog-editions=173
```

The command walks anonymous keyset pages through the same public routes as
the dashboard. Repeated cursors, duplicate editions, mismatching details,
an invalid premiere plan, or failure to reach the expected count produce an
error, not a partial report. Run it against a quiet preview: separate public
requests do not form one database snapshot. The audit is bounded to 2,000
editions and 90 seconds; it is not intended for deployed services. Without
an expected count, it cannot detect an otherwise consistent shortened list.

The report contains counts only. It separates historical date rows,
title-level year/month/day plans, timed predictions and timed confirmations.
Those are the rows exposed by public details, not a full database or
production readiness report. It does not publish or infer releases. The
synthetic fixture counts are separate from the real edition denominators.

For CI, a disposable PostgreSQL test builds the same command, supplies an
independent database edition count and checks that no schedule, delivery or
provider work was produced. It also checks that a mismatched count does not
write partial JSON. The Apple Silicon rehearsal runs this test.

```sh
LOCAL_PREVIEW_INTEGRATION=1 go test -count=1 -v -run '^TestFreshPreviewCatalogCoverageAudit$' ./cmd/local-preview
```

A run on the fresh seed at [8d9e50f](https://github.com/khordestan/anime-intelligence/commit/8d9e50fea2cea56bb3e0154a0aee4294b6b5bb38)
reached all 85 public editions: 83 real editions and 2 fictional fixtures.
The fictional fixtures are excluded from the following coverage counts:

| What the preview exposed | Measured coverage |
| --- | ---: |
| Public edition with a metadata source | 78 / 83 |
| Release year present | 80 / 83 |
| Known episode total (TV, ONA, OVA, or special only) | 61 / 70 |
| At least one genre | 19 / 83 |
| At least one reviewed public style | 16 / 83 |
| Historical broadcast calendar days | 56 days across 13 editions |
| Recorded premiere plans | 2 editions |
| Timed release confirmations | 0 |

All nine missing episode totals were TV editions: two announced and seven
with no recorded status. The report groups unknown totals by status so that
a missing confirmed count for an announced season is not treated as an
inconsistent completed series. Films and unknown formats are not in the episode-format denominator, but remain in the
edition-level denominators. A historical day or a planned premiere isn't a
timed confirmation or evidence of live availability. A source label alone
doesn't prove accuracy, licensing, or freshness. These are measurements of
the local sample, not market penetration, global completeness, a passing
beta release gate, or a recommendation-quality score.


A second sweep after the [six first-season reviews](evidence/academy-dungeon/PREVIEW_TOTALS.md)
found **67 of 70** episode-format editions with a known count, up from 61.
The remaining three are two announced continuations and Black Clover
Season 2, whose total is not established by its partial episode dates.
The same 83 real editions, 56 historical days and zero timed confirmations
were visible. Log Horizon's original year is now recorded, bringing release
year presence to 81 of 83.


A sweep after the [narrative style review](evidence/preview-narrative-styles/README.md)
found **22 of 83** real editions with at least one reviewed public style,
up from 16, with genre coverage unchanged at 19. The test verifies
visible editorial evidence, not the relevance or ordering of personalized
recommendations.

The [classic television genre batch](evidence/preview-genres/README.md#classic-television-batch)
raised genre presence from **19 to 28 of 83** real editions. The same sweep
still found 22 with a reviewed style, 67 of 70 with a known episode total, and
zero timed confirmations. One genre is sufficient for presence; the test does
not judge whether every applicable label is covered.

The [four TV drama editions](evidence/preview-broadcaster/README.md)
brought the fresh seed to **87 real editions**, **71 of 74** episode-format
editions with a known total and **32 of 87** with a genre. The review did not
change any earlier episode count. Style presence remains 22, and the same
56 historical calendar days, two premiere plans and zero timed confirmations
are visible. None of the four new genre reviews was inferred from another
season, a film or an extra.

The [reviewed television numbering cohort](evidence/preview-tv-season-numbering/README.md)
adds three Classroom of the Elite seasons, one two-cour 86 edition, and two
Kaiju No. 8 seasons. The fresh public sweep found **95 exact editions**:
93 real and two fictional. **77 of 80** real episode-format editions have a
known total. The absolute counts for genres (32), reviewed styles (22),
historical calendar days (56), premiere plans (2) and timed confirmations (0)
did not change.

The [Kaiju No. 8 Season 2 day review](evidence/preview-tv-season-numbering/README.md#kaiju-no-8-season-2-japanese-broadcast-days-in-a-fresh-preview)
adds 11 attributed days in a fresh preview, bringing the sweep to **67
historical day rows across 14 editions**. Edition count, totals, genre/style
coverage and the two premiere plans are unchanged. Timed release
confirmations still number zero; the retained numbering pack stays
metadata-only.

The [beta genre check](evidence/private-beta-offline-cohort/GENRES.md) adds
reviewed positive labels to seven finished exact editions, bringing genre
presence to **39 of 93** real editions in the fresh preview. The three
announced installments in that cohort stay unreviewed. Other denominators
and confirmed-release results are unchanged.

The [continuation progression review](evidence/progression-continuation-retrieval/README.md)
adds positive reviewed styles on two exact second seasons, bringing style
presence to **24 of 93** real editions. Genre presence remains 39, and
historical days, timed confirmations and the total catalog are unchanged.

The [DanMachi edition review](evidence/preview-danmachi/README.md) adds six
catalog records: four finished main seasons, the undated sixth season
announcement and a separate TV side story. The fresh public sweep found
**101 editions (99 real, two fictional)**: **82 of 85** real episode-format
editions have a known total, **44 of 99** real editions have a reviewed
genre and **24 of 99** have a published style. The sixth season has no
reviewed format yet and is not in the episode-format denominator.
Historical broadcast days (67 across 14 editions), recorded premiere
plans (two) and timed confirmations (zero) are unchanged.

The [Wistoria, Mashle and Log Horizon season review](evidence/preview-numbered-seasons/README.md)
adds six TV editions without reassigning the original IDs. The fresh
sweep found **107 editions (105 real, two fictional)**: **86 of 91**
real episode-format editions with a known total, **44 of 105** with
a genre and **24 of 105** with a published style. There are **68
historical calendar days across 15 editions**, three recorded
premiere plans and zero timed confirmations. Wistoria's cumulative
episode 24 is Season 2 Episode 12, and the planned Mashle premiere
month creates no schedule or release evidence.

The reviewed [Demon Slayer arc and film genres](evidence/preview-demon-slayer/README.md#reviewed-genres)
and [Wistoria and Mashle second-season genres](evidence/preview-numbered-seasons/README.md#later-genre-review-for-the-two-finished-second-seasons)
raise fresh genre presence to **52 of 105** real editions. The same 107
total records, 86 of 91 known episode totals, 24 published style editions,
68 historical days, three plans and zero timed confirmations remain.
The Mugen Train film and TV cut match the same genre but different format
filters. Announced seasons and other unreviewed works do not inherit labels.

The [Fire Force and Dr. Stone edition review](evidence/preview-recent-franchises/README.md)
adds nine exact records, yielding **116 editions (114 real, two fictional)**.
**94 of 99** real episode-format editions have known totals. Genre and
reviewed style counts remain **52 of 114** and **24 of 114** respectively.
The eight additional known totals include the one-part Ryusui special;
Terraforming has no reviewed format, so it remains outside that denominator.
Science Future's sourced finale adds one date: **69 historical day rows
across 16 editions**, three recorded premiere plans and zero timed confirmations.

The [Dandadan review](evidence/preview-dandadan/README.md) adds two complete
12-episode seasons and a third with only its published 2027 plan. The
fresh preview now has **119 editions (117 real, two fictional)** and
**96 of 102** real episode-format editions with known totals. Genre and
reviewed style counts remain **52 of 117** and **24 of 117**. The four
title-level plans now span year, month and day precision; 69 historical
day rows across 16 editions and zero timed confirmations are unchanged.
The operator's aggregate records year-only plans separately from month
plans, day plans, predictions and timed confirmations.

The [Jujutsu Kaisen edition review](evidence/preview-jujutsu-kaisen/README.md)
adds three completed seasons, a separately numbered Season 4 without a
premiere, and the original theatrical prequel. The fresh preview has
**124 editions (122 real, two fictional)**: **99 of 106** real episode-format
editions have a known total, **52 of 122** have a genre, and **24 of 122**
have a published reviewed style. The film is outside the episode denominator
and the linked TV season chain. The four recorded premiere plans, 69
historical days across 16 editions, and zero timed confirmations are unchanged.

The [alternate-adaptation review](evidence/preview-alternate-adaptations/README.md)
adds two earlier TV runs and links them to the two already-present
separate adaptations, with independent tracking and no sequel
relations between adaptations. That sweep had **126 editions (124 real,
two fictional)**, **101 of 108** real episode-format editions with a known
total, **52 of 124** with a genre and **24 of 124** with a reviewed style.
The four plans, 69 historic days across 16 editions and zero timed
confirmations are unchanged.

### Follow a reviewed episode total to its publisher

Catalog details link nine finished television editions from the
[Jujutsu Kaisen](evidence/preview-jujutsu-kaisen/README.md),
[Dandadan](evidence/preview-dandadan/README.md), and
[alternate-adaptation](evidence/preview-alternate-adaptations/README.md)
reviews to their count evidence. This is a fixed list of public links: the
requested stable preview ID, exact work and season, year, format, finished
status, known count, and expected catalog mapping must all match. The two
starter titles require their reviewed mapping and no different primary source.

A redirect, different edition, unknown total, or separately selected count,
format, or year does not inherit the link. The standard provider and field
attribution remains separate. These citations do not expose source policy
URLs, add network activity when shown, or document where to watch. Publisher
pages may contain spoilers. No coverage numbers or source permissions change.

An [Edgerunners two-installment audit](evidence/preview-edgerunners/README.md)
adds two complete online works with 20 separately cited whole-batch day
rows. That fresh-preview catalog had 128 editions (126 real and 2
fictional), with 103/110 known episode-format totals, 54 real editions
with a genre, and 89 historical days across 18 works. It still has zero
timed confirmations, and a replay does not generate delivery work.


The [fantasy franchise audit](evidence/preview-fantasy-franchises/README.md)
adds nine editions and links the existing 2015 Overlord record without
rewriting it. The fresh API sweep now has **137 editions (135 real and 2
fictional)**, **108/115** known real episode-format totals, **55/135** real
editions with a genre, and **24/135** with a reviewed style. Historical
coverage stays at 89 calendar days across 18 works; there are five recorded
premiere plans and zero timed confirmations or scheduled delivery work.

The two original fantasy TV editions also have [source-backed style
observations](evidence/preview-fantasy-franchises/README.md#reviewed-first-season-styles),
raising fresh-preview style coverage from **24/135 to 26/135**. The HTTP
sweep counts the exact editions once each. It does not measure representative
recommendation quality; the release and count totals above are unchanged.

[Thirteen separately reviewed TV genre editions](evidence/preview-continuation-genres/README.md)
raise fresh-preview genre coverage from **55/135 to 68/135**. The public
details audit also counts **59/109 TV** editions with a genre. The installed
edition count, reviewed styles, historical dates, plans and zero timed
confirmations are unchanged. This tests each exact edition's positive genre
evidence and public filter, not representative genre accuracy.

[Six returning fantasy TV editions](evidence/preview-returning-isekai/README.md)
bring fresh-preview coverage to **143 editions (141 real and 2 fictional)**.
Known real episode-format totals are **112/121**, genres **68/141**
(**59/115 TV**), and reviewed styles **26/141**. Two studied broadcasts
bring the historical total to **91 days across 20 works**. The seven plans
are three year-only, three month-only, and one day-precision. There are
still no timed episode predictions, confirmations or delivery work.

The [Misfit and Tsukimichi TV packs](evidence/preview-misfit-tsukimichi/README.md)
bring fresh-preview coverage to **149 editions (147 real and 2 fictional)**.
Known episode-format totals are **117/127**, genres **68/147** (**59/121 TV**),
and reviewed styles **26/147**. The six records add five exact regular totals
and one undated announcement, not a calendar observation. The 91 historical
days, seven plans and zero timed confirmations/predictions are unchanged.


The [theatrical and extra editions](evidence/preview-theatrical-continuations/README.md)
brought the December 11 snapshot to 155 editions. The separately reviewed
[Sword Art Online pack](evidence/preview-sword-art-online/README.md) adds nine
editions without release evidence, bringing the fresh preview to **164 editions
(162 real and 2 fictional)**.
Known episode-format totals are **125/135**, genres **68/162** (**59/125 TV**),
and reviewed styles **27/162**, after a separate [exact film progression
review](evidence/personal-match-leveling-context/README.md). There are **93 historical calendar days
across 22 editions** and eight title-level plans (four year-only, three
month-only, one exact day). The plan for the Kaiju No. 8 film is not a
season or a confirmed release; the Solo Leveling film remains undated.
Neither pack adds timed predictions or confirmations.


The [Code Geass pack](evidence/preview-code-geass/README.md) adds eight
theatrical works and one 12-episode online edition to a fresh preview:
**173 editions (171 real and 2 fictional)** and **126/136** known
episode-format totals. Genres (**68/171**, or **59/125 TV**) and reviewed
styles (**27/171**) have a larger denominator but no newly reviewed labels.
The 93 historical dates and eight premiere plans are unchanged. This manual
pack does not add a second Rozé edition for its later TV airing, or establish
production release coverage.
