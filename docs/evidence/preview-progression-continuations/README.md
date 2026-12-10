# Six reviewed TV continuations

The fresh local preview adds these regular-episode totals and direct
prequel links to the existing five reviewed first seasons. A distributor's
cumulative numbering indexes episodes across seasons; it is not the number
of regular episodes in the selected season.

| Exact installment | First TV year | Regular total | Evidence |
| --- | ---: | ---: | --- |
| Solo Leveling Season 2: Arise from the Shadow | 2025 | 13 | Aniplex lists regular episodes [13–18 in volume 1](https://www.aniplex.co.jp/lineup/sololeveling-2/products/detail/?id=5229) and [19–25 in volume 2](https://www.aniplex.co.jp/lineup/sololeveling-2/products/detail/?id=5230). The [official story index](https://sololeveling-anime.net/story/) groups those under Season 2; the [TV page](https://sololeveling-anime.net/onair/) identifies the 2025 run. |
| Shangri-La Frontier Season 2 | 2024 | 25 | The [official box releases](https://anime.shangrilafrontier.com/topics/2009/) explicitly cover regular episodes 26–37 and 38–50 as Season 2. The [first/second-season official archive](https://anime.shangrilafrontier.com/1st2nd/) distinguishes rebroadcasts, and the [original announcement](https://anime.shangrilafrontier.com/1st2nd/topics/1900/) identifies the 2024 run. |
| BOFURI Season 2 | 2023 | 12 | KADOKAWA's [official disc ranges](https://bofuri.jp/bluray/) are 1–4, 5–8, and 9–12. The [episode index](https://bofuri.jp/story/episode.html) agrees; the bonus videos are separate. The [TV page](https://bofuri.jp/onair/) identifies the 2023 run. |
| The Rising of the Shield Hero Season 2 | 2022 | 13 | The [official Season 2 site](https://shieldhero-anime.jp/2nd/) shows the original TV season and lists numbered episodes 1–13. Its last disc contains the regular episodes 9–13. |
| The Rising of the Shield Hero Season 3 | 2023 | 12 | The [official Season 3 site and disc listing](https://shieldhero-anime.jp/3rd/) mark the separate original TV season and cover regular episodes 1–4, 5–8, and 9–12. |
| One-Punch Man Season 2 | 2019 | 12 | [VIZ lists 13–24 as 12 TV episodes](https://www.viz.com/anime/tv-show/one-punch-man-video/video-unit/44). The official [first](https://onepunchman-anime.net/goods/bd/season2_1.php) and [last](https://onepunchman-anime.net/goods/bd/season2_6.php) disc pages distinguish the regular episodes and the bonus OVAs. The [TV page](https://onepunchman-anime.net/onair/) distinguishes the initial recap from the 2019 regular run. |

No claims about later seasons, styles, release dates, times, tracks, streaming
availability, or notices are copied or implied by this batch. The previously
reviewed first-season style evidence remains attached only to those exact works.
Previously initialized rehearsals are not modified unless explicitly opted in
with `-add-reviewed-continuations`. Only retained synthetic rehearsals with all
five exact reviewed originals can accept it; the all-or-nothing update never
replaces an existing entry or erases progress.

A separate [manual review of season-two mechanics](../leveling-cases/README.md)
adds independently sourced styles to Solo Leveling and Shangri-La Frontier in
fresh previews. The retained metadata-only upgrade still imports no styles.

## Broadcast-day evidence in fresh previews

Fresh previews add two historical Japanese broadcast days on the existing Shangri-La Frontier Season 2 identity. TELASA distinguishes its “Aired on” field from the service listing's viewing window. The Japanese broadcast calendar also records both episodes on MBS and TBS on those days. Aniplex identifies the regular second-season run as cumulative episodes 26–50. [Broadcast calendar](https://cal.syoboi.jp/tid/7180/time), [publisher numbering](https://www.aniplex.co.jp/shangrilafrontier/).

| Publisher episode | Season-local episode | Japanese broadcast day | Episode citation |
| ---: | ---: | --- | --- |
| 49 | 24 | 2025-03-23 | [TELASA episode 49](https://www.telasa.jp/videos/250193) |
| 50 | 25 | 2025-03-30 | [TELASA episode 50](https://www.telasa.jp/videos/250726) |

The source links identify the reviewed Japanese broadcast context. Audio and subtitle versions, other territories, service publication dates and current availability remain unknown. For Solo Leveling Season 2, cumulative 25 is local 13. Its official schedule uses the Japanese late-night convention of Saturday 24:00. Neither a generic weekly slot nor a distributor date establishes the calendar day of that particular Japanese broadcast here, so its finale date remains unknown. [Solo Leveling broadcast schedule](https://sololeveling-anime.net/onair/).

The producer lists 2027-01-10 as the planned Japanese network premiere of Shangri-La Frontier Season 3. The preview links an ANNOUNCED third TV season to Season 2 and shows the cited day as an unconfirmed title-level plan in Details and in unscoped upcoming evidence. The episode total stays unknown. There are no numbered episode predictions or confirmations for the announced season. [Producer’s Season 3 broadcast plan](https://anime.shangrilafrontier.com/onair/).

With PostgreSQL 17 binaries on PATH, run `LOCAL_PREVIEW_INTEGRATION=1 go test -race ./cmd/local-preview -run Continuation -count=1`. The restricted HTTP regression checks season-local and cumulative queries, SUB/DUB scope, the separate announced identity, retained replay, and empty event, delivery and schedule tables. Previously created rehearsals and the original six-title retained upgrade preserve their original scope.

See the [exact-edition beta genre review](../private-beta-offline-cohort/GENRES.md)
for the fresh preview’s independently reviewed genre labels.
