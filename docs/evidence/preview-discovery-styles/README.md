# Exact first and second season protagonist styles

This bounded editorial follow-up uses the existing **Overpowered protagonist**
taxonomy. The term describes exceptional power relative to the story world.
It does not mean invincibility, immunity to setbacks, access to magic, or
dominance in every part of the franchise.

| Exact preview work | Positive evidence | Public source |
| --- | --- | --- |
| One-Punch Man Season 2 (2019) | Saitama already has overwhelming strength in this separate season, not a feature copied from Season 1. | The [licensed Season 2 edition](https://www.viz.com/anime/tv-show/one-punch-man-video/video-unit/44) identifies the TV installment and explains that his strength is already exceptional. |
| Mashle: Magic and Muscles (2023 first season) | Mash begins in a world of magic without casting it himself, but his trained strength already lets him overcome magical challenges. Existing academy evidence stays. | The [original season's official character sheet](https://mashleanime.com/1st/character/) and [producer's original TV episode guide](https://www.aniplex.co.jp/lineup/mashle/story/) establish the strength and how it figures in the early academy trials. |
| Mob Psycho 100 (2016 original TV season) | Mob enters the story with exceptional psychic ability. The observation does not characterize later installments or claim that he has no ordinary struggles. | The [first-season producer's pre-premiere cast comments](https://mobpsycho100.com/1st/special/officialcomment01.html) describe his already strong psychic abilities; the [original television edition](https://mobpsycho100.com/1st/chara/mob.html) fixes the character and scope. |

The observations are published with these source links, not copied synopsis,
character-sheet prose, art or private data. The opt-in product source
activation, streaming rights and production catalog remain unchanged. The
existing **Little Witch Academia** and **Mob Psycho 100 II** entries do not
acquire the protagonist label by association. No timeline or notification
behavior is changed. Existing retained previews are not rewritten.

**Frieren stays a scope contrast.** The [first-season official story index](https://frieren-anime.jp/story/1st/)
and [licensee’s labyrinth episode](https://www.crunchyroll.com/watch/G50UZVG3W/conquering-the-labyrinth)
support one substantial dungeon arc. They do not establish that repeated
exploration is central to the work, as required by the narrower
**Dungeon exploration** taxonomy. The review does not add that style to
Frieren, change the filter, or infer a negative observation.

A restricted PostgreSQL/API regression checks exact edition mappings, source
links, account-scoped Discovery and combined public style/genre filters:

```sh
LOCAL_PREVIEW_INTEGRATION=1 go test -race -count=1 ./cmd/local-preview \
  -run '^TestFreshPreviewDiscoveryPublishedEvidenceGaps$'
```

The already-audited cohort can now retrieve four of its four protagonist
matches, versus one on the frozen pre-review baseline. This is an in-sample
repair, not independent validation or catalog-wide coverage. The separate
substantial-dungeon-arc probe remains three of four under the stricter filter.

For a browser check, start a fresh local preview with the pinned dashboard
dependencies and run `node web/acceptance/preview-genres.mjs` from the
repository root. That verifies the published style citations, the combined
Comedy/protagonist filter, and the unchanged strict dungeon filter.
