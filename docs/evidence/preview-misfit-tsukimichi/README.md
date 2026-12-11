# Reviewed Misfit and Tsukimichi TV editions

These six entries are included in fresh local PostgreSQL previews. The
existing [add-only catalog refresh](../../../README.md#disposable-postgresql-preview)
can install them into an initialized synthetic rehearsal without replacing
saved progress or assigning existing data to new editions. The scope is
positive, manually checked TV identity/count evidence and one production
announcement, not a calendar or availability source.

## The Misfit of Demon King Academy

| Exact edition | Regular episodes | Publisher evidence |
| --- | ---: | --- |
| Season 1 (2020) | 13 | [Aniplex's notice](https://www.aniplex.co.jp/lineup/maougakuin/news/detail/?id=54508) explicitly states 13, and the [official archive](https://maohgakuin.com/1st/story/) lists all 13. |
| Season 2 Part 1 (2023) | 12 | [Aniplex](https://www.aniplex.co.jp/lineup/maougakuin02/) identifies the 2023 first arc; the [official Season 2 site](https://maohgakuin.com/) groups episodes 1–12 in its first cour. |
| Season 2 Part 2 (2024) | 12 | The [official Season 2 site](https://maohgakuin.com/) lists the April 2024 second cour and groups episodes 13–24 there. |

Part 2 links to Part 1 within Season 2; it is not Season 3 or a 24-episode
tracker entry. The catalog detail shows the original numbered range and the
equivalent 1–12 part-local range together. It does not import provider
episode identifiers or silently treat 13–24 as part-local numbers. The
second cour's continuation and the first cour's broadcast interruption do
not establish extra episodes or a recurring schedule.

## Tsukimichi: Moonlit Fantasy

| Exact edition | Regular episodes | Publisher evidence |
| --- | ---: | --- |
| Season 1 (2021) | 12 | The [official broadcast archive](https://tsukimichi.com/1st/onair/) identifies the original run; the [official episode list](https://tsukimichi.com/1st/story/) ends at 12. |
| Season 2 (2024) | 25 | The [official series website](https://tsukimichi.com/) identifies the 2024 season, the [final regular listing](https://tsukimichi.com/story/25/) is episode 25, and the [final volume](https://tsukimichi.com/bd/vol4/) contains episodes 19–25. The disc date is not a broadcast or availability date. |
| Season 3 | Unknown | The [production announcement](https://tsukimichi.com/news/628/) confirms a third television season but supplies no year, premiere window, or count. The catalog does not derive a year from the announcement date. |

No episode days, predictions, timed confirmations, genres, availability
links or release jobs are imported from these pages. Only the exact titles,
unambiguous counts, TV relationships, seasons and parts, and citation
references are recorded; no source media or prose is copied. The data is
not published as a provider feed or interpreted as licensed network access.

Against a fresh or successfully refreshed local preview, the read-only
Chromium check uses public loopback routes:

```sh
node web/acceptance/preview-misfit-tsukimichi.mjs 3000 8080
```
