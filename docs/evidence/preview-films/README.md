# Studio Ghibli films in the local preview

This manually reviewed film cohort retains the original Japanese theatrical
identity rather than packaging, rerelease or streaming dates. The studio's
individual work pages verify Japanese titles and original release years.
[GKIDS's official filmography](https://gkids.com/studio-ghibli/filmography/)
corroborates the English display names, including the shorter licensed
name `Ponyo`. No source archive, synopsis, images, cast, bonus content or
territory availability is copied.

| Exact original film | Japanese release year | Official work record |
| --- | ---: | --- |
| Castle in the Sky | 1986 | [天空の城ラピュタ](https://www.ghibli.jp/works/laputa/) |
| My Neighbor Totoro | 1988 | [となりのトトロ](https://www.ghibli.jp/works/totoro/) |
| Kiki's Delivery Service | 1989 | [魔女の宅急便](https://www.ghibli.jp/works/majo/) |
| Princess Mononoke | 1997 | [もののけ姫](https://www.ghibli.jp/works/mononoke/) |
| Spirited Away | 2001 | [千と千尋の神隠し](https://www.ghibli.jp/works/chihiro/) |
| Howl's Moving Castle | 2004 | [ハウルの動く城](https://www.ghibli.jp/works/howl/) |
| Ponyo | 2008 | [崖の上のポニョ](https://www.ghibli.jp/works/ponyo/) |
| The Wind Rises | 2013 | [風立ちぬ](https://www.ghibli.jp/works/kazetachinu/) |
| The Tale of the Princess Kaguya | 2013 | [かぐや姫の物語](https://www.ghibli.jp/works/kaguyahime/) |
| The Boy and the Heron | 2023 | [君たちはどう生きるか](https://www.ghibli.jp/works/kimitachi/) |

Only three exact films have a positive initial genre review:
[Spirited Away](https://gkids.com/films/spirited-away/) explicitly combines
fantasy and adventure; [Ponyo](https://gkids.com/films/ponyo/) is described as
an adventure built around fairy-tale transformations; the witchcraft premise
of [Kiki's Delivery Service](https://gkids.com/films/kikis-delivery-service/)
supports Fantasy. Other films and categories remain unreviewed, not negative.
The producer's English `Ponyo on the Cliff by the Sea` is an alias for the
same item. The 2026 IMAX Kiki rerelease does not change the original 1989
catalog year.

Open **Catalog filters** in a fresh preview and select **Movie** with
**Source studio** set to **Studio Ghibli**. Add the **Fantasy** genre to
restrict this cohort to the three reviewed films. English and Japanese title
search reach the same stable identity. Movie records do not invent television
episode counts, times, tracks or relationships. They can still be marked
completed by a verified synthetic account. No release events, jobs or alerts
are created. Older retained rehearsals only receive the cohort when explicitly
started with `-add-reviewed-films` and their existing `-rehearsal-state` path.
A retry against the intact exact cohort does not rewrite it.

```sh
LOCAL_PREVIEW_INTEGRATION=1 go test -race -count=1 ./cmd/local-preview -run 'TestReviewedFilm|TestFreshPreviewReviewedFilm'
```

With the pinned web dependencies and Playwright Chromium installed and a
fresh loopback preview running, use `node web/acceptance/preview-films.mjs`.
The two optional arguments are the loopback dashboard and API ports.
