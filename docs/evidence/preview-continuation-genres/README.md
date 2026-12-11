# Positive genre evidence on thirteen existing TV editions

Reviewed December 11, 2026. These are editorial genre labels based on
the anime producers' own anime-edition material. They are not publisher
taxonomies unless explicitly noted, exhaustive classifications or
availability claims. We used bounded observations from written premises;
no story prose or images are stored. No network source is configured.

| Exact existing TV edition | Reviewed labels | Edition-level evidence |
| --- | --- | --- |
| Mob Psycho 100 II (2019, 13) | Supernatural | The [second-season opening episode](https://mobpsycho100.com/2nd/story/01.html) is about a spirit investigation and psychic exorcism. |
| Mob Psycho 100 III (2022, 12) | Supernatural | The [third-season second episode](https://mobpsycho100.com/story/post-2/) centers a supernatural creature case. |
| Sailor Moon R (1993, 43) | Action, Fantasy | [Toei's exact TV entry](https://lineup.toei-anim.co.jp/en/tv/sailor_moon_r/) and [TV story](https://lineup.toei-anim.co.jp/ja/tv/sailor_moon_r/story/) describe a battle to protect a child and the powers surrounding the Silver Crystal. |
| Sailor Moon S (1994, 38) | Action, Fantasy | The [38-episode TV entry](https://lineup.toei-anim.co.jp/en/tv/sailor_moon_s/) and [TV story](https://lineup.toei-anim.co.jp/ja/tv/sailor_moon_s/story/) show magical transformations and a monster attack. |
| Sailor Moon SuperS (1995, 39) | Action, Fantasy | The [39-episode TV entry](https://lineup.toei-anim.co.jp/en/tv/sailor_moon_ss/) and [TV story](https://lineup.toei-anim.co.jp/ja/tv/sailor_moon_ss/story/) link the guardians' battles to magical abilities gained through Pegasus. |
| Sailor Moon Sailor Stars (1996, 34) | Action, Fantasy | The [34-episode TV entry](https://lineup.toei-anim.co.jp/en/tv/sailor_stars/) and [Toei's season synopsis](https://lineup.toei-anim.co.jp/ja/tv/sailor_stars/episode/) describe magical transformations and battles involving several teams of guardians. |
| Fire Force (2019, 24) | Action, Fantasy | The [first-season introduction](https://fireforce-anime.jp/season1/introduction/) centers firefighters battling supernatural creatures whose powers come from fire. |
| Fire Force Season 2 (2020, 24) | Action, Fantasy | The [second-season introduction](https://fireforce-anime.jp/season2/introduction/) centers the ongoing battle around bearers of a supernatural flame. |
| Fire Force Season 3 (2025, 25) | Action, Fantasy | The [third-season production page](https://fireforce-anime.jp/) describes its battles and explicitly calls the work dark fantasy. This review records only the broader genre, not a curated style. |
| Dr. Stone (2019, 24) | Sci-Fi | The [first-season opening](https://dr-stone.jp/story/1st/01/) sets scientific reconstruction millennia after a speculative global event. |
| Dr. Stone: Stone Wars (2021, 11) | Sci-Fi | The [second-season opening](https://dr-stone.jp/story/2nd/01/) grounds the conflict in communications technology in that speculative post-petrification world. |
| Dr. Stone: New World (2023, 22) | Adventure, Sci-Fi | The [third-season opening](https://dr-stone.jp/story/3rd/01/) centers an exploratory voyage, mapping and engineering in that future world. This evidence does not classify the separately numbered TV special. |
| Dr. Stone: Science Future (2025, 37) | Sci-Fi | The [fourth-season opening](https://dr-stone.jp/story/4th/01/) centers a planned lunar mission and fictional petrification technology. |

These observations apply only to exact provider keys and expected edition
metadata. No label transfers to a film, the Ryusui special, an announced
Terraforming entry or another adaptation. Genres remain separate from
non-spoiler style, watch history, release counts and track availability.
No review proves that an unlisted genre does not apply.

Fresh previews already have the labels. The ordinary retained refresh
still accepts either complete Fire Force or Dr. Stone pack as-is and does
not add genres to an existing pack. The separate opt-in
`-add-reviewed-tv-genres` can apply these labels to a compatible retained
synthetic preview with the complete classic TV, Fire Force and Dr. Stone
packs already installed. Start the updated CLI with that flag and the same
`-rehearsal-state` path. It adds only genre arrays to the exact earlier
editions, refuses conflicts including a late mismatched pack, and is a
no-op on already-reviewed packs. It does not re-import snapshots, change
observation timestamps or modify title identity, progress, notes, ratings,
follows, dates or alert work. It does not repair other or partially
installed packs.

Reproduce tests with disposable PostgreSQL 17 tools:

```sh
LOCAL_PREVIEW_INTEGRATION=1 go test -race -count=1 -v \
  -run 'TestFreshPreviewReviewedGenres|TestReviewedCatalogRefresh(RetainedTVGenres|IsAtomic)|TestFreshPreviewCatalogCoverageAudit' \
  ./cmd/local-preview
```
