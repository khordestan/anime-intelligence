# Personal Match: where progression operates

Freeze [nine exact public editions](judgments.json) and the two fictional
taste briefs before requesting any scores: prefer **in-game progression**
or prefer **leveling outside a game**. Each synthetic account saves only one
declared preference. It has no ratings, history or prior feedback. Only
existing reviewed features, not these judgments, are available to the
recommendation endpoint. The fixture records exact provider keys/IDs,
edition, year, format and review reference. It's a small editorial check,
not a representative or human-viewer evaluation.

| Edition | Judgment | Reason bounded to the cited evidence |
| --- | --- | --- |
| BOFURI, original season | In-game | The [licensed season introduction](https://www.disneyplus.com/browse/entity-c4ae49ae-5f29-45b1-b886-2440457a3897) describes allocating the player character's defense points in a VR game. |
| Shangri-La Frontier, original season | In-game | A [licensed season-one episode guide](https://www.crunchyroll.com/watch/GK9U3MQGE/a-trash-game-realignment-of-elevated-tastes) describes an in-game item changing experience gain and how many stat points a level grants. |
| Sword Art Online the Movie: Ordinal Scale | In-game | The [director interview](https://sao-movie.net/special/interview/ito/) explains the augmented game in physical surroundings, and the [production glossary](https://sao-movie.net/sp/story/ordinal-scale.html) explains how players raise a game rank that determines in-game stats and strength. Physical location doesn't make it outside-game progression. |
| Solo Leveling, original season | Outside-game | The [licensed episode recap](https://www.crunchyroll.com/news/features/2024/1/23/solo-leveling-episode-3-recap) describes quest rewards and stat allocation affecting the hunter, not a game avatar. |
| The Rising of the Shield Hero, original season | Outside-game | The [licensed episode guide](https://www.crunchyroll.com/watch/G6XJGJ0PR/in-the-midst-of-turmoil) documents the level cap and class-upgrade effort; this happens in the otherworld to which the [original premiere](https://www.crunchyroll.com/watch/GRKE2J1GR/the-shield-hero) says the character is summoned. |
| DanMachi, original season | Outside-game | The [publisher's season-one episode 9](https://danmachi.com/danmachi/story/episode9.html) describes an adventurer's earned rank increase in Orario. |
| Sword Art Online, original TV run | Unjudged | The [reviewed episode synopsis](https://www.crunchyroll.com/de/watch/G619Q9XEY/red-nosed-reindeer) refers to an already-high level. A static level alone isn't a reviewed gain. |
| Progressive: Aria of a Starless Night | Unjudged | The [official film story](https://sao-p.net/aria/story-character/story/) establishes a game setting. Do not copy the separate film's rank system. |
| Alicization - War of Underworld | Unjudged | The [official introduction](https://sao-alicization.net/intro/) discusses an AI-world conflict and online participants. Do not infer the same progression rules as a different entry. |

The opposite class is a near miss for each brief, not a global negative
about the title. Unjudged and off-cohort titles are counted separately
when they appear. A missing relevant title still counts in the reviewed
denominator.

| Personal Match taste brief | Previous first five | Current first five | Previous → current in the wider request |
| --- | ---: | ---: | ---: |
| In-game progression | 2/3 relevant, 3 unjudged | 2/3 relevant, 3 unjudged | 2/3 → 3/3 |
| Leveling outside a game | 3/3 relevant, 2 unjudged | 3/3 relevant, 2 unjudged | 3/3 → 3/3 |

Ordinal Scale was missing from the wider in-game results before the fresh
preview got two explicit, publicly cited observations for this exact movie:
general leveling and in-game progression. It's now returned in the wider
request but not the first five. This is coverage repair, not proof of
better top-five results. The movie's rank and strength changes come from the augmented game rules.
No facts inherit across TV episodes, alternate films or other parts. The
metadata-only retained refresh does not add styles to older previews.
No clips, story text, distribution/availability claims or release rows
were imported.

Run under restricted PostgreSQL 17 with only disposable verified accounts:

```sh
LOCAL_PREVIEW_INTEGRATION=1 go test -race -v -count=1 ./cmd/local-preview \
  -run '^TestFreshPreviewPersonalMatchLevelingContext$'
```

With a fresh local preview running, the signed-out real browser check in
`web/acceptance/preview-leveling.mjs` also verifies public filter membership,
exact style citations, and a bilingual analyst answer with the unreviewed
opposite context kept unknown. This doesn't use a model or live provider.
