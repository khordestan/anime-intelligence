# Global Essentials offline baseline

Global Essentials ranks titles by documented public recognition. V1 accepts two kinds of title-level evidence:

- `JURIED_AWARD_WIN` records a win for the specific work in a professionally adjudicated award category. Use the organizer's official published results, such as the Academy's Animated Feature Film results. [Academy Awards results](https://www.oscars.org/oscars/ceremonies/2003)
- `INSTITUTIONAL_SELECTION` records formal selection of the specific work for a curated preservation registry. Use the institution's official selection record. [Library of Congress National Film Registry](https://www.loc.gov/programs/national-film-preservation-board/film-registry/)

Use one stable publisher ID per independent awarding or selecting body, including when it publishes records on multiple sites. Review the exact catalog mapping and the source's use terms under the [data source policy](DATA_SOURCE_POLICY.md). The schema validates the shape of a fixture. Reviewers verify each assertion and publisher identity. Store only permitted factual assertions and citations. The CLI makes no requests to the cited URLs.

Titles with at least one qualifying item rank by distinct evidence kinds descending, then distinct publishers descending, then canonical ID ascending. Repeated citations cannot increase either count. Each result includes the counts and the reviewed evidence that produced them. No account data, popularity counts, genre preferences, aggregate ratings or Discovery coverage scores enter the ranking.

The first baseline favors titles represented in published award and preservation records. It will underrepresent some eras, regions and releases, especially series. A representative evaluation needs independently assigned judgments across these categories. Include relevant titles with no qualifying evidence to measure how much the evidence gate costs in recall.

## Reproduce a synthetic evaluation

```sh
go run ./cmd/evaluate-global-essentials -k 1 < cmd/evaluate-global-essentials/testdata/synthetic.json
```

The report includes the ranked results plus nDCG, fill rate, recall and reciprocal rank at k. The title-ordered baseline ranks the full candidate pool, including unsupported titles. This example gives Global Essentials recall of 1 and title-order recall of 0 at k=1. Bounds are 8 MiB per fixture, 2,000 candidates, 20 evidence records per title and k from 1 to 100.

## Enable the dashboard lane

Set `GLOBAL_ESSENTIALS_FILE` to a local JSON file with `version: 1` and the same `candidates` array as the evaluator. Omit `relevant`, `irrelevant` and `cohorts` from this runtime manifest. Each of its 1–100 candidates must carry at least one reviewed evidence record. The manifest is capped at 1 MiB.

On PostgreSQL API startup, each candidate's ID and title must match the canonical catalog. Invalid manifests fail startup without logging their contents. The API serves the resulting snapshot until restart through `GET /api/v1/recommendations/essentials`. The dashboard shows the lane to signed-out and signed-in users when runtime metadata advertises it. Restart after changing the manifest or reconciling catalog references. An unset file leaves the lane disabled.

The repository ships no live corpus. A representative corpus and held-out judgments remain open.

## Measure evidence coverage

The evaluator reports how many candidates and held-out relevant candidates have qualifying evidence. The recall ceiling at k is the smaller of k and the number of eligible relevant titles, divided by all relevant titles. Compare the ceiling with measured recall to distinguish limited evidence coverage from ordering mistakes.

Use the optional `irrelevant` array for explicit held-out negative judgments. `judgmentCoverage` reports judged and unjudged candidate counts, unjudged top-k positions in each ranking, and a sorted list of title IDs to review across both rankings. The score still uses the supplied positive judgments, so interpret it alongside this coverage.

Use the optional `cohorts` object to name up to 32 groups of candidate IDs, such as release era, format, or region. A title can belong to multiple groups. The report counts evidence eligibility, judgment coverage and relevant retrieval per group at the same global cutoff for both rankings. This helps identify missing source coverage and underrepresented groups without changing rank order.

A five-film pilot used Academy Animated Feature Film wins as the only input and membership in the published 2022 Sight and Sound critics' results as the held-out signal. The cohort deliberately included one film with an Academy win and poll coverage, two additional films in the poll, and two other films released before the poll. At k=3, the ranker filled one slot and retrieved one of three relevant titles, meeting its 0.333 recall ceiling. Alphabetical ordering retrieved two of three. This small, film-only pilot measured the effect of the single source chosen for the trial. It leaves the quality of the ranking across eras, regions, studios and TV series open. [Academy ceremony results](https://www.oscars.org/oscars/ceremonies/2003) · [Sight and Sound critics' poll](https://www.bfi.org.uk/sight-and-sound/greatest-films-all-time)

## Prepare a blind relevance review

Export every exact work in a frozen unjudged pool, including works with no
qualifying evidence and works below the ranking cutoff:

```sh
go run ./cmd/evaluate-global-essentials -review-packet < cmd/evaluate-global-essentials/testdata/jmaf-25-tv.json > review-packet.json
```

The packet contains only version, candidate IDs and their exact display
titles, in a stable ID-derived order independent of the input order, award
evidence, either ranking, or cutoff. The film and the TV edition of the same
franchise must remain distinct identities. This mode does not produce scores
and is not a runtime manifest. The input must be an unjudged pool without
cohort labels; previously assigned judgments are rejected rather than shown
to a second reviewer.

Give a reviewer this packet and a separately written relevance question,
not the source fixture or coverage report. Before looking at model or
baseline results, record positive and negative IDs separately and leave
uncertain entries unjudged. Preserve the frozen pool, add those independent
IDs as `relevant` and `irrelevant` to a separate evaluation fixture, then
run the ordinary evaluator. The packet does not supply independent
judgments, prove quality, or authorize contacting reviewers.

## Unjudged television cohort

Run the offline evaluator with the five-work fixture. The coverage-only mode takes one unjudged candidate pool and reports the number with qualifying evidence before the cutoff. It omits relevance metrics.

```sh
go run ./cmd/evaluate-global-essentials -coverage-only -k 5 < cmd/evaluate-global-essentials/testdata/jmaf-25-tv.json
```

**Source selection.** Tokyo Anime Award Festival describes a fan-voted shortlist followed by professional voting for its work awards. It awards its separate fan prize by public vote. Its site terms require permission to use site information. The project instead manually reviewed one edition of the Japan Media Arts Festival. [TAAF methodology](https://animefestival.jp/en/award/aoy/) · [TAAF results](https://animefestival.jp/en/award/aoy/archive/index.htm) · [TAAF terms](https://animefestival.jp/en/rules/index.htm)

**Attribution and scope.** The project adapted the following factual mappings from the Japan Media Arts Festival website, published by Japan’s Agency for Cultural Affairs, reviewed 2026-12-09 UTC. The 25th Animation Division considered works completed or released between 2020-09-05 and 2021-09-03, including works presented or renewed during that period. The edition identifies the award categories, jury selections and professional jurors’ assessments. The festival’s reuse policy requires attribution and identification of adaptations and reserves entrants’ rights. This fixture uses the organizer’s results, original English labels and links. It contains no entrant material, images, synopsis or juror commentary. [Entry requirements](https://www.bunka.go.jp/j-mediaarts-festival/en/contest/division/entry_guideline/index.html) · [Division results and jury](https://www.bunka.go.jp/j-mediaarts-festival/award/previous/25th/animation/index.html) · [Reuse terms](https://www.bunka.go.jp/j-mediaarts-festival/copyright/)

| Synthetic ID suffix | Exact work | Organizer’s category | Input to ranker |
| --- | --- | --- | --- |
| 001 | [Sonny Boy, original TV series](https://www.bunka.go.jp/j-mediaarts-festival/award/single/sonny-boy/index.html) | Excellence Award | Juried win |
| 002 | [Odd Taxi, original TV series](https://www.bunka.go.jp/j-mediaarts-festival/award/single/oddtaxi/index.html) | New Face Award | Juried win for this TV entry |
| 003 | [Pui Pui Molcar, original TV series](https://www.bunka.go.jp/j-mediaarts-festival/award/single/pui-pui-molcar/index.html) | Social Impact Award | Juried win |
| 004 | [Extra Olympia Kyklos, TV series](https://www.bunka.go.jp/j-mediaarts-festival/award/single/extra-olympia-kyklos/index.html) | Jury Selection | No qualifying evidence in this trial |
| 005 | [Demon Slayer, Mugen Train theatrical film](https://www.bunka.go.jp/j-mediaarts-festival/award/single/demon-slayer-kimetsu-no-yaiba-the-movie-mugen-train/index.html) | Jury Selection | No qualifying evidence in this trial |

A Jury Selection recognizes an entry without awarding a prize or admitting it to a preservation registry. Those two works test that category boundary. The film also fixes the exact format for a title that has a TV adaptation. Each accepted work has one evidence kind and one awarding body. The deterministic tie-break returns IDs 001, 002 and 003. Coverage is three of four TV works and three of five candidates overall. The arbitrary IDs give the order no quality meaning. All five candidates lack independent relevance judgments.

The fixture is evaluation-only. In a disposable PostgreSQL 17 rehearsal the signed-out essentials endpoint returned 404 with the default configuration. After seeding the three matching synthetic IDs and titles and passing their evidenced rows in a temporary runtime manifest, the restricted API returned 200 with the same three ordered records. The experiment covers one festival edition and establishes neither population coverage nor recommendation quality.
