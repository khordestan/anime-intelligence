# Provider capability and approval registry

Initial review 2026-11-15; TVmaze review added 2026-11-17 against primary sources. No scheduled external provider is enabled by the application or database seed. A bounded explicit-item Wikidata fetch command is implemented under its CC0 structured-data terms. Adapter code and API/software licenses do not establish a right to build a competing metadata/tracker product or redistribute source content.

**Owner decisions, 2026-12-14.** Wikidata is approved as the catalog-wide baseline
for identity, labels, year, format and genres. TVmaze is accepted for
unconfirmed schedule predictions under CC BY-SA 4.0 attribution and
ShareAlike. No source supplies confirmed releases, and the beta starts without
live alerts. Jikan, AniList, Annict and the Bangumi platform stay off. See
the [source decision brief](SOURCE_DECISION_BRIEF.md#recorded-decisions).
Activation still requires registering the source and its policy URL in the
target database, which needs an authorized environment.

| Source | Implemented input | Metadata | Relations | Episode schedules | Confirmed availability | Activation |
| --- | --- | --- | --- | --- | --- | --- |
| Reviewed neutral feed | Strict version-1 JSON | Rich structured title metadata | Typed canonical resolution | Revisioned by track | Explicit `releasedAt` or reviewed primary calendar dates | Administrator source registration required |
| Wikidata CC0 | Explicit-item live Action API fetch | Selected supported anime-work labels/native names/aliases, genres, year and non-conflicting episode totals | Unsupported | Unsupported | Unsupported | No scheduled job or database source enabled |
| TVmaze CC BY-SA 4.0 | Explicit reviewed show/season HTTPS fetch and opt-in durable jobs | Adapted season label and explicit premiere year; unknown totals/status | Unsupported | Regular season-local UNKNOWN-track airstamps | Unsupported; never inferred | Source approval, anime-season review flag and attribution required; idle by default |
| Media Arts Database (MADB) | One checksum-pinned offline regular-series ZIP and up to 20 exact collection IDs | Labels and unambiguous years for offline review only | Unsupported | Unsupported | Unsupported | No live provider, registration or import approval |
| Shoboi Calendar | Offline reviewed XML or explicit one-shot lookup | Not imported | Unsupported | Single reviewed Japanese channel and installment; UNKNOWN-track predictions | Unsupported; never inferred | No scheduled worker or active source |
| Jikan v4 | Offline full-anime and episode-page converters | Typed/localized and legacy names, aliases, synopsis, media/status/year/quarter, nullable totals, separate genres/themes/demographics plus legacy tags/studios | Anime-only supported relations; manga/adaptation edges excluded | Aired timestamps as UNKNOWN-track schedules | Unsupported; never inferred | Network collection disabled pending source-use approval |
| AniList | None | Not ingested | Not ingested | Not ingested | Not ingested | Excluded under current tracker/collection restrictions |


## Media Arts Database (MADB) offline title projection

Use the manually obtained [MADB 1.2.22 release](https://github.com/mediaarts-db/dataset/releases/tag/1.2.22) file named `metadata207_json.zip`. The command accepts only that ZIP's published SHA-256 digest, reads the bounded archive without extraction, and selects at most 20 exact `C` collection IDs. It fails without a partial result if an ID is absent, repeated or not a compatible collection. Provide the actual review observation time, not a fictional freshness timestamp.

```sh
go run ./cmd/catalog-convert-madb -input=/path/to/metadata207_json.zip \
  -ids=C16209,C440816 -observed-at=2026-12-08T21:40:00Z
```

The neutral JSON is a candidate for `catalog-check`, not a reviewed import. It contains selected title labels and the year only when the present date fields are valid full dates that agree on year. Television archive classification is not sufficient to distinguish standalone specials, so media type and status remain unknown. Reported totals, dates and times, season/part bindings, prose, credits, artwork and all release records are deliberately not projected. See the [independent episode-scope cases](CATALOG_METRICS.md#historical-episode-scope-and-broadcast-midnight-review). The command has no network or database client, and no catalog provider, cron job, or release path is activated.

Source: Media Arts Database dataset [version 1.2.22](https://github.com/mediaarts-db/dataset/releases/tag/1.2.22), provided by the Media Arts Database. It is freely reusable under [the publisher's dataset notice, §1.2](https://github.com/mediaarts-db/dataset/blob/1.2.22/README.md). This project selects and projects factual labels and years; the archive itself is not redistributed here.

## Jikan

Primary references: [OpenAPI source](https://github.com/jikan-me/jikan-rest/blob/master/storage/api-docs/api-docs.json), [API docs](https://docs.api.jikan.moe/), [service](https://jikan.moe/), [terms link](https://jikan.moe/terms).

The published specification describes a read-only unofficial MyAnimeList API, 24-hour caching and limits of 3 requests/second and 60/minute. Its software MIT license does not resolve underlying metadata, synopsis or image rights. The linked terms page could not be retrieved during this review; current redistribution/storage/attribution permissions remain unverified. No requests to catalog API endpoints or bulk collection were performed. Do not enable a source until those permissions and deployment usage are reviewed.

The converter accepts lawfully obtained offline response files:

```sh
go run ./cmd/catalog-convert -input=/path/to/full.json -observed-at=2026-01-02T00:00:00Z
go run ./cmd/catalog-convert -input=/path/to/full.json -episodes=/path/to/page1.json,/path/to/page2.json -observed-at=2026-01-02T00:00:00Z
```

Provide the actual observation time; conversion time does not make old data fresh. Inputs are bounded, trailing JSON rejected, selected typed fields normalized and arbitrary provider fields dropped. Episode pages must have consistent has_next_page flags for the supplied chain; duplicate episodes across pages fail final feed validation. This is not proof that every provider page or field is present. Unknown totals stay unknown. Unknown enum values map to UNKNOWN. Genre/theme names do not establish curated feature scores.

No network client, retries, cache, periodic job, source activation or public publishing is added. The command writes normalized JSON only to stdout, suitable for separate review and catalog-check/catalog-import. Aired dates, video links, finished status and scores never become confirmed availability events.

## AniList

[Official API terms](https://docs.anilist.co/guide/terms-of-use) restrict competing anime/manga tracker services and prohibit mass collection/storage use. This project is a tracker with a persistent catalog, so it must not assume permission. No AniList adapter or collection is enabled. A separate suitable agreement or a different approved source is needed for that integration.

## Remaining evidence and operations

Record approval scope, policy URL/review date, required attribution, permitted fields, cache/retention/deletion terms and quotas before enabling any source. Current data_sources.enabled plus policy_url is an administrator-controlled gate; it is not an automated license check. Comprehensive collection, availability verification, region/language semantics and broader provider health telemetry remain pending; bounded scheduling for the two supported network adapters is implemented.

The [availability source evaluation](AVAILABILITY_SOURCES.md) records Iran as the pilot market for the deferred where-to-watch feature. Movie of the Night omits Iran from its published coverage. Namava and Filimo are local candidates for an authorized feed or a manually reviewed pilot.

## Additional metadata sources screened on 2026-12-11

These are scope reviews, not production approvals. No live endpoint,
account, vendor contact or data collection is needed to reproduce the
bounded static review.

- **bangumi-data (standalone export):** [data license](https://github.com/bangumi-data/bangumi-data/blob/v0.3.239/README.md#license)
  is CC BY 4.0. The [pinned offline comparison](evidence/bangumi-data-0.3.239/README.md)
  found six unique frozen labels across sixteen editions and one format
  disagreement. The shape does not provide authoritative per-episode
  completion observations. Recurrence, site links and a past start do not
  confirm distribution. Keep it as a bounded comparison candidate only.
- **Bangumi Wiki Archive and API:** the [publisher's terms](https://bgm.tv/about/copyright)
  allow building apps with the platform and state share-alike terms for
  user-contributed entries. They also restrict unauthorized provision to
  third parties and specify deletion on termination. Resolve the specific
  storage, derived catalog distribution, third-party material, attribution
  and deletion scope before reuse; do not extend the standalone
  bangumi-data license to this platform. The [archive schema](https://github.com/bangumi/Archive)
  distinguishes regular and special episode rows but does not document a
  confirmed distribution event, track or region. No archive or API data
  from that platform were used in the audit.
- **Annict:** the [current API terms](https://annict.com/terms/api)
  took effect on 2026-11-25. They permit work display and storage within
  terms, including ordinary commercial apps. They distinguish in-app display
  from publishing retrieved data as a dataset or through an extractable API,
  and require separate authorization for commercial AI use. Our public
  paginated catalog and model path are not assumed to be compliant uses.
  A future limited lookup would have to keep source data out of public
  bulk routes, extracts, fixtures and model requests unless those uses
  are specifically cleared. The documented [REST program records](https://wikino.app/s/annict/pages/366)
  concern schedules and replay status, not proof of actual releases; this
  endpoint is account-scoped and not a public confirmed-release feed.
  No Annict token, user data or API records were obtained.

For a real release pilot, still require a permitted observation that
explicitly confirms distribution occurred, with the exact canonical
installment, episode/film, language track and applicable region. Keep
schedule suggestions private/offline until separately approved. None of the
sources above clears live release, model use, availability or deployment.

## Manually reviewed release evidence

Use an official broadcaster or distributor release record for the exact title, season, or episodes. Crunchyroll's published announcements are a candidate for individual review. An announcement of a future release is schedule evidence. A confirmation needs a source that records the release as having occurred. TVmaze airstamps remain schedule evidence. [TVmaze adapter scope](TVMAZE.md)

The offline pilot used CD PROJEKT's annual report, which records that the original ten-episode Cyberpunk: Edgerunners series was released on Netflix on September 13, 2022. The report supplies a calendar day for the batch. The exact time, territory, and track remain unknown. The file-only preview yielded ten date entries and zero timed events. The preview used synthetic catalog identifiers. [CD PROJEKT report, page 30](https://www.cdprojekt.com/en/wp-content/uploads-en/2023/03/management-board-report-on-cd-projekt-group-activities-in-2022-1.pdf#page=30)

Before importing real calendar dates, verify the exact mapped work and episode scope, who supplies the complete primary observation, and permission to retain and display the facts and citation. The schedules-only path handles timed episode records. A separately approved and exactly mapped contributor can supply a missing date through the explicit single-episode review and acceptance workflow. Approval for catalog-wide source use is still pending. [Calendar date feed contract](CATALOG_FEEDS.md#date-only-episode-release-evidence) · [Secondary episode scope](CATALOG_SCHEDULE_AUTHORITY.md)

The approved disposable local rehearsal used one exact Wikidata identity for title metadata and the publisher report for the episode-date citation. The import preview rolled back the mapping. The subsequent import retained ten dates, and the restricted API returned all ten dates and the publisher citation from catalog details and analysis. The title did not match the timed-release filter. The rehearsal produced zero timed release events, schedule rows, notifications, or scheduled fetch jobs. The API process, database, and runtime role were removed after verification.

## Wikidata CC0 factual metadata

Primary references: [Data access and etiquette](https://www.wikidata.org/wiki/Wikidata:Data_access/en), [structured database license](https://www.wikidata.org/wiki/Wikidata:Database_download), [anime television series class Q63952888](https://www.wikidata.org/wiki/Q63952888). Structured entity facts are CC0; this does not extend to media assets, Wikipedia prose or other linked content. No prose/media is downloaded. Preserve Source: wikidata attribution in the UI as good provenance practice.

```sh
go run ./cmd/catalog-fetch -ids=Q124570859
```

The command requests up to 20 explicit Q IDs from the fixed HTTPS Action API endpoint. It requires a direct instance-of assertion from the reviewed class mapping below, rejecting unsupported/ambiguous works. Each imported item retains Wikidata's entity granularity: a series can span multiple seasons, while an explicitly classified season is a separately identified TV title. The adapter does not infer parent/season numbers, split series, traverse subclasses or crawl for titles. Labels/aliases, P136 genre labels, P577 publication year and P1113 dimensionless integer episode totals are normalized. Preferred ranks supersede normal ranks; deprecated claims are ignored; conflicting totals stay unknown. The adapter uses the earliest asserted publication year. If that field is unavailable for an anime television series or season, it uses an unambiguous P580 start year at year precision or finer. Neither field establishes an episode schedule or confirms release availability.

Requests include a project User-Agent, maxlag=5, bounded response sizes, 15-second request timeout, process-wide serialization and one-second pacing. Redirects are refused. HTTP 429, HTTP 503 with Retry-After and Action API maxlag responses return cooldown advice without raw provider content. The client keeps the cooldown for subsequent requests in the same process, using Retry-After when supplied. Cooldowns longer than an hour are preserved. Oversized numeric values saturate at the maximum representable duration rather than becoming an immediate retry. No automatic retries occur inside a fetch. The opt-in worker additionally persists attempt/cooldown state. Genre labels are fetched in at most two batches. Overall command timeout is one minute.

A single primary API smoke check for Q124570859 returned HTTP 200 with the expected direct anime-TV class. No data was imported, user account read, media downloaded or source activated. Synthetic transport tests cover normalization, missing/unsupported entities, rank ambiguity, unknown facts, headers/pacing boundaries, redirects, rate limits, oversized/malformed responses and cancellation.

A one-time offline review on 2026-12-01 fetched Detective School Q (Q124570859), Frieren (Q115792176), and Spirited Away (Q155653). All three normalized records passed validation. All included native titles, aliases, and genres, two had an episode total, and one included a publication year before the P580 fallback. No schedules or confirmed releases were present. The sample motivated the fallback after the Frieren entity reported a start date. No sample records were imported.


An independent historical comparison of the saved, pre-fallback snapshot matched all three formats and Pierrot’s 45-episode total for Detective School Q. The snapshot contained Spirited Away’s 2001 release year and omitted the 2003 and 2023 TV premiere years for Detective School Q and Frieren. The exact-title comparison reported two label differences because the studio and series sites use TANTEI GAKUEN Q and 葬送のフリーレン. Frieren’s series-wide episode count, genres, and current availability were left unjudged. Three selected titles are insufficient to establish catalog-wide accuracy targets. [Studio Pierrot](https://en.pierrot.jp/archive/2000/tv00_15.html), [Frieren official site](https://frieren-anime.jp/1st-anniv/), [Studio Ghibli](https://www.ghibli.jp/works/chihiro/).

Review the normalized feed before import. An administrator can register provider_key=wikidata with the official data-access policy URL and enabled=true in their own database, then use catalog-import. No source activation is performed by catalog-fetch. Existing authoritative mappings are not overwritten or name-merged. Wikidata is a sparse factual fallback, not a comprehensive anime/availability feed: synopsis, studio claims, season graph, streaming rights, airing schedules and confirmed SUB/DUB releases remain unknown. The opt-in bounded worker and persisted source admission/cooldowns are implemented but idle by default. Durable per-title fetch jobs are implemented; persistent response caches remain pending.

## 2026-12-06 expanded offline Wikidata sample

The one-time review selected 16 additional title IDs across films, television, original video, and original net animation. Wikidata's Action API returned maxlag notices during the window. The review honored the cooldown, saved the explicit title and genre entities from Wikidata's linked-data endpoint, and replayed those documents through the existing normalizer locally. The Action API client now honors maxlag cooldown advice even when the response status is 200. [Wikidata data access](https://www.wikidata.org/wiki/Wikidata:Data_access/en)

Two records initially had direct classes outside the adapter's allowlist. The review confirmed the exact original video animation series and original net animation series classes and added them to the direct mapping. The adapter still uses explicit direct assertions. After the change, all 16 titles passed `catalog-check` offline. The sample contained eight films, six television titles, one OVA, and one ONA. All 16 had a native label, release year, and genres. Twelve had aliases and seven had episode totals. The snapshot had zero schedules, confirmed releases, or previewed release events. [OVA series class](https://www.wikidata.org/wiki/Q113687694) · [ONA series class](https://www.wikidata.org/wiki/Q113671041)

A separate spot check against studio and distributor references matched the formats and release years on seven reviewed titles. Three of four judged episode totals matched. Wikidata omitted the six-episode total for FLCL. The title label for Your Name differed only by the distributor's final period. Both findings stayed in the report. The spot check covers those seven titles and selected fields. Sample records stayed outside the app catalog and scheduled sync remained disabled. [Sunrise](https://www.sunrise-world.net/titles/titles.php?id=41) · [Aniplex](https://online.aniplex.co.jp/itemVaBhWPnG.html) · [Studio Ghibli](https://www.ghibli.jp/works/mononoke/) · [GKIDS on Your Name](https://gkids.com/2026/06/01/gkids-announces-your-name-new-4k-remaster-of-acclaimed-director-makoto-shinkais-beloved-film-comes-to-home-video-with-a-new-4kuhd-steelbook-and-blu-ray-to-be-released-august-25/) · [GKIDS on A Silent Voice](https://gkids.com/2024/11/14/gkids-acquires-north-american-rights-to-naoko-yamada-directed-features-a-silent-voice-and-liz-and-the-blue-bird/) · [Production I.G](https://productionig.com/contents/works/04_/000088.html) · [CD PROJEKT](https://www.cdprojekt.com/en/wp-content/uploads-en/2023/03/management-board-report-on-cd-projekt-group-activities-in-2022-1.pdf#page=30)

### Disposable local import verification

The approved follow-up imported the same 16 saved records into a fresh PostgreSQL 17 database using separate migration, import, and API roles. Preview rolled back all 16 records. The committed test import then produced 16 mappings, zero schedule revisions, zero release events, and zero scheduled jobs. No worker ran.

The restricted API resolved all 16 exact Wikidata IDs and returned matching format, labels, year, episode total where present, genres, aliases, and Wikidata attribution. Twelve alias searches resolved to the expected titles. Four cursor pages returned all 16 titles once each. Format filters returned eight films, six TV titles, one OVA, and one ONA. The confirmed-release filter returned zero titles. The API process, database, and test roles were removed after verification.


## 2026-11-16 title schema compatibility

Rechecked the primary OpenAPI schema's current titles collection and deprecated legacy title fields. Offline conversion prefers typed Default and Japanese entries, retaining localized/unknown-type names as search aliases. Legacy title fields remain fallbacks and aliases. Without Default/legacy canonical data, English then Japanese provides a deterministic fallback; unclassified names alone do not become canonical identity. Conflicting nonblank Default/English/Japanese declarations fail closed. This changes no source-use permission or network activation.

The neutral feed and details API now preserve themes and demographics separately. Jikan conversion also keeps the prior combined tags for compatibility; category labels never become inferred user attributes or curated style scores. Sparse providers leave unsupported categories empty. The dashboard hides themes behind spoiler reveal and avoids repeating categorized labels in generic tags.

## 2026-11-16 reviewed explicit Wikidata media classes

| Direct P31 class | Canonical media |
| --- | --- |
| [Anime television series Q63952888](https://www.wikidata.org/wiki/Q63952888) | TV |
| [Anime television series season Q100269041](https://www.wikidata.org/wiki/Q100269041) | TV, preserving that entity identity |
| [Anime film Q20650540](https://www.wikidata.org/wiki/Q20650540) | MOVIE |
| [Original video animation Q220898](https://www.wikidata.org/wiki/Q220898) | OVA |
| [Original net animation Q1047299](https://www.wikidata.org/wiki/Q1047299) | ONA |
| [Original video animation series Q113687694](https://www.wikidata.org/wiki/Q113687694) | OVA |
| [Original net animation series Q113671041](https://www.wikidata.org/wiki/Q113671041) | ONA |

Explicit OVA/ONA formats take precedence over a co-asserted broad anime-film class. TV plus film/OVA/ONA, or OVA plus ONA, is ambiguous and rejected; TV series plus TV-season resolves to TV. Existing preferred/deprecated rank rules still apply. Generic film/anime classes or suggestive names alone are insufficient. No unsupported subclass closure, language/region release availability, exact season links or a default one-episode movie total is inferred. This review expands structured-fact mapping only; no catalog item or source was activated.

## 2026-11-17 TVmaze integration

The bounded adapter and provider-isolated durable worker support are implemented with synthetic tests. The data scope, source/license links, explicit review and upgrade requirements are recorded in [TVmaze integration](TVMAZE.md). TVmaze labels an Animation show, not an automatically verified anime; use only explicitly reviewed season identities. Airdate observations stay unconfirmed schedules. ShareAlike and attribution apply to distributed TVmaze-derived data. Comprehensive catalog/availability coverage and source/host activation remain unfinished.

## Reviewed secondary episode projection

TVmaze schedules can enrich an already mapped canonical title using the explicit [schedules-only import/worker scope](CATALOG_SCHEDULE_AUTHORITY.md). The metadata source remains authoritative, existing episode authority is not transferred, and per-episode provider labels/TVmaze attribution remain visible. Source approval and exact season review remain required; no general metadata arbitration or availability inference is added.

## Shoboi Calendar offline Japanese schedules

The dedicated converter accepts a saved [ProgLookup XML response](https://docs.cal.syoboi.jp/spec/db.php/). An optional command can prepare one bounded observation after explicit review; there is no scheduled worker. The source [permits copying and automated retrieval](https://docs.cal.syoboi.jp/about/) but describes manually entered scheduling data, warns about dates more than a week ahead, and [documents access limits](https://docs.cal.syoboi.jp/rule/bot/). This does not establish a right to ingest or distribute third-party prose, artwork or streaming availability; none is read into the neutral feed. A deployment still needs separate source approval, attribution and scope review.

Review the exact Shoboi title, Japanese channel, canonical installment and source episode range before conversion. For example, [Frieren season two lists overall episodes 29–38](https://frieren-anime.jp/story/index.html), not season-local episodes 29–38. A bounded source check for its first Japanese broadcast returned the same episode number on several channels at two different local times, so the converter requires one reviewed channel and never chooses the earliest from the whole response. It handles date rollover as JST (UTC+09:00), uses the actual retrieval timestamp, and explicitly maps the first reviewed source episode to season-local episode one. The example below uses synthetic identifiers:

```sh
go run ./cmd/catalog-convert-shoboi -input=programs.xml -observed-at=2026-01-21T00:00:00Z \
  -tid=99000 -channel=900 -title='Reviewed installment title' -season=2 -first=29 -last=38 > schedule.json
```

Ask for PID, TID, ChID, Count, Revision, Flag, Deleted, StTime and EdTime when saving a bounded XML response. The converter requires a successful internal Result code. It refuses capped responses and ambiguous same-episode timings. It ignores [reruns and special/unknown flags](https://docs.cal.syoboi.jp/spec/proginfo-flag/), deleted latest revisions, non-episode rows and forecasts more than seven days after the observation. It does not recreate a removed prediction, infer a delay or retract an earlier stored schedule when a row is absent. Cross-channel or part numbering is never guessed. The local timestamp remains an UNKNOWN-track prediction; a historical airstamp does not verify that a release actually occurred.

### One-shot acquisition after review

The separate operator command requires an affirmative review flag and one exact title, channel, episode window and inclusive-start/exclusive-end date window in Japan time. Dates are limited to 31 days per request and an end no more than seven days after the observed time; the requested installment interval is at most 100 episode numbers. The example uses synthetic IDs and is for illustration only:

```sh
go run ./cmd/catalog-fetch-shoboi -reviewed -tid=99000 -channel=900 \
  -title='Reviewed installment title' -season=2 -first=29 -last=38 \
  -from=2026-01-21 -until=2026-01-25 > schedule.json
```

It requests only the documented `https://cal.syoboi.jp/db.php` ProgLookup endpoint, with `TID`, `ChID`, `StTime` and the selected XML fields; it does not fetch HTML or filter by episode count upstream because that can omit deletion revisions. Redirects, capped or invalid responses, and out-of-window predictions produce no snapshot. The documented User-Agent identifies the project. No retry or scheduled refresh runs.

Use one operator and one machine for this review. A lock and a persistent five-minute minimum pause apply across scopes in the application's OS cache directory; HTTP Retry-After can extend that pause. The normalized schedule is reused while fresh without changing its observation time. For responses without an explicit freshness policy, the command's fallback is 30 minutes. No-store, no-cache or unsupported Vary responses are not persisted. A failed request does not replace the last successful observation. Use the existing offline converter for saved XML; do not bypass the pacing cache or schedule the command. If the process was interrupted and leaves a lock, clear only the lock after verifying there is no running acquisition.

The command does not touch the database, register a source, confirm availability or create events. The HTTP transport is verified with synthetic responses only. Deployment-specific approval, worker admission and periodic incremental refresh remain out of scope.

After a separate source approval and [exact canonical mapping](CATALOG_IDENTITIES.md), the existing schedules-only preview can check a reviewed output file. Normal metadata imports, confirmed dates, releasedAt facts, known tracks and schedule-change event publication are refused for this source key. No source was enabled or imported into a real database.

```sh
go run ./cmd/catalog-import -input=schedule.json -schedules-only -preview
```

An approved, exactly mapped secondary source can now be compared against served primary dates with the [read-only citation review](CATALOG_SCHEDULE_AUTHORITY.md#read-only-review-of-a-secondary-calendar-date-citation). Keep the reviewed calendar facts separate from track, territory and timed availability.
