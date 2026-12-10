# Reviewed genres in fresh local previews

This positive-only genre review covers seventeen existing TV editions.
The later broadcaster reviews are documented separately.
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

### Classic television batch

Each row was reviewed independently for the exact TV edition, even where an
original and its sequel carry the same labels. No film or other adaptation
inherits a genre. The first three Pierrot works and Yu Yu Hakusho are tagged
as Action and Fantasy by their producer. Hikaru no Go is labelled Sports in
the producer's catalog for its competitive Go story, not for physical combat.

| Exact preview identity | Reviewed genres | Evidence basis |
| --- | --- | --- |
| `offline-preview-reviewed-tv / C10296` | Action, Fantasy | [Studio Pierrot's original 220-episode Naruto](https://en.pierrot.jp/archive/2000/tv00_13.html). |
| `offline-preview-reviewed-tv / C10997` | Action, Fantasy | [Studio Pierrot's original 366-episode Bleach](https://en.pierrot.jp/archive/2000/tv00_20.html), not Thousand-Year Blood War. |
| `offline-preview-reviewed-tv / C12663` | Action, Sci-Fi | [Sunrise's 26-episode Cowboy Bebop work record](https://www.sunrise-world.net/titles/titles.php?id=41) and [the studio's genre and broadcast history](https://www.sunrise-world.net/titles/pickup_041.php), not the shorter TV Tokyo scope or a film. |
| `offline-preview-reviewed-tv / C8806` | Action, Fantasy | [Toei's original 46-episode Sailor Moon](https://lineup.toei-anim.co.jp/ja/tv/sailor_moon/) details magical transformation and battles; editorial labels, not copied text. |
| `offline-preview-reviewed-tv / C9249` | Action, Sci-Fi | [The official 26-episode 1995 Evangelion work](https://www.evangelion.jp/news/neongenesis_tv/) and [the licensed TV edition's labels](https://www.netflix.com/title/81033445/), not a Rebuild film or a regional availability assertion. |
| `offline-preview-classic-batch / naruto-shippuden` | Action, Fantasy | [Studio Pierrot's distinct 500-episode Naruto Shippuden](https://en.pierrot.jp/archive/2005/tv00_23.html). |
| `offline-preview-classic-batch / code-geass-r2` | Sci-Fi | [Original R2 TV episode guide](https://geass.jp/r2/story_02.html) and [the producer's distinct 25-episode scope](https://geass.jp/news/archives/2129); the machines are evidenced directly for R2. |
| `offline-preview-classic-batch / yu-yu-hakusho-1992` | Action, Fantasy | [Studio Pierrot's original 112-episode Yu Yu Hakusho](https://en.pierrot.jp/archive/1990/tv90_08.html). |
| `offline-preview-classic-batch / hikaru-no-go-2001` | Drama, Sports | [Studio Pierrot's original 75-episode Hikaru no Go](https://en.pierrot.jp/archive/2000/tv00_07.html). |

The local-preview CLI adds only the listed genre arrays before importing the four
already reviewed seed snapshots. It does not update a retained rehearsal, add
a provider, modify canonical IDs or change the shared source fixtures. The
first-season reviews do not carry to related entries.

In a fresh preview, open **Catalog filters** and try **Comedy** or **Sci-Fi**.
Combining **Fantasy** with the reviewed style **Leveling outside a game** finds
the original Solo Leveling, separately [reviewed Solo Leveling Season 2](../private-beta-offline-cohort/GENRES.md),
and DanMachi in the fresh preview. None of these filters
proves availability; unreviewed titles are excluded without a negative label.

Run the restricted API regression with PostgreSQL 17 tools available:

```sh
LOCAL_PREVIEW_INTEGRATION=1 go test -race -count=1 ./cmd/local-preview -run TestFreshPreviewReviewedGenres
```

For the browser rehearsal, install the pinned web dependencies and Playwright's
Chromium, start a fresh `go run ./cmd/local-preview`, and from the repository root
run `node web/acceptance/preview-genres.mjs`. The two optional arguments are the
loopback dashboard and API ports.
