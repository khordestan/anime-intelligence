# Catalog evidence tool

In catalog details, **Ask about catalog facts** selects evidence for a question about the displayed title. Open **Compare with another title** to search the catalog, select a second title and view the evidence side by side. It recognizes English terms and a limited set of Persian expressions related to format, release year or quarter, episode count, status, native title, genres, studios, demographics, reviewed staff credits, confirmed releases, upcoming schedules or direct prequel and sequel links, or sourced installment numbering. When the topic is outside this list, it shows the supported facts with an explicit fallback message.

`POST /api/v1/analysis/catalog` also accepts two distinct canonical IDs for side-by-side evidence. The request takes `question` and `animeIds`. Evidence uses resolved catalog fields and their reviewed field provenance when present. Blank evidence represents an unknown value. A known episode total of zero is returned as zero. Some starter catalog values have no external source. Long genre and studio lists are capped and marked truncated. When both titles have a known episode count or release year, the API includes a numeric difference for that field. The dashboard describes the difference beside the underlying facts. Unknown values never participate in a comparison. A title cataloged as a film without a recorded total leaves `values` empty and returns `episodeCountContext: film`; the dashboard explains why no count is shown. This is not a zero, runtime, or release claim, and the film cannot participate in a numeric episode-count comparison unless it has an actual recorded value.

The route reads public catalog data through the same repository used by catalog details. It exposes a fixed field list and omits prose, spoiler tags and all account records. The default engine uses deterministic word matching and does not contact a model provider.

The dashboard displays the release scope used for each answer. Changing the episode or track inputs leaves that label tied to the answer until the next request.

For recognized dub or subtitle release questions, choose the matching
**Release track** before asking for evidence. A blank or different track
leaves release evidence **Unknown**. A general historical date, another
track's timed evidence, or a season-level plan cannot substitute. Questions
that mention both tracks or negate a track do not choose a single track.
This does not change the controls, the model's allowed topic list, or
unqualified release questions and direct evidence topics. Track still does
not establish which language, territory or service is available.

For recognized release questions that name a specific numbered episode,
choose the matching **Episode number**. Text does not select it. A blank
or conflicting control, or a request for a numbered range or list, leaves
release evidence **Unknown** rather than substituting another episode or
a season-level plan. These checks accept common numeric English and
Persian phrasing, not every possible sentence. Direct evidence topics
and unnumbered release questions still use the chosen controls as before.

## Ask a supported catalog question in Persian

The default selector can match specific Persian questions without AI. For example, `این انیمه چند قسمت داره؟` selects episode count, `اسم اصلی این اثر چیه؟` selects native title, and `قسمت بعدی کی پخش می‌شه؟` selects upcoming schedules. An explicit confirmed-date question selects confirmed releases instead. The values and source labels are the same catalog evidence as in English; the dashboard is not translated and arbitrary questions are not supported. The native title is not language-tagged, so a request specifically for a Japanese title does not count as a recognized Persian topic. Streaming locations, age suitability, character spoilers and viewing-order advice are not inferred. Episode and track scope still comes from the controls, not numbers or track words typed in the question. For selected single-title release questions with one explicit episode number, the dashboard offers **Use episode N for release evidence**. It fills only an empty episode control when clicked. For a clear single-title release question about a dub or subtitles, **Use DUB for release evidence** or **Use SUB for release evidence** similarly fills only an empty track control. The suggestions never submit a question, change a selected value, infer the title or track language, or treat a date without a track as track-specific evidence.

`تا الان چند قسمت پخش شده؟` and `چند قسمت باقی مونده؟` ask for aggregates the catalog does not establish from partial release evidence. When those are the only requested topics, the deterministic response is marked unmatched and does not display the catalog total as a substitute. Explicit total questions such as `این انیمه چندتا قسمت داره؟` still show the sourced total when it is known. The default selector also recognizes bounded colloquial format, premiere-year, status and next-episode questions such as `قسمت بعدی کی میاد؟`; a recognized schedule question does not confirm availability.

The same deterministic distinction applies to common English questions such as "How many episodes have aired so far?" and "How many episodes are left?" A separate supported question in the same request can still select its own evidence. If only an unsupported count was requested with an episode or track selected, the response remains unmatched and shows only related release evidence within that exact scope. This is not a count of availability, and model-assisted selection has not changed.

