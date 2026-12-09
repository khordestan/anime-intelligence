# Reviewed feature observations

feature-import accepts an explicitly reviewed offline JSON snapshot and writes public CURATED/SERIES/NONE feature observations transactionally. It does not call a model, fetch evidence URLs or infer traits from provider tags. No production observations or personal taste histories are seeded.

Provision deployments/curator-role.sql as the migration administrator and set its password out of band. Then set CURATION_DATABASE_URL to that dedicated non-owner curator login and run:

```sh
go run ./cmd/feature-import -input=/path/to/reviewed-features.json
```

The API role and factual catalog worker have no observation-write grants. No HTTP curation endpoint is exposed. The command prints inserted/unchanged counts or a fixed error without input/connection details.

Version 1 snapshots require observedAt and 1–1000 records. Each record contains animeId, featureKey, value, confidence and reference. Values range 0–1; confidence ranges 0.0001–1. Both support at most four decimal places, matching PostgreSQL storage without silent rounding. The observation time must be nonfuture. Anime IDs must exist and feature keys must be active/non-spoiler-sensitive. Unknown fields, profile/user IDs, duplicate title/feature pairs and trailing JSON are rejected; inputs are capped at 1 MiB.

References must be credential/query/fragment-free HTTPS URLs. This syntax check does not prove public access, rights, factual support or absence of sensitive information in paths. The curator must verify those before import. Do not include source quotations, account details, private references, model guesses or ending spoilers. Reference-only evidence and CURATED classification attest an explicit editorial review, not automated verification.

All supported imports share the catalog advisory lock. Repeating the same title/feature/time/value/confidence/reference is a no-op. A conflicting value at the same time fails the entire batch. New observation timestamps append history; omitted records are not deleted. Older observations can be retained without replacing a newer eligible observation in ranking. Uncoordinated administrator SQL is outside the idempotency protocol.

Personal Match uses only qualifying referenced non-spoiler curated observations. A newer eligible review with value zero suppresses the feature in catalog evidence, Discovery and Personal Match without deleting prior observations. Use it when the previously active classification is no longer supported; retain a reference for the reviewed correction. A working import path does not establish broad feature coverage. Reviewed corpus creation, correction/retraction workflow, evidence auditing and spoiler-scoped annotations remain pending.

After precision validation, permitted floating-point representation noise is normalized to the database's four-decimal representation before comparison/insertion. Input records are copied rather than mutated; repeated identical snapshots retain replay identity.

The CLI rejects elevated/owner roles, inherited memberships and any private-table/column privileges using the same strict public-writer guard as the catalog worker. The curator role can SELECT public anime/taxonomy/observations and INSERT observations only. It cannot rewrite/delete observations, change taxonomy, enable sources or access accounts. Existing roles must be reviewed for extra grants; the provisioning script does not erase them. The low-level import library remains usable by trusted migration/test code, but the user-facing command requires the restricted role. SQL grants do not establish factual accuracy or replace editorial review.

To cite a review publicly in catalog details and deterministic analysis, set
`"publishReference": true` on that exact positive observation only after
reviewing the public source for the specific title/season and trait. The
default (including older imports) never exposes the underlying URL. The
opt-in requires a plain public-style HTTPS address without authentication,
query parameters, fragments, explicit ports, or local/internal names. Syntax
does not establish the rights to publish the link or the truth of the fact.
The server does not fetch it. Raw evidence text and references from newer
unmarked, withdrawn, or spoiler-sensitive observations are not returned.
A changed publication flag at the same timestamp is a conflict, not a way
to silently rewrite old evidence. To publish or remove a link, append a new
review. The existing guarded duplicate-style transfer only accepts its
original reference-only format; it refuses histories with this new marker
rather than changing citation privacy.

## Reviewed styles on catalog details

A title's catalog details show its current positive, reviewed, non-spoiler traits separately from provider genres and spoiler-tagged themes. No AI request or account sign-in is required. The section is omitted when no eligible evidence is available. The response is capped at 20 traits with an explicit truncation marker. The database selects the latest eligible observation before rejecting zero values, so a withdrawn trait cannot fall back to its earlier positive observation. Reviewer notes and raw evidence are not returned. A source link appears only for an explicitly published current observation; the linked publisher page can discuss the plot.

