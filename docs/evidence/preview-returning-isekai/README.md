# Reviewed returning fantasy TV editions

These six manually reviewed editions are available in a **fresh disposable
preview** and as an [explicit add-only update for compatible retained
rehearsals](../../../README.md#disposable-postgresql-preview). The previously
reviewed Shield Hero seasons keep their identities. The update requires the
existing exact Shield Hero Season 3 anchor, preserves both synthetic
accounts' data, and rolls both additions back if either conflicts. Neither
path makes a provider network request, starts a worker, predicts a release,
confirms a live release, or delivers a notice.

## The Rising of the Shield Hero

| Exact edition | Regular episodes / plan | Evidence |
| --- | --- | --- |
| Season 4 (2025) | 12 | [KADOKAWA's season entry](https://kadokawa-anime.com/titles/entry-207.html) and its [retrospective announcement](https://group.kadokawa.co.jp/information/promotional_topics/article-13180.html) identify episode 12 as the finale, broadcast September 24, 2025. Only that historical Japanese calendar day is recorded, without a time, track or region of availability. |
| Season 5 | 2027, year only; total unknown | The [official anime news](https://shieldhero-anime.jp/news/) entry dated July 4, 2026 sets a 2027 broadcast window but no precise date or episode count. |

Season 4 links to the existing Season 3 UUID through its exact reviewed
mapping, without modifying that edition's old 12-episode total or borrowing
its metadata.

## Mushoku Tensei

| Exact edition | Regular tracker episodes / plan | Evidence |
| --- | --- | --- |
| Season 1 (2021) | 23 | The [official anniversary review](https://mushokutensei.jp/5th-anniversary/) separates 23 TV episodes from one extra, and records the first broadcast as January 10, 2021. Only that calendar day is recorded. |
| Season 2 (2023) | 24 | The anniversary review counts 25 aired programs. The [official episode list](https://mushokutensei.jp/story/) numbers the regular story 1–24, and the [production announcement](https://mushokutensei.jp/news/230628_1/) identifies the other program as episode 0. Keep episode 0 outside the 1–24 tracker, rather than inventing episode 25 or shifting the numbering. |
| Season 3 Part 1 (2026) | 14 | The publisher's [first chapter notice](https://mushokutensei.jp/news/260704_1/) covers episodes 1–7 and the [second disc](https://mushokutensei.jp/bluray/bluray-3rd-02/) covers 8–14. The disc's date is not a TV broadcast or Part 2 premiere date. |
| Season 3 Part 2 | 2027, year only; total unknown | The [production team's Part 2 announcement](https://mushokutensei.jp/news/260929_2/) gives only the year. It is not Season 4. No future episode numbering is assumed. |

The Part 1 total is not the whole third season's count. The first-season extra
and the second-season episode 0 are not added as separate tracker editions in
this pack. No publication assets, dialogue, synopsis, genre/style inheritance,
streaming claim or additional release data are copied.

From a fresh or successfully updated local preview, the browser check uses
only public read routes on numeric loopback. Install the pinned dashboard dependencies and Chromium in
the checkout as described in the README, then run:

```sh
node web/acceptance/preview-returning-isekai.mjs 3000 8080
```