A second [synthetic phrasing probe](../cmd/evaluate-catalog-selector/testdata/persian-phrasing-synthetic.json) matched 9 of 12 frozen judgments, including all five unsupported questions. The unmatched cases cover a Japanese-title request that the fixture originally treated as native title, a more formal start-year wording and an upcoming start-time phrasing. UI labels still render in English.

## Recorded final episode dates

Choose **Recorded final episode date** or ask an unqualified question such as
`When did the final episode air?` or `قسمت آخر کی پخش شد؟` about the selected
title. The deterministic answer shows one cited date only when a finished
TV, ONA, or OVA installment has a known positive total and the catalog
records a historical day for that exact last episode number. The most
recent dated episode is not a substitute. Missing or ambiguous evidence
shows **Unknown**. The result is a date, not a time, audio track, stream
availability claim, or statement about the whole franchise.

The direct topic is `finalEpisodeDate` and does not take a numbered-episode
or track scope. Use **Confirmed releases** and its scope controls for
those questions. The model-assisted topic list is unchanged.

## Evaluate topic selection offline

Run `go run ./cmd/evaluate-catalog-selector < suite.json` with a version 1 suite of cases. Each case supplies a synthetic or approved `id`, `question` and `expectedFields`. An empty expected list means abstain. Optional `modelFields` records a prior model selection for the same question. The report counts exact matches, abstentions and invalid model selections and calculates mean precision and recall. For cases with a model replay, `pairedOutcomes` counts exact matches by both selectors, either selector alone, and neither selector. Empty predictions match empty judgments. Unknown and duplicate model keys count as invalid and score zero. The command reports case IDs and scores without echoing questions or contacting a provider.

Run the synthetic smoke fixture with `go run ./cmd/evaluate-catalog-selector < cmd/evaluate-catalog-selector/testdata/synthetic.json`.

A separate [13-question named-title probe](../cmd/evaluate-catalog-selector/testdata/publisher-release-intents.json), written before this selector change, covers requested future dates, recorded historical dates, title years and totals, and unsupported availability, count and spoiler questions. It uses no question logs. Correct topic matches increased from 8/13 to 13/13, and all four existing bundled replay fixtures returned the same reports. This targeted probe is not a representative accuracy estimate and invokes no model.

The restricted PostgreSQL API regression uses the independently reviewed [Dorohedoro](evidence/preview-dorohedoro/README.md) and [classic TV](evidence/preview-tv/README.md) fixtures. English and Persian questions about the announced third season now ask for schedule evidence, not the catalog year; no date is returned without a schedule. An episode-only question about Season 2 episode 6 returns just the cited publisher day. A DUB-scoped question about episode 11 does not return the untracked calendar day or imply availability. The catalog total for original Naruto remains 220. The selected title and structured episode/track controls still define scope;
the question never retargets the request. Recognized English or Persian
season and part numbers and common number words can withhold an episode
total, release year or release evidence if the exact selected edition
doesn't match. A numbered split part or special cannot answer a
whole-season question just because it has the same season number. A
broadcast cour is not inferred from a recorded part or from a combined
season. Ambiguous season or part lists do not select one entry by guess.
Clear English or Persian movie and TV-special wording likewise withholds
counts, years and release evidence for a conflicting selected format. For
example, a Persian question about the Mugen Train film's release year does
not return the television arc's 2021; select the movie to see 2020. A TV
special cannot borrow a regular season's recorded historical episode date.
A question that names a different, directly linked prequel, sequel, or
alternate adaptation by its full catalog title also withholds those facts
when only the other edition is selected. A complete longer name takes
precedence over a shorter title inside it: asking about **Cyberpunk:
Edgerunners 2** while the original is open cannot return the original
2022 release year. Open the follow-up to see 2026. A question naming both works may
still see the facts of both when both are selected. This check is bounded
to distinct canonical titles already in the selected title's direct
relations; it does not search for unrecognized titles, aliases or remote
results, follow chains, or choose another title for the viewer.
The same guard protects genre labels and reviewed styles. If **Dr. Stone:
New World** is open, a question naming **Dr. Stone: Science Future** cannot
borrow New World's Adventure label. Select Science Future to see its scoped
Sci-Fi evidence. A Persian question about in-game progression in season two
doesn't reuse the first season's review or citation. With the exact later
edition selected, its own cited observation can be shown. An explicit
comparison of the two named Dr. Stone editions still shows their shared
reviewed genre. The deterministic and assisted field-selection paths both
enforce the same evidence guard; no external model is needed for the
deterministic behavior.