In **Catalog filters**, choose **Find reviewed styles** and apply a label. The public search matches the exact label, case-insensitively, and combines it with existing title, format and other filters. Suggestions include only labels with a current eligible positive observation in the catalog. Unknown, unsupported and withdrawn evidence does not match; the starter mode has no reviewed styles.

## Season-one progression sample

Both reviewed installments support the existing `power.leveling_system` feature. Its definition includes quests and similar mechanics. The distinction a viewer may care about is where the gains apply.

| Installment | Editorial interpretation | Official evidence |
| --- | --- | --- |
| Solo Leveling, season 1 | Missions appear to a hunter through a private interface. Their rewards increase his abilities on dungeon hunts in his world. | [Season-one protagonist profile](https://sololeveling-anime.net/1st/character/?chara=shun). The [query-free character page](https://sololeveling-anime.net/1st/character/) opens the same profile and supplies the import reference. |
| Shangri-La Frontier, season 1 | Rakuro takes on quests as Sunraku, his player character. The challenges belong to the game he chooses to play. | [Official anime introduction and character profiles](https://anime.shangrilafrontier.com/1st2nd/en/). Only the starting premise and the existence of in-game quests were used from this multi-season site. |

An expanded season-one sample separates structured progression from simply being powerful:

| Installment | What the reference supports | Official evidence |
| --- | --- | --- |
| BOFURI: I Don't Want to Get Hurt, so I'll Max Out My Defense. | In a virtual game, Maple builds her avatar around defense by allocating its stats. This supports broad and in-game progression. | [Season-one Episode 1](https://bofuri.jp/season1/story/episode.html) |
| The Rising of the Shield Hero | A student is summoned into another world. A companion reaches a level cap and can advance her class in that world. This supports broad and outside-game progression. | [Season-one Episodes 1 and 10](https://shieldhero-anime.jp/en/1st/) |
| One-Punch Man | Saitama's extraordinary strength is already established in the premise. That supports the overpowered-protagonist feature, not a leveling claim. The sample leaves leveling unjudged rather than asserting its absence. | [VIZ season-one edition](https://www.viz.com/anime/tv-show/one-punch-man-video/video-unit/43) |

The [five title descriptions](evidence/progression/catalog.json) are original editorial summaries. The [nine feature observations](evidence/progression/features.json) express presence and editorial confidence, not audience preference. They apply to the individual season-one IDs, not to entire franchises. Neither the name of a skill nor resemblance to a video game is enough to classify progression; the evidence must show what changes and where it applies.

The files are paired inputs for the disposable acceptance test, not production seeds. The test reuses the starter Solo Leveling ID and creates local IDs for the other exact installments. A separate [bounded local preview mapping](evidence/progression/PREVIEW.md) adds only these reviewed records to a new disposable or retained playground. Resolve installment identities and review existing values before reusing observations in any other catalog.

With the repository's disposable PostgreSQL administrator connection in `TEST_DATABASE_URL`, run:

```sh
go test -race -count=1 -v ./internal/platform/postgres -run '^TestReviewedSeasonOneProgression$'
```

The test reads the imported details and analyst responses through the dashboard's restricted PostgreSQL API role. Discovery's **Leveling outside a game** filter lists Solo Leveling and The Rising of the Shield Hero. **In-game progression** lists Shangri-La Frontier and BOFURI. **Leveling system** lists all four; **Overpowered protagonist** lists One-Punch Man on this sample. These labels require positive title-specific reviews. Unreviewed features remain unknown. This is a five-title acceptance case, not an independent reviewer study or proof of recommendation quality or catalog coverage.

## Three season-one protagonist premises

Exceptional strength and a setting that relies on magic do not imply a leveling system. These positive-only judgments use the opening premise and official character material, without relying on finales or personal ratings.

| First season | Selected observations | Official evidence |
| --- | --- | --- |
| Overlord | Overpowered protagonist, magic system, dark fantasy. The central character is an exceptionally powerful spellcaster in an explicitly dark fantasy setting. | [First-season introduction](https://overlord-anime.com/_season1/introduction.html) |
| The Eminence in Shadow | Overpowered protagonist, magic system, hidden identity, comedy-forward. Cid deliberately passes for ordinary in public while hiding his capabilities. The first-season premise itself uses that disconnect for comedy. | [First-season introduction and opening episodes](https://shadow-garden.jp/1st/story/) |
| Mashle: Magic and Muscles | Overpowered protagonist, magic system, hidden identity, comedy-forward. Here the secret is the inability to cast spells, not a powerful magic alter ego. The setting and conflicts still depend on magic; the protagonist instead uses exceptional physical strength. | [First-season premise](https://mashleanime.com/1st/) · [First-season protagonist profile](https://mashleanime.com/1st/character/) |

The [three-title catalog fixture](evidence/protagonist-premises/catalog.json) and [11 positive observations](evidence/protagonist-premises/features.json) are for an isolated rehearsal, not a bundled corpus, ranking study, live source or production import. Omitted labels are unjudged. The test imports the observations twice with the actual restricted curator role and verifies exact public details and style filter sets. Two independent synthetic owners then declare dark fantasy and comedy preferences; on this fixture, the former receives Overlord, while the latter receives The Eminence in Shadow and Mashle. No catalog result contains source reference URLs from the curated observations.

```sh
go test -race -count=1 -v ./internal/platform/postgres -run '^TestReviewedSeasonOneProtagonistPremises$'
```

## Magic academies and dungeon exploration

"Magic academy" means that a school for learning magic is a core setting. "Dungeon exploration" means the characters repeatedly venture into a dungeon or labyrinth as a core part of the story. A one-off maze does not establish dungeon exploration, and magic alone establishes neither label. These are reviewed styles, not provider genres, age ratings or predictions about what a viewer will like.

| Exact television installment | Positive observations | Publisher evidence |
| --- | --- | --- |
| Wistoria: Wand and Sword, season 1 | Magic academy and dungeon exploration. The protagonist studies at the academy and returns from recurring dungeon expeditions to earn credits. | [First-season introduction and character profiles](https://wistoria-anime-en.com/1st/) |
| Mashle: Magic and Muscles, season 1 | Magic academy. The school is central to the premise, not just the location of one trial. | [First-season introduction](https://mashleanime.com/1st/) |
| Little Witch Academia, 2017 television series | Magic academy. The first episode establishes Akko's enrollment at Luna Nova. The earlier film versions are different works. | [Television Episode 1](https://littlewitchacademia.jp/tv1st/story/01.html) · [Studio TV-series record](https://www.st-trigger.co.jp/works/tv-littlewitchacademia/) |
| Is It Wrong to Try to Pick Up Girls in a Dungeon?, season 1 | Dungeon exploration. Adventurers repeatedly enter Orario's underground labyrinth. | [Anime lineup, 13-episode entry](https://danmachi.com/anime/eng_index.php) · [Season-one distributor announcement](https://www.crunchyroll.com/news/latest/2015/4/3/crunchyroll-to-stream-is-it-wrong-to-try-and-pick-up-girls-in-a-dungeon) |
| Delicious in Dungeon, season 1 | Dungeon exploration. The original opening premise follows Laios and his party on a return expedition. | [Anime introduction](https://delicious-in-dungeon.com/en/) · [Studio 2024 TV-series entry](https://www.st-trigger.co.jp/works/) |

These are six original editorial classifications, not copied text or art. Unlisted labels are unjudged. The [five-title fixture](evidence/academy-dungeon/catalog.json) and [observations](evidence/academy-dungeon/features.json) are only for disposable acceptance. Migration 000076 adds the taxonomy keys, not observations; no production catalog or new source is enabled. Its rollback removes unused keys only; the database refuses deletion once evidence or preferences reference either key.

```sh
go test -race -count=1 -v ./internal/platform/postgres -run '^TestReviewedSeasonOneAcademyAndDungeon$'
```

The acceptance test checks exactly three catalog results per label, with only Wistoria in both on this sample, and the same exact styles on the signed-out detail responses. The initial empty results and idempotent restricted-curator reimport are also exercised. This sample does not establish representative coverage or recommendation quality.
