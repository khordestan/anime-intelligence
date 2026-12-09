# Attack on Titan finale: edition and numbering review

An independent producer/licensee comparison found four missing records in the
local preview after the original [three TV seasons](../preview-titan/README.md).
The source units below were checked independently of the preview catalog.
The local IDs refer to these exact editions, not to the underlying manga, recap
programs, later streaming editions, or availability in any country.

| Exact work | First year | Local tracking | Scope and evidence |
| --- | ---: | --- | --- |
| The Final Season Part 1 | 2020 | Season 4 Part 1, 16 TV episodes | The [producer](https://shingeki.tv/news/archives/7527) identifies franchise episodes 60–75. The [opening announcement](https://shingeki.tv/news/archives/5816) distinguishes the local first episode from franchise number 60. The [original](https://shingeki.tv/final/product/final_1/) and [second](https://shingeki.tv/final/product/final_2/) disc volumes preserve 60–67 and 68–75. |
| The Final Season Part 2 | 2022 | Season 4 Part 2, 12 TV episodes | The [producer](https://shingeki.tv/news/archives/7723) counts the original runs separately. The [licensed Blu-ray](https://store.crunchyroll.com/products/attack-on-titan--the-final-season-part-2--bluray--dvd--limited-edition-704400107368.html) independently lists franchise episodes 76–87. The [original NHK plan](https://shingeki.tv/news/archives/6465) identifies Part 2 and a 2022 start. |
| The Final Chapters | 2023 | Season 4, 2 original television specials | The [production announcement](https://shingeki.tv/news/archives/7614) establishes a two-part TV edition, and the [later producer report](https://shingeki.tv/news/archives/8487) confirms both original broadcasts in March and November. The [licensee’s retrospective](https://www.crunchyroll.com/news/announcements/2024/12/20/attack-on-titan-the-last-attack-movie-international-theatrical-release-dates) gives the Japanese civil days: **2023-03-04** and **2023-11-05**, respectively. |
| The Last Attack | 2024 | Film, no numbered episode total | The [film announcement](https://shingeki.tv/news/archives/8487) describes a distinct theatrical cut of both specials, not another story installment. The [licensee’s retrospective](https://www.crunchyroll.com/news/announcements/2026/5/4/attack-on-titan-the-last-attack-united-states-canada-theaters-may-18?pubDate=20260506) confirms the 2024 Japanese release independently. |

The producer later [split the two specials into streaming episodes 88–94](https://shingeki.tv/news/archives/8042).
Those episodes are not two additional parts of the original broadcast edition
or episode numbers for the film. That alternate episodic cut is not added here.
The film's alternate-edition link deliberately does not enter the prequel/sequel
graph. The two original Japanese broadcast days apply only to specials 1 and 2;
the linked citation does not supply a track, instant, distribution window or
current availability. No exact date is imported for either TV part or the
status-only film. No provider fetch, schedule, release event or alert is enabled.

A fresh preview adds four exact records, with a prequel link from the first
final part to the existing Season 3. It does not redefine or replace the three
original seasons. To add the four records to an existing private synthetic
rehearsal, first ensure it contains the reviewed three-season bundle. Then run:

```sh
go run ./cmd/local-preview -rehearsal-state /path/to/rehearsal -add-reviewed-titan-finale
```

The optional upgrade requires an intact existing rehearsal and resolves Season 3
through the existing reviewed source identity. It refuses overlapping names or
alternate editions rather than merging, and installs the new mappings, rows and
links atomically. Replaying a complete install does not rewrite it or change
tracking or follows.

From the repo root, with PostgreSQL 17 tools on PATH:

```sh
LOCAL_PREVIEW_INTEGRATION=1 go test -race -count=1 ./cmd/local-preview \
  -run 'TestFreshPreviewTitanFinal|TestReviewedTitan'
```

This checks missing and conflicting legacy anchors, rollback and replay, retained
private tracking, exact format/episode boundaries, and the cited special dates.