A mismatched named or numbered edition cannot borrow any of the selected
title's facts, including format, airing status, native title, staff or
installment numbering. With Kaiju No. 8 Season 2 open, asking whether
**Kaiju No. 8 Final Chapter** is a movie withholds the TV classification;
on the exact film the answer is Movie. A Persian question about the third
Dorohedoro season cannot reuse the second season's finished status. On the
exact third season, the answer is Announced. Media wording alone does not
hide the selected format or its direct links: “Is this a movie?” can still
identify the currently open TV entry as TV.

The dashboard asks for the exact edition. A direct evidence topic still
reports the selected edition without using question wording. Direct topics and unqualified
questions keep their existing behavior. This is a fixed-scope guard, not
title recognition, search, or an availability claim.

The [separate bilingual edition-scope regression](../cmd/local-preview/analysis_edition_scope_test.go)
starts a disposable restricted PostgreSQL preview and checks numbered TV
seasons, combined cours, separately numbered parts, a TV special and an
unnumbered announcement. With Season 1 open, asking `فصل سوم چند قسمته؟`
does not return Season 1's total; on the selected Fire Force Season 3 it
returns 25. An explicit cour also cannot borrow a whole-edition episode
date. An explicit aggregate such as `both parts` or `هر دو بخش` withholds
single-edition evidence rather than guessing a combined result. For Sword
Art Online, the exact Season 3 Parts 1 and 2 still report 24 and 23
respectively; neither is a fourth season or an answer for both parts.
This targeted regression does not measure representative quality.

A separate [12-question track-count probe](../cmd/evaluate-catalog-selector/testdata/track-episode-totals.json)
distinguishes a selected season's known catalog total from how many episodes
have a dub, subtitle or RAW release. The deterministic selector abstains on
those track-specific counts and never offers the selected edition’s total
as fallback evidence for them. A separate supported genre question may still
be answered. A date for a single episode remains a release-evidence question;
the selected episode and track controls still define scope. The small
handwritten English/Persian probe improved from 3/12 to 12/12 exact topic
matches, not a representative accuracy result. This does not change model
selection, add availability data or contact a provider.

### Verify actual bilingual evidence, not just selected topics

The [frozen offline analyst judgments](evidence/private-beta-offline-cohort/analyst-judgments.json)
check the anonymous HTTP response from a fresh restricted PostgreSQL preview:
exact selected edition, supported count, primary day/month/style citations,
correct abstention and no timed evidence. The cases include Kaiju broadcast
days versus DUB and wrong season, Frieren schedule and wrong-season cases,
and opposite progression evidence for Solo Leveling and Shangri-La Frontier.
An unsupported track count must not display the season total; an unknown
answer to a supported question must not silently swap episodes or seasons.

```sh
LOCAL_PREVIEW_INTEGRATION=1 go test -race -count=1 -v ./cmd/local-preview \
  -run '^TestFreshPreviewPrivateBetaAnalystEvidence$'
```

At the review date, the frozen gate passed 11 of 16 cases against the base.
Five answers wrongly substituted a selected season's evidence for conflicting
or ambiguous season wording. The current gate checks 16 of 16, including
eight unknowns for supported fields and one unmatched track-count question.
The month-only plan is expected to leave upcoming evidence after its month
passes. This is a targeted sample with synthetic questions and public review
citations, not a representative score, a test of a live model, or a release
source approval.

## Model-assisted field selection

