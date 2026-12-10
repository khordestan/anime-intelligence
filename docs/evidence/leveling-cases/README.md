# Leveling mechanics in the fresh local preview

The signed-out catalog analyst can distinguish an observed leveling mechanic from a game setting alone. These are manual, non-spoiler judgments about exact TV installments. Each positive supports both the existing general leveling feature and one reviewed context. An unanswered context stays unknown.

| Exact installment | Reviewed evidence and limits |
| --- | --- |
| Infinite Dendrogram, original TV season | Players gain job levels and acquire skills inside the virtual game. The official premise identifies the game, the glossary connects levels to skills, and the episode 2 summary describes a player pursuing levels. The three disc ranges cover regular episodes 1–13. [Premise](https://dendro-anime.jp/), [glossary](https://dendro-anime.jp/special/words/), [episode 2](https://dendro-anime.jp/story/ep02/), [disc scope](https://dendro-anime.jp/product/blu-ray/). |
| Is It Wrong to Try to Pick Up Girls in a Dungeon?, original TV season | Adventurers in Orario have a status conferred by a deity. An increase in level changes their capabilities in the story world. The season glossary defines the mechanic and the episode guide confirms it occurs. Reuses the existing dungeon-setting record and its canonical identity. [Original premise](https://danmachi.com/danmachi/story/introduction.html), [status glossary](https://danmachi.com/danmachi/special/index.html), [season-one episode guide (plot details)](https://danmachi.com/danmachi/story/episode9.html). |
| Log Horizon, season 1 | The licensed season and opening-episode descriptions establish that players find themselves inside Elder Tale. The reviewed descriptions establish neither a level increase nor its context. All three keys remain unjudged. [Season listing](https://www.primevideo.com/detail/0TRC777N87BR5006EF21TNHM3J). |
| Shangri-La Frontier, season 1 | Existing season-one evidence supports in-game leveling. [First-season review](../progression/PREVIEW.md). |
| Shangri-La Frontier, season 2 | The production's cumulative episode 30 (season 2 episode 5) explicitly describes expected experience and levels in the game. The mechanic matters even though the expected gain is held back in that scene. The licensed episode confirms the season and the in-game encounter, but its short synopsis does not independently describe the experience rule. [Official episode guide](https://anime.shangrilafrontier.com/1st2nd/story/ep30/), [licensed episode](https://www.crunchyroll.com/watch/GPWU8N12Q/the-impetus-of-hunger-the-persistence-of-thirst). |
| Solo Leveling, season 2 | In production episode 16 (season 2 episode 4), Jinwoo needs higher levels to clear a dungeon. This is his ability as a hunter in the story world, not a game avatar. [Aniplex season-two story guide](https://www.aniplex.co.jp/lineup/sololeveling-2/story/), [licensed season-two recap](https://www.crunchyroll.com/pl/news/guides/2025/4/15/solo-leveling-season-2-anime-recap). |
| BOFURI, season 2 | The [separate season-two guide](https://bofuri.jp/story/episode.html) ties deliberate leveling and new skills to quests inside the online game. |
| The Rising of the Shield Hero, season 2 | The [separate season-two guide](https://shieldhero-anime.jp/2nd/) describes a level reset and the characters' deliberate effort to regain levels in a lived otherworld. This isn't a game session. |
| Shangri-La Frontier, season 3 | The announced installment remains unjudged for leveling. Earlier season evidence is not copied. [Continuation scope](../preview-progression-continuations/README.md). |

## Reproduce

Start a fresh disposable rehearsal from the repository root with `go run ./cmd/local-preview`. With the dashboard running, install the locked web dependencies and Playwright Chromium, then run:

```sh
(cd web && npm ci && npx playwright install chromium)
node web/acceptance/preview-leveling.mjs
```

Optional positional arguments are the dashboard and API loopback ports, respectively. Set `PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH` to use an installed Chromium. The runner resolves each exact external mapping and season, checks four deterministic English/Persian questions per installment, and reads both context answers in the built dashboard after a Persian question. The displayed labels are English. It uses no account or model service. Earlier retained rehearsals keep their existing data.

The restricted PostgreSQL regression supplies two synthetic preferences, one per
context. For each, the relevant title is the matching season-two installment,
not its already-tracked original. The other sequel is a judged near miss for
that intent; the announced Shangri-La Frontier season remains unjudged and does
not inherit an earlier review. This checks exact retrieval and style filters on
a selected cohort, not broad ranking quality or user satisfaction.

The [real Discovery progression probe](../progression-continuation-retrieval/README.md)
separates first-page retrieval from whole-result eligibility.
