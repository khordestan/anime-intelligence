# Evidence-backed Personal Match API

**Beta status.** The dashboard labels Personal Match, Discovery and Global
Essentials as experimental. Their rankings haven't been scored against blind,
independent judgments (gate 3 of [private-beta readiness](PRIVATE_BETA_READINESS.md#gate-status)).
Remove a label only after that feature's blind review passes.

PostgreSQL mode exposes GET /api/v1/preferences, PUT/DELETE /api/v1/preferences/{featureKey}, and GET /api/v1/recommendations?limit=20. Every route requires a verified authenticated account. The API never accepts a target user ID. Reapply deployments/runtime-role.sql for feature-evidence reads and owner-scoped preference writes; startup checks the new evidence read grants.

Preference lists include active non-spoiler-sensitive features, ordered by key and bounded to 256. Weight=null means no declared preference. PUT accepts a finite weight from -1 (avoid) to +1 (prefer), including explicit neutral zero, with declared confidence one. DELETE removes only DECLARED origin; ratings remain intact. Existing export and account-deletion boundaries cover these preferences.

Ranking reads one consistent snapshot of the owner's declared preferences, newest 1000 series ratings and at most 500 untracked candidates with eligible evidence overlapping the owner's profile feature keys. Candidate retrieval first favors distinct reviewed traits the owner prefers. Among titles with the same positive overlap it favors fewer traits the owner avoids; ties use canonical ID. Candidates with no preferred match use the previous overlap order as a fallback. Avoided traits still affect the final compatibility score and evidence. This prevents a catalog full of avoided traits from filling the preselection before a preferred title can be scored. Only CURATED observations with a nonblank reference, SERIES scope, NONE spoiler level, positive confidence, nonfuture timestamp and active non-spoiler-sensitive taxonomy qualify. The latest eligible observation per title and feature wins. A latest value of zero suppresses earlier positive evidence. It does not occupy a candidate slot, contribute to a taste signal or appear in an explanation. Unreviewed provider tags, community/model assertions and missing references do not become features automatically.

Own ratings derive signals in memory; no inferred profile is persisted. The response profile contains up to 256 key-ordered active non-spoiler features, with separate optional declared and inferred weight/confidence signals. Inferred signals include the number of the caller's series ratings that contributed eligible evidence for that feature. The inferred signal may include a short list of the caller’s contributing title ratings. It omits private database record identifiers. These algorithmic strengths are not probabilities. Responses include bounded feature-key match/mismatch evidence, not raw references, free prose, credential fields or another account's records. Scores are deterministic compatibility scores, not calibrated probabilities. Ties use canonical IDs and feature keys.

Without supported evidence the result is empty. No real user history or fabricated taxonomy observations are seeded. The offline reviewed importer is available; real evidence coverage, editorial review, retrieval evaluation, global/discovery lanes, feedback learning and hybrid AI remain pending. No external AI call or public deployment is enabled.

## Dashboard

Verified PostgreSQL accounts can open Personal Match settings to edit/reset declared feature weights and inspect supported matches with feature-key evidence. Empty evidence is stated explicitly. Inputs and results stay in memory; keyed remounts, unmount guards and session/request revisions prevent late results crossing accounts. The panel distinguishes declared input from own-rating-derived direction/strength, explains that scores and strengths are not probabilities, and shows computation limits. It never calls an LLM.

If a refresh of preferences, matches, hidden titles or Discovery fails,
sections that loaded successfully stay usable. The failed section is marked
unavailable or shows its last loaded results, not a new empty result. A
confirmed preference change is still saved if a follow-up read fails. Refresh
to retry the reads rather than submitting the change again. A session expiry
or verification error still applies to the whole private panel, even if a
different section failed at the same time.

Consistent preference/ranking reads retry at most three times for PostgreSQL serialization/deadlock conflicts, rechecking session/owner/verification on every attempt. Cancellation and other failures are not retried. Mutations are not part of this retry wrapper. This avoids transient failures when a concurrent session-row update invalidates a repeatable-read snapshot.

## Offline ranking evaluation

Run `go run ./cmd/evaluate-personal-match -k 10 < fixture.json` to compare Personal Match against ascending title order with canonical ID as the tie-breaker. Each case supplies its training ratings, preferences, candidates, optional exclusions, and held-out relevant candidate IDs. Already-rated and explicitly excluded titles cannot appear in either ranking or in the relevance labels. The evaluator uses the same ranking engine and accepts a preselected candidate set, so it measures ranking within that set. Catalog retrieval quality requires a separate evaluation.

Run the synthetic smoke fixture with `go run ./cmd/evaluate-personal-match -k 1 < cmd/evaluate-personal-match/testdata/synthetic.json`.

### Prepare a blind Personal Match review

Freeze the exact public title IDs and edition names in an **unjudged** v1
evaluation suite. Use synthetic profiles or profiles explicitly approved for
this purpose; do not put real account data in a fixture. Give the reviewer a
separate, fixed synthetic taste brief keyed by case ID, not the ranking inputs
or output. Record that brief and choose a new case ID if the taste question
changes.

```sh
go run ./cmd/evaluate-personal-match -review-packet \
  < cmd/evaluate-personal-match/testdata/review-unjudged.json > packet.json
go run ./cmd/evaluate-personal-match -k 1 \
  -review-judgments cmd/evaluate-personal-match/testdata/review-labels.json \
  < cmd/evaluate-personal-match/testdata/review-unjudged.json
```

The packet contains only case IDs, exact eligible work IDs and public titles,
plus a cohort digest. It excludes already-rated and explicitly excluded
works, and omits training data, features, scores and ranks. Deterministic
hash ordering is independent of every ranking, including alphabetical
order. Works filtered out by the retrieval cap still enter the packet.
Reviewers return the matching digest and one case row per packet case:
`relevant` and `irrelevant` hold judged work IDs; leave uncertain works out
of both. A case needs a positive judgment to score. Duplicate, off-cohort or
conflicting labels fail the evaluation instead of silently shifting the
denominator.

Reports from this mode show the digest and per-case whole-cohort judgment
coverage, separate from the existing unjudged counts at the ranking cutoff.
The digest binds case and public work identities, not the taste brief,
features, evaluation cutoffs or evidence provenance. Keep the brief fixed
and separately record any configuration changes when reusing judgments.
This synthetic example scores one retrieved positive out of two reviewed
positives, not 100% recall, and leaves one of four works unjudged. It does
not measure model quality, viewer satisfaction or representative ranking.

The [restricted-runtime progression probe](evidence/personal-match-leveling-context/README.md)
scores actual Personal Match responses for two synthetic taste briefs and nine
exact public editions. Review labels remain out of ranking inputs. An added
review made one relevant film retrievable in the wider list, but did not
improve top-five recall on this small sample.

### Publisher-premise quality probe

```sh
go run ./cmd/evaluate-personal-match -k 3 < cmd/evaluate-personal-match/testdata/publisher-settings.json
```

This offline probe uses the same six exact TV entries for two synthetic preferences, with no ratings, reactions, real accounts, or private histories. The recommender gets positive evidence and a single declared preference, not the relevance labels. The labels are editorial judgments from premise descriptions, not measurements of viewer satisfaction. The two intents are (1) a story substantially set around attending a magic school, and (2) a story where adventurers meaningfully explore an underground dungeon. Other uses of magic or a passing dungeon appearance do not suffice. The contrast judgments describe only these intents, not the absence of a setting everywhere in a series.

| Entry | Magic school | Dungeon expedition | Primary reference and basis |
| --- | --- | --- | --- |
| Wistoria: Wand and Sword (2024) | Relevant | Relevant | [Official anime site](https://wistoria-anime-en.com/1st/) describes Will attending an academy and undertaking dungeon expeditions for credits. |
| Mashle: Magic and Muscles (2023) | Relevant | Irrelevant | [Official anime site](https://mashleanime.com/1st/) centers the premise on enrollment and advancement at wizard school, not an expedition into a dungeon. |
| Little Witch Academia (2017 TV) | Relevant | Irrelevant | [Official TV episode one](https://littlewitchacademia.jp/tv1st/story/01.html) centers the premise on Akko gaining entry to Luna Nova and starting school. |
| Is It Wrong to Try to Pick Up Girls in a Dungeon? (2015) | Irrelevant | Relevant | [Official first-season premise](https://danmachi.com/danmachi/story/introduction.html) and [episode one](https://danmachi.com/danmachi/story/episode1.html) describe Bell's adventures in Orario's underground labyrinth, not school attendance. |
| Delicious in Dungeon (2024) | Irrelevant | Relevant | [Official first-season introduction](https://delicious-in-dungeon.com/en/) follows a party descending through the dungeon on a rescue, not school attendance. |
| Overlord (2015) | Unjudged | Unjudged | [Official first-season introduction](https://overlord-anime.com/_season1/introduction.html) supports a magical dark-fantasy premise. This probe does not resolve either narrower setting for this title. |

The scorer inputs reuse the positive observations in [academy/dungeon evidence](evidence/academy-dungeon/features.json) and [protagonist premises](evidence/protagonist-premises/features.json) for the corresponding fixture IDs. A cap of three intentionally exercises a narrow preselection. Each probe retrieved and ranked all three judged matches in its first three places; alphabetical order found one of three school matches and two of three dungeon matches. At `-k 5`, Overlord is returned by the baseline and counted as unjudged, not a reviewed negative. A regression also removes only Wistoria's dungeon observation while keeping its positive judgment: dungeon retrieval and ranking recall both drop to two of three, while school ranking and the alphabetical baseline stay unchanged. This shows how an evidence gap can hide a relevant title. The restricted PostgreSQL API regression imports the five reviewed setting titles with the curator role and checks the corresponding lists for two verified synthetic owners. It then applies a simulated withdrawal for Wistoria’s dungeon observation through the curator, checks that only the dungeon list changes, and leaves the original source fixture untouched. The titles were chosen for contrast and the input features and judgments share premise sources; this is neither representative nor independent human review and does not measure live database coverage.


The output gives recall@k and reciprocal rank@k per case and the mean across cases. Recall divides relevant hits by the number of relevant candidates. Reciprocal rank is the inverse of the first relevant result position within k, or zero if no relevant result appears. Use reviewed or synthetic fixtures without account identifiers or real watch histories.

```json
{"version":1,"cases":[{"id":"example","preferences":{"synthetic.feature":{"weight":1,"confidence":1}},"candidates":[{"animeId":"synthetic-title","title":"Synthetic title","features":[{"key":"synthetic.feature","value":1,"confidence":1}]}],"relevant":["synthetic-title"]}]}
```

Candidate retrieval only uses feature keys that can contribute to the compatibility score under the default blend. Neutral or zero-confidence signals can still appear in the profile when applicable.

The evaluator also reports binary nDCG@k and fill rate for both rankings. nDCG gives more credit to relevant titles near the top and normalizes by the ideal order at the same cutoff. Fill rate is the number of returned titles divided by k, so a result set with insufficient eligible evidence can be distinguished from a full list with poor relevance.

Set `candidateLimit` on the v1 suite to a value from 1 to 500 to evaluate the retrieval cap as well. The evaluator accepts up to 2,000 fixture candidates per case in this mode. It mirrors the database order: preferred overlaps first, fewer avoided overlaps for tied candidates with preferred traits, then canonical ID. Candidates with no preferred overlap keep the overlap-count fallback. Fixtures supply already-eligible, current evidence. The report adds the retrieved candidate count and the share of held-out relevant titles retrieved per case, plus mean retrieval recall. The title baseline still uses the full eligible fixture. Omitting the limit preserves ranking-only evaluation.

## Hide a Personal Match

PUT /api/v1/recommendations/dismissals/{animeId} hides a canonical catalog title from the verified caller's Personal Match. DELETE on the same resource restores eligibility. Both operations are idempotent. The dashboard can undo its latest hide during the current session. Migration 000023 and refreshed runtime grants are required.

GET /api/v1/recommendations/dismissals lists the verified caller's hidden titles in catalog UUID order, up to 50 per page. Pass `nextCursor` as `after` to continue. The dashboard's Manage hidden matches control lists and restores these saved titles.

## Evaluate Discovery ranking offline

Run `go run ./cmd/evaluate-discovery -k=10 < suite.json` with a version 1 suite. A case has an `id`, `knownFeatures` from its fixture library, candidate IDs and current eligible positive `features`, and independently judged `relevant` candidate IDs. Set `excluded` on tracked or hidden candidates and supply an optional `feature` to match a Discovery filter. List reviewed negative judgments in optional `irrelevant`. The report counts unjudged returned titles for each ranking at the requested cutoff. Each case lists the unique `reviewCandidateIds` in candidate ID order so reviewers can find them without using their rank positions. Ranking metrics continue to give credit only for confirmed relevant titles.

The `judgmentCoverage` counts show eligible titles, positive and negative judgments, and how many results each ranking returned or left unjudged at the cutoff. The report includes totals for each case, each library evidence group, and the full suite. Totals count candidate-and-case pairs, so a title that appears in two cases contributes twice.

Run the synthetic smoke fixture with `go run ./cmd/evaluate-discovery -k 1 < cmd/evaluate-discovery/testdata/synthetic.json`.

Coverage ranks all eligible titles by positive feature count. Unfamiliar mode ranks titles by the number of features absent from the fixture library and omits titles with zero unfamiliar features. Both break ties by candidate ID and use the same judged relevant set to compute recall, rank and fill metrics. The report also gives means and case counts for fixtures with and without known library features. A library may contain titles without eligible evidence, so a case without known features can represent an empty library or a populated library without reviewed features. Use synthetic or approved fixtures. Representative evaluation still needs independent held-out judgments and a catalog with enough reviewed coverage.


### Include relevant titles without reviewed evidence

Omit the suite's `judgmentScope` to preserve the original eligible-only
evaluation. Set `"judgmentScope":"catalog"` to judge any **non-excluded**
candidate supplied in the fixture, including candidates with no reviewed
features or no reviewed feature matching the selected filter. It does not
change which titles either ranking can return. Recall and ideal nDCG use all
explicitly judged relevant titles in the supplied catalog cohort. Unjudged
titles are not negatives, and excluded titles (for example already tracked or
hidden) cannot be supplied as judgments in either mode.

In catalog mode, `catalogCoverage` separates zero eligible positive features,
other reviewed features but no filter evidence, and eligibility for regular
and unfamiliar ranking. Per-case sorted IDs identify the relevant titles
blocked by the two evidence gates for review. The existing `judgmentCoverage`
continues to describe just candidates passing the filter and evidence gates.
Both reports count title-and-case pairs in aggregates. A relevant candidate
missing a matching review is a coverage gap, not necessarily a ranking defect.

### Prepare a blind Discovery review

Before inspecting rank output, freeze the case intent and exact public editions.
Use an **unjudged** v1 suite with `"judgmentScope":"catalog"`, a stable
case ID, and an exact public `title` for every non-excluded candidate.
Include the year and edition when they disambiguate a work. Use only a
purpose-built public or synthetic fixture, not an account export or real
watch history. The same candidate ID must refer to the same edition in
every case.

```sh
go run ./cmd/evaluate-discovery -review-packet \
  < cmd/evaluate-discovery/testdata/public-mystery-review.json
```

The packet has case IDs and exact candidate IDs and titles only. Excluded
works do not appear. Works with no review or no matching feature do appear:
otherwise reviewers could not find true positives the ranker never sees.
Within each case the order is a stable hash of case ID and candidate ID,
not input row order, the feature filter, library features, score or cutoff.
The command rejects packet input with existing judgments. Without
`-review-packet`, the ordinary evaluator still requires a relevant judgment
and produces its existing report.

Give the reviewer the packet and the frozen intent, but not the input
evidence or ranked output. In the example, the intent is whether uncovering
unknown information drives major plot progression in the original TV edition,
not whether a show has a mysterious atmosphere. Assign `relevant` or
`irrelevant` by exact ID and leave uncertain works unjudged. Record source and
rationale separately, without account information.

Keep the labels in a separate JSON file. Copy `packetSha256` from the saved
packet, not from a rerun after editing the cohort. This illustrative format
uses invented IDs:

```json
{"version":1,"packetSha256":"COPY_FROM_SAVED_PACKET","cases":[{"id":"frozen-intent","relevant":["example-original"],"irrelevant":["example-remake"]}]}
```

```sh
go run ./cmd/evaluate-discovery -k 10 -review-judgments reviewed-labels.json \
  < frozen-unjudged-suite.json
```

The evaluator verifies the packet receipt before scoring and echoes it as
`reviewPacketSha256`. It refuses changed case IDs or public candidate
identities, missing or repeated case rows, excluded or contradictory
judgments, and suites that already have inline judgments. Every scored
case still needs at least one relevant judgment. Unreviewed and uncertain
works stay in the cohort without becoming negatives.

The SHA-256 receipt binds the canonical v1 packet, including the displayed
titles and the non-excluded IDs under each frozen case ID. It does not expose
or bind scoring evidence, feature filters, cutoffs or the intent text.
Use a new case ID if the review question changes, and record the ranking
configuration separately for each comparison. This allows rerunning the
same judgments after an evidence improvement without quietly changing the
reviewed cohort. The receipt is not a signature, nor does it verify
reviewer independence or relevance. The six-work example is a review
preparation fixture, not an evaluation result.

### Independently judged catalog-gap probe

```sh
go run ./cmd/evaluate-discovery -k 5   < cmd/evaluate-discovery/testdata/publisher-catalog-gaps.json
```

This frozen nine-edition preview cohort has two separate editorial intents.
**Dominant from the start** requires a central protagonist already shown to
outclass ordinary challenges, without relying on a later transformation.
**Substantial dungeon arc** requires party-style expedition in a dungeon
across a material arc, not a passing scene or a generic fantasy premise.
Judgments use the linked producer or licensee sources, not the catalog labels
or ranked output. Existing app features are supplied separately and never
changed by the fixture. The sample is deliberately selected, not viewer
feedback or representative ranking accuracy.

| Exact work | Independently judged intent | Reference |
| --- | --- | --- |
| One-Punch Man (2015) | Dominant from the start | [Producer's first-season first disc](https://onepunchman-anime.net/goods/bd/bd_1.php) presents Saitama's overwhelming strength as an existing trait. |
| One-Punch Man Season 2 (2019) | Dominant from the start | The [second-season announcement](https://onepunchman-anime.net/news/archives/1525) identifies that same starting ability for the continuation; this is a separate edition, not a copied first-season tag. |
| Mashle: Magic and Muscles (2023) | Dominant from the start | The [licensee's season-one coverage](https://www.crunchyroll.com/id/news/features/2023/5/23/what-makes-mashle-magic-and-muscles-so-magical) describes exceptional physical ability overcoming magical tasks from the outset. |
| Mob Psycho 100 (2016) | Dominant from the start | The [licensed first-season Blu-ray](https://store.crunchyroll.com/products/mob-psycho-100-season-1-classics-bluray-704400103926.html) describes the lead's existing psychic power as central to the original television run. |
| Little Witch Academia (2017 TV) | Not dominant from the start | The [producer's episode 3](https://littlewitchacademia.jp/tv1st/story/03.html) describes an inexperienced lead who cannot perform basic magic. The narrower negative is not a judgment about later abilities. |
| Wistoria: Wand and Sword (2024) | Substantial dungeon arc | The licensee's [episode 10](https://www.crunchyroll.com/watch/G4VUWKX2G/our-dream) and [episode 11](https://www.crunchyroll.com/watch/G4VUQ597N/) describe the same party expedition through successive dungeon floors. |
| Is It Wrong to Try to Pick Up Girls in a Dungeon? (2015) | Substantial dungeon arc | The producer's [premise](https://danmachi.com/danmachi/story/introduction.html) and [first episode](https://danmachi.com/danmachi/story/episode1.html) place the recurring adventure in the underground labyrinth. |
| Delicious in Dungeon (2024) | Substantial dungeon arc | The [licensee's official release guide](https://www.netflix.com/tudum/articles/delicious-in-dungeon-release-date-news) describes a party's descent as the main expedition. |
| Frieren: Beyond Journey's End (2023 first season) | Substantial dungeon arc | The [producer's second-exam arc](https://frieren-anime.jp/news/2134/) and [episode 25](https://frieren-anime.jp/story/1st/ep25/) locate the group trial in a dungeon across multiple episodes. |

All other candidate/intent pairs stay unjudged. The [fixture](../cmd/evaluate-discovery/testdata/publisher-catalog-gaps.json)
has no user accounts, saved titles, real viewing or feedback. It uses no LLM
and imports no observations. In the frozen pre-review preview baseline,
the relevant titles eligible for filtered Discovery at `k=5` were **1 of 4** for a dominant
protagonist and **3 of 4** for a substantial dungeon arc. In the first case,
two relevant editions have no reviewed feature, and Mashle has reviewed
school evidence but no reviewed dominant-protagonist feature. In the second,
Frieren has no reviewed feature for the ranker to use. Eligible-only scoring
on the same returned positives would show both cases as **100% recall**.
These gaps identify candidates to review independently, not tags to copy from
evaluation into the ranking input.

With PostgreSQL 17 tools on PATH, `LOCAL_PREVIEW_INTEGRATION=1 go test -count=1
./cmd/local-preview -run '^TestFreshPreviewDiscoveryPublishedEvidenceGaps$'`
checks the exact nine edition mappings, projects their current reviewed
features under the restricted runtime, and verifies membership in the actual
filtered Discovery API under a synthetic verified account. It re-scores those
current features against the frozen judgments without rewriting the baseline.


### Independently reviewed follow-up

A [separate protagonist evidence review](evidence/preview-discovery-styles/README.md)
adds three sourced positives to the fresh preview. The same nine-edition
cohort now returns **4 of 4** for a dominant protagonist at `k=5`, up from
**1 of 4**. This is measured on the cases being repaired, not held-out
validation of the new observations. The frozen CLI baseline is unchanged.

The independent Frieren sources show a substantial multi-episode dungeon
**trial**. The production taxonomy's **Dungeon exploration** feature
requires recurring exploration central to the work, not one trial.
Therefore the exact first season remains untagged for that narrower style,
and the broader substantial-arc probe still returns **3 of 4**. This remaining
difference is a mismatch between the viewer intent and the filter definition,
not a reason to attach a tag the source does not establish.


The [continuation progression probe](evidence/progression-continuation-retrieval/README.md)
scores actual filtered results for two exact intents. Two newly sourced
season-two cases become eligible, but the reviewed in-game numerator at
five does not improve. Keep first-page ordering, eligible coverage and
representative quality separate.

## Discovery

GET /api/v1/recommendations/discovery returns untracked, unhidden titles for the verified caller. It works before any preferences or ratings are available. Titles are ordered by the number of distinct positive features supported by their latest eligible curated observations, with canonical ID as a stable tie-breaker. Evidence counts describe catalog coverage. The endpoint defaults to 20 titles and accepts limits from 1 to 50. Hiding or restoring a title affects its eligibility in both Personal Match and Discovery.

Discovery includes `nextCursor` when more titles are available. Pass its `animeId` as `after` and its `evidenceCount` as `afterCount`. The dashboard appends further pages and deduplicates titles if catalog evidence changes between requests.

Discovery shows up to four feature names per title, ordered by the product of the curated feature value and confidence, with feature key breaking ties. Names come from the same eligible positive observations used for the evidence count. The response also includes paired keys and names in `featuredEvidence`, which the dashboard uses to apply that exact feature filter from a result.

Use `featureKey` to require positive evidence for a feature from the preferences taxonomy. Other eligible features still contribute to the title's evidence count and ranking. A filtered result also returns the exact `matchedFeature` key and name from
that eligible observation, even if it is not one of the four featured labels.
The dashboard shows that reason separately when it would otherwise be absent.
Unfiltered requests omit it. The match reason does not affect ranking, the
featured-label limit, or whether a feature is missing from the owner's library.
For filtered pagination, send the same `featureKey` and the cursor's
`featureKey` as `afterFeature`. Unknown keys have no results.


Select **Explore features missing from my library** or pass `unfamiliar=true` to rank by the number of supported features with no positive eligible evidence on titles you have saved. A title needs at least one such feature. The mode uses only the verified caller's library and does not interpret absence as a dislike. The existing feature filter still applies. Featured labels show unfamiliar evidence first and each row reports `unfamiliarCount` as well as the full `evidenceCount`.

A cursor in this mode carries `unfamiliar: true` and its `evidenceCount` refers to the unfamiliar ranking count. Send that count as `afterCount` and send `afterUnfamiliar=true` together with `unfamiliar=true`. Switching modes starts from the first page. With an empty or unevidenced library, every eligible positive feature is unfamiliar.

Choose a feature in Discovery to prefer, avoid or clear it for Personal Match. Prefer and Avoid set the declared weight to +1 or −1. Clear removes the declared weight. The preference editor still accepts intermediate weights. The same verified-owner preference record drives Personal Match and appears in account exports.

The **Personal Match results limit** selector requests up to 10, 20, 50 or 100 matches. The current result stays visible after a failed change. The selection is retained while the account dashboard is mounted.

Discovery’s **More like this** and **Less like this** save a private reaction to a title. Select an active reaction again to clear it. **Manage title feedback** lets you switch or clear reactions, including for titles you later tracked or hid. Personal Match uses the 100 most recent reactions to build fallback signals from eligible positive features. Declared preferences and rating-derived signals take precedence for each feature. The dashboard shows the number of reactions contributing to a fallback signal. Reactions are included in account export and deleted with the account.

In **Manage title feedback**, choose **Correct title** to move a saved reaction after reviewing the intended catalog title. The move preserves the original reaction and timestamp. A changed reaction or a destination with your own saved reaction blocks the move.

In **Manage hidden matches**, choose **Correct title** to review the intended destination. Confirming restores the previous title’s eligibility and hides the destination in Personal Match and Discovery. The correction applies only to your hidden titles.

### Evaluate Discovery reactions

A v1 Personal Match evaluation case can include up to 100 earlier title reactions under `feedback`. Each reaction supplies a unique `animeId`, a `direction` of 1 for a positive reaction or -1 for a negative reaction, and its eligible `features`. Reaction titles must be outside the case's candidate set, keeping the held-out judgments separate from training.

The existing Personal Match metrics run with ratings and declared preferences. When a case supplies reactions, the evaluator runs the same candidate selection and ranking again with title feedback applied. It reports the paired means across cases with reactions and, when a retrieval cap is set, retrieval metrics for both runs. Use synthetic or approved evidence and judgments. A representative longitudinal dataset remains open.

The paired Personal Match report also groups cases with reactions into positive-only, negative-only, and mixed directions. Each present group gets its own case count and paired ranking means. With a retrieval cap, the overall comparison and each direction group also report `retrieval.withoutFeedbackMeanRecall` and `retrieval.withFeedbackMeanRecall` over the same paired cases. Cases without reaction fixtures contribute only to the unpaired report. Small groups describe the supplied fixtures and need representative judgments before drawing conclusions about deployment.

For each Personal Match case, add explicitly reviewed negative candidate IDs under `irrelevant`. Each ID must be eligible, unique, and absent from `relevant`. The report counts unjudged top results separately for the title baseline and each Personal Match run. The sorted `judgmentCoverage.reviewCandidateIds` list deduplicates titles across those rankings for follow-up review. Ranking scores continue to award credit only for known relevant titles, so use the coverage counts to interpret incomplete judgments.

In **Your feature preferences**, expand **Recent ratings behind** a feature to see up to three of your own series ratings behind its inferred signal. The sample is ordered by rating recency and drawn from the same eligible observations as the displayed supporting count. A neutral series rating does not contribute. The list represents examples from the inference, and a declared preference can take precedence for ranking.

In **Library summary**, open **Load monthly viewing history** to see completed viewing passes grouped by their UTC archive month. The view covers the current and previous eleven months. Each month shows how many archived passes included a series rating and their average. The dates describe archive actions when a rewatch started.

When both saved Discovery reactions match, load both entries in **Manage title feedback**, select **Correct title** on the duplicate, and choose **Keep destination feedback**. This keeps the destination reaction and its original timestamp. If either reviewed reaction changes, reopen the list before confirming again.

For opposing reactions, the confirmation shows which direction will be removed and which will be kept. Start the correction from the title whose reaction you want to remove.
