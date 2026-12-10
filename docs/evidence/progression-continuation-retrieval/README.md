# Season-local progression retrieval probe

The [eight-edition judgment list](judgments.json) was frozen on Dec 10, 2026
before running the verified-owner Discovery endpoint. It uses public
producer or licensee evidence, not rankings or viewer history. The intent
asks **where a documented leveling mechanic operates**. It does not
claim a series has no other mechanics, that a game-like interface is
always a game, or that game setting alone establishes leveling.

- For the **in-game** intent, reviewed positives are BOFURI Season 2,
  Shangri-La Frontier Season 2 and Infinite Dendrogram. For the **outside a
  game** intent, the positives are The Rising of the Shield Hero Season 2,
  Solo Leveling Season 2, and the original DanMachi. The three opposite
  positives are near misses for each intent, scoped to the documented
  mechanic rather than a negative label attached to an edition.
- **Log Horizon** stays unjudged for leveling: the reviewed licensed
  description establishes a game setting, not the mechanic. Announced
  **Shangri-La Frontier Season 3** also stays unjudged. Neither receives a
  label or inherits one in this test. Any returned off-cohort titles count
  as unjudged, not misses.
- Separate current publication review: BOFURI's [second-season episode
  guide](https://bofuri.jp/story/episode.html) explicitly ties skills and
  level gains to quests in the online game. The Shield Hero [second-season
  episode guide](https://shieldhero-anime.jp/2nd/) describes a level reset
  and an attempt to regain levels in a lived otherworld, not a game avatar
  or a trip out of a game session. Only those exact finished television
  installments receive the positive context and general leveling feature
  in fresh previews. Other parts, progress, ratings, release data and
  retained metadata-only upgrades stay untouched.

## Actual API results

| Intent | Base first five | Current first five | Base → current across pages |
| --- | ---: | ---: | ---: |
| In-game | 2/3 relevant | 2/3 relevant | 2/3 → 3/3 |
| Outside a game | 2/3 relevant | 3/3 relevant | 2/3 → 3/3 |

BOFURI Season 2 becomes eligible, but Infinite Dendrogram moves past the
first five. The in-game first page still has three unjudged results, so
improved catalog coverage does **not** improve its measured top-five
recall. The outside-game first page has two unjudged results. Neither
known near misses nor unjudged edition controls were returned by the
filtered path. No ranker, user profile, or evaluation judgment was
imported to force a result. The revised observations repair cases in the
probe itself; the comparison is not representative or a held-out
validation of the new observations.

With PostgreSQL 17 tools on PATH, run the signed-in, restricted-runtime
regression with only a synthetic preview account:

```sh
LOCAL_PREVIEW_INTEGRATION=1 go test -race -v -count=1 ./cmd/local-preview \
  -run '^TestFreshPreviewDiscoveryProgressionRetrieval$'
```

Open the normal local preview and run
`node web/acceptance/preview-leveling.mjs` to verify the exact opposite
filters, separately sourced labels and bounded analyst answers in the
dashboard. This work does not enable any data source or live alerts.
