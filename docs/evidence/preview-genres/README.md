# Reviewed genres in fresh local previews

Eight already-existing TV editions have an initial, positive-only genre review.
Labels are editorial observations scoped to the exact anime edition, not copied
descriptions, exhaustive classifications or a claim that a service streams it.
Unreviewed labels remain unknown. Genres are separate from demographics, the
reviewed style taxonomy, and season, episode, translation and availability data.

| Exact preview identity | Reviewed genres | Evidence basis |
| --- | --- | --- |
| `editorial-setting-s1 / wistoria-s1` | Action, Fantasy | [Licensed Season 1 edition](https://store.crunchyroll.com/products/wistoria-wand-and-sword-season-1-bluray-704400111228.html) names both. |
| `editorial-setting-s1 / mashle-s1` | Comedy, Fantasy | The [first-season producer materials](https://mashleanime.com/1st/) and [staff discussion](https://mashleanime.com/1st/staffcast/) establish a magic setting and intentionally comic treatment. |
| `editorial-setting-s1 / little-witch-tv` | Fantasy | The [2017 TV episode one](https://littlewitchacademia.jp/tv1st/story/01.html) centers magical schooling and witchcraft, not the separate short films. |
| `editorial-setting-s1 / danmachi-s1` | Adventure, Fantasy | The [original anime introduction](https://danmachi.com/danmachi/story/introduction.html) establishes a would-be adventurer, a goddess and a vast dungeon. |
| `editorial-setting-s1 / delicious-s1` | Comedy, Fantasy | The [producer's first-season premise](https://delicious-in-dungeon.com/en/) centers an expedition through a fantastic dungeon with cooking humor; the [licensed 2024 edition](https://www.netflix.com/title/81564899) describes both genres. |
| `editorial-progression-sample / solo-leveling-s1` | Action, Fantasy | The [2024 anime's opening story](https://sololeveling-anime.net/1st/story/?id=01) describes monster battles and otherworldly dungeons. The [licensee's season-one coverage](https://www.crunchyroll.com/pl/news/features/2024/4/2/solo-leveling-episode-12-season-one-finale-recap) independently identifies the fantasy premise. |
| `offline-preview-reviewed-tv / C15838` | Comedy, Supernatural | The [original TV production's comments](https://mobpsycho100.com/1st/special/officialcomment01.html) and [episode-one story](https://mobpsycho100.com/1st/story/01.html) establish psychic comedy and spirits. |
| `offline-preview-reviewed-tv / C12499` | Sci-Fi | [Sunrise's original 2006 TV work](https://www.sunrise-inc.co.jp/international/work/detail.php?cid=256) centers an alternate political order and advanced humanoid machines. The reviewed TV title is not R2 or the recap films. |

The local-preview CLI adds only the listed genre arrays before importing the three
already reviewed seed snapshots. It does not update a retained rehearsal, add
a provider, modify canonical IDs or change the shared source fixtures. The
first-season reviews do not carry to related entries.

In a fresh preview, open **Catalog filters** and try **Comedy** or **Sci-Fi**.
Combining **Fantasy** with the reviewed style **Leveling outside a game** finds
the original Solo Leveling and DanMachi in this cohort. None of these filters
proves availability; unreviewed titles are excluded without a negative label.

Run the restricted API regression with PostgreSQL 17 tools available:

```sh
LOCAL_PREVIEW_INTEGRATION=1 go test -race -count=1 ./cmd/local-preview -run TestFreshPreviewReviewedGenres
```

For the browser rehearsal, install the pinned web dependencies and Playwright's
Chromium, start a fresh `go run ./cmd/local-preview`, and from the repository root
run `node web/acceptance/preview-genres.mjs`. The two optional arguments are the
loopback dashboard and API ports.
