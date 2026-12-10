# Three separate Frieren television seasons

The fresh local preview keeps the seasons as separate tracker titles with
direct prequel links. These are non-spoiler factual observations, not current
streaming or translation availability or a live source.

| Exact work | First television year | Episode total | Primary evidence |
| --- | ---: | ---: | --- |
| Frieren: Beyond Journey's End | 2023 | 28 | The [production site identifies the first television date](https://frieren-anime.jp/news/6080/) and [28 first-season episodes](https://frieren-anime.jp/news/4514/). |
| Frieren: Beyond Journey's End Season 2 | 2026 | 10 | The publisher's three volumes cover [29–32](https://frieren-anime.jp/bddvd/2nd/s2vol1/), [33–35](https://frieren-anime.jp/bddvd/2nd/s2vol2/), and [36–38](https://frieren-anime.jp/bddvd/2nd/s2vol3/); the studio separately confirms [38 is the final second-season episode](https://frieren-anime.jp/news/5419/). |
| Frieren: Beyond Journey's End Season 3 | Announced for 2027 | Unknown | The [producer announced October 2027](https://frieren-anime.jp/news/5417/) for Japanese television. Fresh previews show the cited month-only plan in Details and unscoped upcoming evidence, not a calendar day, episode prediction or count. |

The date-only evidence includes the [first-season four-episode television
premiere](https://frieren-anime.jp/1st-anniv/) on September 29, 2023 and the
[episode 28 finale](https://frieren-anime.jp/story/ep28/) on March 22, 2024.
Earlier screenings and home-video dates are not treated as television broadcasts.

Season 2's historical Japanese dates are checked individually. The first
season has 28 episodes, so the second-season counters below use 1–10;
cumulative 29 does not correspond to a valid local episode 29.

| Season 2 episode | Producer episode | Japanese broadcast day |
| ---: | ---: | --- |
| 1 | [29](https://frieren-anime.jp/story/2nd/ep29/) | 2026-01-16 |
| 2 | [30](https://frieren-anime.jp/story/2nd/ep30/) | 2026-01-23 |
| 3 | [31](https://frieren-anime.jp/story/2nd/ep31/) | 2026-01-30 |
| 4 | [32](https://frieren-anime.jp/story/2nd/ep32/) | 2026-02-06 |
| 5 | [33](https://frieren-anime.jp/story/2nd/ep33/) | 2026-02-13 |
| 6 | [34](https://frieren-anime.jp/story/2nd/ep34/) | 2026-02-27 |
| 7 | [35](https://frieren-anime.jp/story/2nd/ep35/) | 2026-03-06 |
| 8 | [36](https://frieren-anime.jp/story/2nd/ep36/) | 2026-03-13 |
| 9 | [37](https://frieren-anime.jp/story/2nd/ep37/) | 2026-03-20 |
| 10 | [38](https://frieren-anime.jp/story/2nd/ep38/) | 2026-03-27 |

In particular, the archive does not place episode 6 on February 20.
No weekly cadence was used to fill the gap. These days are not timed
release events and do not qualify for SUB/DUB scope. No network provider,
schedule, announced-season event, delivery job or notice is enabled or added.
Existing retained rehearsals keep their current catalog and data.

Reproduce the exact dates, numbers, track filtering and isolated synthetic
progress using PostgreSQL 17 tools:

```sh
LOCAL_PREVIEW_INTEGRATION=1 go test -race -count=1 ./cmd/local-preview -run TestFreshPreviewFrierenScopesSeasonsAndBroadcasts
```

With a fresh `go run ./cmd/local-preview` running and the pinned
web dependencies and Playwright installed, run
`node web/acceptance/preview-frieren.mjs`.

See the [exact-edition beta genre review](../private-beta-offline-cohort/GENRES.md)
for the fresh preview’s independently reviewed genre labels.
