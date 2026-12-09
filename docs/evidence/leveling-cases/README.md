# Leveling mechanics in the fresh local preview

The signed-out catalog analyst can distinguish an observed leveling mechanic from a game setting alone. These are manual, non-spoiler judgments about exact TV installments. Each positive supports both the existing general leveling feature and one reviewed context. An unanswered context stays unknown.

| Exact installment | Reviewed evidence and limits |
| --- | --- |
| Infinite Dendrogram, original TV season | Players gain job levels and acquire skills inside the virtual game. The official premise identifies the game, the glossary connects levels to skills, and the episode 2 summary describes a player pursuing levels. The three disc ranges cover regular episodes 1–13. [Premise](https://dendro-anime.jp/), [glossary](https://dendro-anime.jp/special/words/), [episode 2](https://dendro-anime.jp/story/ep02/), [disc scope](https://dendro-anime.jp/product/blu-ray/). |
| Is It Wrong to Try to Pick Up Girls in a Dungeon?, original TV season | Adventurers in Orario have a status conferred by a deity. An increase in level changes their capabilities in the story world. The season glossary defines the mechanic and the episode guide confirms it occurs. Reuses the existing dungeon-setting record and its canonical identity. [Original premise](https://danmachi.com/danmachi/story/introduction.html), [status glossary](https://danmachi.com/danmachi/special/index.html), [season-one episode guide (plot details)](https://danmachi.com/danmachi/story/episode9.html). |
| Log Horizon, season 1 | The licensed season and opening-episode descriptions establish that players find themselves inside Elder Tale. The reviewed descriptions establish neither a level increase nor its context. All three keys remain unjudged. [Season listing](https://www.primevideo.com/detail/0TRC777N87BR5006EF21TNHM3J). |
| Shangri-La Frontier, seasons 1 and 2 | Existing season-one evidence supports in-game leveling. The regression checks the sequel separately and expects no positive leveling review there. [First-season review](../progression/PREVIEW.md), [continuation scope](../preview-progression-continuations/README.md). |

## Reproduce

Start a fresh disposable rehearsal from the repository root with `go run ./cmd/local-preview`. With the dashboard running, install the locked web dependencies and Playwright Chromium, then run:

```sh
(cd web && npm ci && npx playwright install chromium)
node web/acceptance/preview-leveling.mjs
```

Optional positional arguments are the dashboard and API loopback ports, respectively. Set `PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH` to use an installed Chromium. The runner resolves each exact external mapping and season, checks four deterministic English/Persian questions per installment, and reads both context answers in the built dashboard after a Persian question. The displayed labels are English. It uses no account or model service. Earlier retained rehearsals keep their existing data. These five selected installments are an entry-point regression, not an estimate of recommendation quality.
