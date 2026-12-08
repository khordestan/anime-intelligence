# Historical episode-scope comparison: MADB 1.2.22

This offline sample projects selected metadata from the versioned Media Arts Database (MADB) and independently compares scope with the animation production sites. It is not a representative accuracy estimate, an approved source import, or streaming availability evidence. No archive, imagery or narrative text is copied. The common external IDs are a manually reviewed crosswalk, not automatic title matching.

## Attack on Titan Season 2 and Season 3

| Scope | Archived collections and programs | Independent production evidence | Decision |
| --- | --- | --- | --- |
| Season 2 | [C16209](https://mediaarts-db.artmuseums.go.jp/id/C16209) explicitly contains total **13**. The program archive links numbered episodes **26–37** and one separately labelled **S** ([M136170](https://mediaarts-db.artmuseums.go.jp/id/M136170)). Its other notation repeats 37. | [Production-site streaming archive](https://shingeki.tv/news/archives/7612) reports **12**; [its prior announcement](https://shingeki.tv/news/archives/4739) gives **26–37**. | The candidate keeps the archived explicit 13 so the evaluator can flag the discrepancy. The reference counts the 12 main episodes; do not treat S, or its repeated notation, as a new numbered episode. |
| Entire Season 3 | [C440816](https://mediaarts-db.artmuseums.go.jp/id/C440816) has no explicit total. The program archive links **38–59** to that single collection; its second part begins with [M840080](https://mediaarts-db.artmuseums.go.jp/id/M840080). | [Part 1 by the production site](https://shingeki.tv/news/archives/4797) is **38–49**. [Its Part 2 announcement](https://shingeki.tv/news/archives/4739) lists **50–59**, and [its later archive](https://shingeki.tv/news/archives/5747) states **22** for the whole season. | A title using only the second part is not this collection. The candidate leaves its collection-level total unknown; the independently reviewed reference records 22 for the whole season. |

The format and whole-season premiere years are taken from the television collection and the [Season 2 broadcast site](https://shingeki.tv/season2/onair/) and [Season 3 premiere announcement](https://shingeki.tv/news/archives/4181). Exact title strings also differ in spaces and character width; those are literal disagreements, not evidence of different works. Status, local release dates, time zone/track, present availability, and all other fields are unjudged in the CLI projections. Review timestamps tag this review batch, not dates of the broadcasts.

## Broadcast midnight and incomplete records

For [Attack on Titan episode 50](https://mediaarts-db.artmuseums.go.jp/id/M840080), MADB records April 28, 2019 with `24:10`. The [production announcement](https://shingeki.tv/news/archives/4737) uses the same Japanese broadcast clock. Read together, that notation corresponds to April 29 at 00:10 Japan time; it does not confirm stream availability.

For [Dorohedoro episode 1](https://mediaarts-db.artmuseums.go.jp/id/M882665), the MADB row already gives January 13, 2020 and still labels the hour `24:00`. The [contemporaneous production announcement](https://dorohedoro.net/news/news_20200112_01.html) instead gives January 12 at `24:00` for TOKYO MX and BS11. Both fields cannot be blindly rolled forward: treating the archive date as a broadcast-day label here would produce January 14, one day after the civil date from the official announcement. These two examples do not establish a general normalization rule. Keep unreviewed dates out of release confirmations.

The checked TV program archive matches seven numbered Dorohedoro records by exact Japanese title prefix: 1 and 3–8. The TV regular-series collection file does not show a matching exact Dorohedoro title; the seven program records do not supply a collection link. The [production site](https://dorohedoro.net/lp/) identifies Season 1 as 12 regular episodes plus a separate OVA. That partial archive subset cannot determine the season total or serve as a season crosswalk. Dorohedoro is not scored by the two-title CLI fixture.

## Reproduce the sample

```sh
go run ./cmd/catalog-check \
  -input docs/evidence/madb-1.2.22-episode-scope/candidate.json \
  -reference docs/evidence/madb-1.2.22-episode-scope/reference.json \
  -coverage -review-discrepancies
```

Source: Media Arts Database dataset [version 1.2.22](https://github.com/mediaarts-db/dataset/releases/tag/1.2.22), provided by the Media Arts Database. The metadata is freely reusable under the publisher's [dataset notice, §1.2](https://github.com/mediaarts-db/dataset/blob/1.2.22/README.md). This project's editors selected, mapped and compared factual fields. The archive attributes the Season 2 collection to TTRP2017 and OFHP2017, its program rows to APDM2017, the episode 50 program to MDATA, and Dorohedoro episode 1 to ATAC.

Downloaded release archive hashes matched the publisher's asset digests: `metadata207_json.zip` (TV regular-series collections), `329af44cd6ae30650d5302a15a96cacc812ae55b3a3b63686066e37e054b8129`; `metadata201_json.zip` (TV programs), `576756be10037a0ba10b7cb7c02815abaf0ebd4b2542cdd6d8683e8aebb54bff`.