A PostgreSQL operator can set `ANALYST_OPENAI_MODEL` and `ANALYST_OPENAI_API_KEY` together to enable model-assisted topic selection with a model that supports Structured Outputs in the Responses API. Both values are unset by default. The model receives the submitted question, instructions and the allowed field names. The application sends no title IDs, catalog records, account identifiers or library data. The request uses `store: false`. The checkbox in catalog details is off by default and names the destination before submission. [OpenAI Structured Outputs](https://developers.openai.com/api/docs/guides/structured-outputs)

The assisted endpoint uses a verified session. It returns only evidence projected by the application from the selected titles and reports the model ID. Unknown and duplicate model-selected fields fail the request. The deterministic route remains available for supported topics and provider outages. Each process admits at most two simultaneous provider calls. Replicas sharing the same PostgreSQL database reserve one of twelve calls for the deployment and one of three calls for the owner in the same transaction, within fixed one-minute windows. A denied owner consumes no deployment allowance. Calls count once reserved, including provider errors. Provider requests time out after eight seconds.

Apply migration 000025 and refresh the restricted runtime grants before upgrade. Deployments retain one bounded counter per owner and one deployment counter, with no question content. Owner counters are included in account export and removed on account deletion. Retire prior versions with process-local limits before relying on shared limits.

When both returned evidence lists contain the same genre or studio label, the comparison includes that value in `sharedEvidence`. Matching ignores case and keeps the first title's spelling. The dashboard shows these shared values above the title evidence and its sources. A missing shared value may reflect unknown or truncated evidence.

Release evidence lists up to 20 of the latest confirmed observations at or before the response time, with attribution per episode and track. Upcoming schedules show up to 20 future predictions, soonest first. They are labelled unconfirmed. Both use the latest catalog revision per episode and track. An announced title can also have a cited premiere plan at year, month, or day precision. Details show the recorded plan separately from episodes; unscoped upcoming evidence shows it only until its recorded year, month, or day passes. It is not shown for a selected episode or track, never confirms release, and creates no episode or notification.

Continuity evidence includes up to 20 direct prequel or sequel links and their recorded source labels. A limited result can reflect the evidence cap or the catalog graph cap. Link direction describes the recorded relationship and does not suggest a viewing order.

Open **Narrow to release evidence** to choose an episode or a release track for the selected titles. The API accepts the optional `releaseScope` object with `episodeNumber`, `track`, or both. It applies the scope before limiting the evidence and uses only confirmed-release and upcoming-schedule topics. The assisted provider receives the question and allowed field names as usual. The application applies the episode and track selections locally.

Staff evidence shows up to 20 reviewed name and role pairs from the selected title's retained primary observation, with the source and observation time where recorded. A director or writer question selects the staff topic. The response displays stored roles and leaves missing credits unknown. Character credits use the separate spoiler disclosure in catalog details.

Installment evidence shows the primary source's season number and optional split-part number. A question about the season can show both the installment number and the separately sourced airing quarter. A missing season number leaves installment evidence unknown.

Choose an **Evidence topic** in the dashboard to retrieve those facts directly without writing a question. API clients can instead send one to four distinct `topics` in a deterministic request with `animeIds`. The release scope is available for the confirmed-release and upcoming-schedule topics. Model-assisted topic selection uses a question.

The OpenAPI contract describes the same typed evidence response on both analysis routes, including staff credits, installment numbering, episode timestamps and continuity links. [OpenAPI](../api/openapi.yaml)

Choose **Curated features** or ask about a title’s features to see up to 20 current, positive reviewed series observations. Each result shows its feature label, curator confidence and observation date. The application uses the same eligibility rules as Personal Match and Discovery. The tool reads catalog observations without reading library data or returning evidence prose. An observation can include a source link only when that exact current positive review was explicitly marked for publication. Older, private, withdrawn, spoiler-sensitive, or unmarked URLs are not shown.

For a narrow set of English and Persian progression questions, such as “Does this have in-game progression?” or `لول‌آپش خارج از بازیه یا داخل بازی؟`, the unscoped deterministic route asks about the specific reviewed feature keys. Each title lists the requested labels and any corresponding positive, spoiler-safe reviews; no positive review shown means **unknown**, not that the title lacks the feature. Outside-game, in-game and general leveling are separate keys, and evidence from another season is not copied. The exact keys are looked up before the generic twenty-feature display cap. Release-scoped, direct-topic and model-assisted requests do not use this question-specific filter. This does not support plot event questions or tell you where to watch.

A verified owner can ask **Monthly viewing history** about previous completed passes or the series ratings saved at archive time. This separate deterministic library tool covers the latest twelve UTC archive months and shows the rating sample size alongside the mean. It reads the owner’s aggregate archive data in the application and returns only the selected facts.

When the API loopback metrics listener is enabled, `anime_assisted_analysis_outcomes_total` counts local slot rejection, owner and deployment budget rejection, budget errors, provider errors and returned provider responses. A returned response still goes through server topic validation. The fixed labels contain no questions, account identifiers or model names.

For suites with recorded model results, compare the model summary with `pairedDeterministic`, which uses the same judgments. Both summaries distinguish correct abstention on unsupported questions from abstention on supported questions. Invalid model output remains separately counted.

Selector evaluation cases can include the same `releaseScope` object as the catalog analyst request. For these cases the evaluator applies the runtime release-only field rules and the deterministic fallback to confirmed releases and upcoming schedules. Reviewed fields and replayed model fields are validated against that scope.

The offline report includes coverage for unscoped, episode-only, track-only, and episode-and-track judgments. Each scope reports supported and unsupported judgments, how many have a recorded model response, and how many recorded responses were invalid. Empty scope groups have zero counts. Use these counts to identify gaps in the paired comparison. The synthetic example exercises the report with fictional questions and scope settings.

An unscoped question about a title's premiere year selects the catalog year. Explicit confirmation questions and scoped release questions can also select recorded episode release evidence. The deterministic selector recognizes phrasing for anime format, original-language title, and season of the year. It uses context to distinguish a film mentioned in a studio question from a request for its format, and calendar confirmation questions from episode-count questions.

Confirmed release answers include up to 20 sourced calendar dates from the primary catalog observation, with the time and track shown as unknown. Episode-only filters apply to these dates. Questions scoped to a release track use only timed records for that track.

For a topic mismatch, the evaluator lists missing and unexpected topic identifiers by case ID. Invalid model selections stay flagged and their raw values are omitted. The report does not include question text or catalog values.

## Local model pilot and explicit recovery

If optional AI selection fails, **Retry without AI** sends the same question, titles and release scope to the deterministic catalog endpoint. The dashboard does not retry automatically or send the question to the model again. Editing the input or selected comparison discards the old retry. The resulting evidence identifies a retry made without AI.

A frozen synthetic pilot used 34 handmade English and Persian questions and the current application instructions and allowed-field schema. It generated selections locally with [Qwen2.5 0.5B Instruct GGUF Q4_K_M](https://huggingface.co/Qwen/Qwen2.5-0.5B-Instruct-GGUF/tree/9217f5db79a29953eb74d5343926648285ec7e67) (weights SHA-256 `74a4da8c9fdbcd15bd1f6d01d621410d31c6fc00986f5eb687824e7b93d7a9db`) and [llama.cpp b13075](https://github.com/ggml-org/llama.cpp/releases/tag/b13075), CPU only, one case at a time, temperature zero, seed 3 and a 128-token cap. The local chat adapter used the same field enum and strict JSON shape, not the OpenAI Responses service. No application accounts or real question logs were used.

| Frozen cases | Total | Exact deterministic | Exact local model | Invalid local model |
| --- | ---: | ---: | ---: | ---: |
| English, no release scope | 8 | 8 | 3 | 3 |
| Persian, no release scope | 8 | 2 | 0 | 7 |
| Episode only | 6 | 3 | 2 | 3 |
| Track only | 6 | 3 | 2 | 4 |
| Episode and track | 6 | 3 | 2 | 4 |
| All | 34 | 19 | 9 | 21 |

There were nine cases that both selectors matched, ten matched only by deterministic selection, and none matched only by the local model. Invalid local responses included duplicate field keys and token-limit or unparsable results, represented by an invalid marker instead of retaining arbitrary model text. The deterministic selector's documented scoped fallback returns release topics when it does not recognize a scoped question; the pilot judges unrelated questions as abstentions, so that design counts against the deterministic exact score. This is a local synthetic pilot, not representative quality evidence, production OpenAI performance or new Persian support. It does not justify switching the default to this model.

The table records the baseline before Persian phrase support. Replaying the same frozen cases with the new matcher changes the eight unscoped Persian judgments from 2/8 to 7/8 (all other groups are unchanged). The one unmatched case asks specifically for a Japanese title, which the frozen judgment treated as the untagged native title. This small synthetic suite does not establish accuracy for general Persian questions.

A separate, [14-case episode-intent fixture](../cmd/evaluate-catalog-selector/testdata/persian-episode-intents-synthetic.json) changed from 5/14 to 14/14 exact deterministic matches after the aired-count distinction and colloquial additions. Correct abstentions on its five unsupported questions changed from 2/5 to 5/5. The existing frozen 34-case outcomes were unchanged. This tests the chosen synthetic distinctions, not general Persian performance, and does not invoke a model.

Replay the captured output without model weights, provider access or API credentials:

```sh
go run ./cmd/evaluate-catalog-selector < cmd/evaluate-catalog-selector/testdata/local-qwen25-05b-synthetic.json
```
