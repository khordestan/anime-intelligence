# Twelve original TV Tokyo broadcast days

The fresh local preview adds date-only evidence for the last three numbered
episodes of each television record below. These are historical observations
from the named broadcaster, not current streaming availability, a release
track (including SUB or DUB), launch timestamps or schedules.

| Exact catalog record | Episode numbers in this catalog | TV Tokyo civil broadcast days |
| --- | --- | --- |
| Naruto (2002), original | 218, 219, 220 | [January 25, February 1 and February 8, 2007](https://www.tv-tokyo.co.jp/contents/naruto2002/trailer.html) |
| Naruto Shippuden (2007) | 498, 499, 500 | [March 9, 16 and 23, 2017](https://www.tv-tokyo.co.jp/anime/naruto/sp/episodes/episodes41/index.html) |
| Bleach (2004), original | 364, 365, 366 | [March 13](https://www.tv-tokyo.co.jp/broad_tvtokyo/program/detail/201203/10155_201203131800.html), [20](https://www.tv-tokyo.co.jp/broad_tvtokyo/program/detail/201203/10155_201203201800.html) and [27, 2012](https://www.tv-tokyo.co.jp/broad_tvtokyo/program/detail/201203/10155_201203271800.html) |
| Bleach: Thousand-Year Blood War (2022), complete continuation | 48, 49, 50 | [September 12](https://www.tv-tokyo.co.jp/broad_tvtokyo/program/detail/202609/27169_202609122300.html), [October 20](https://www.tv-tokyo.co.jp/broad_tvtokyo/program/detail/202610/27169_202610192400.html) and [October 27, 2026](https://www.tv-tokyo.co.jp/broad_tvtokyo/program/detail/202610/27169_202610262400.html) |

TV Tokyo continued Naruto's series-wide numbering from 220: the
[broadcaster's first Shippuden week](https://www.tv-tokyo.co.jp/anime/naruto/history/history03.html)
begins at 221, its archive ends at 720, and
[the producer counts 500 Shippuden episodes separately](https://pierrot.jp/archive/2005/tv00_23.html).
The licensed [episode 500 listing](https://www.crunchyroll.com/watch/GRE584Q36/hidden-leaf-story-the-perfect-day-for-a-wedding-part-7-the-message)
corroborates the local number for the same finale. Only the broadcaster
supplies the Japanese broadcast dates. The later BS rerun is excluded.

For Bleach's continuation, the [publisher's final disc covers 41–50](https://bleach-anime.com/bddvd/4th.html)
within the complete 50-episode record, not the original 366 episodes.
TV Tokyo's archive explicitly prints October 19 and 26 at `24:00` for
episodes 49 and 50; the local calendar days are October 20 and 27.
[Aniplex’s revised notice](https://www.aniplex.co.jp/lineup/bleach-anime/news/detail/?id=71195)
corroborates those specific terrestrial slots. This is a manual decision
for these two references, not a rule for every page with midnight notation.
The later BS slot, screening, streaming times and replaced plans are omitted.

Completed-run status applies to these exact installments only. Studio Pierrot
independently lists the entire [original Naruto run](https://pierrot.jp/archive/2000/tv00_13.html),
[Shippuden run](https://pierrot.jp/archive/2005/tv00_23.html) and
[original Bleach run](https://pierrot.jp/archive/2000/tv00_20.html), including
each regular total and original final day. The continuation already had
finished status. That evidence does not establish a finale for another
season whose total is unknown.

The seed requires the existing exact source keys and totals. Title identities,
relationships, tracker progress and retained rehearsals are not changed. No
network provider is activated.
No schedule revisions, release events, jobs or notifications are generated.
The evidence panel shows the date only when no track is selected.

With a fresh `go run ./cmd/local-preview` running and the pinned web
dependencies and Playwright installed, run:

```sh
node web/acceptance/preview-finales.mjs
```

Optional positional arguments are dashboard and API loopback ports. A
disposable PostgreSQL 17 regression checks all twelve exact facts and zero
release side effects at the HTTP route. The deterministic questions and direct
topic return only the dated finale. Black Clover Season 2 has reviewed past
episode days but no known total; the same topic returns unknown.
