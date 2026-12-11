# Frozen offline acceptance cohort

This deliberately narrow, predeclared ten-edition check is the first
reproducible **offline** gate for the [private beta decision][readiness].
It reuses the already-reviewed factual links from the source notes, not
a fresh provider export or an independent estimate of catalog accuracy.
The manifest does not authorize an account, provider, or capability. Use
only on a freshly seeded disposable preview, never against a real account
or retained database.

| Cases | What the exact catalog records must show | Not established |
| --- | --- | --- |
| [Dorohedoro][doro] original, second and third installments | Separate 12- and 11-episode editions; the online sequel has 11 attributed historical days, including the first three on one day. The third is announced without a year, format, episode total or plan. | Earliest global timestamps, real-time source, track or region availability. |
| [86 Eighty-Six and Kaiju No. 8 S2][numbering] | One 23-episode run over two cours versus a separate 11-episode season with a prequel link and 11 attributed Japanese broadcast days. | Any timed or track-specific release; episode days for 86. |
| [Frieren S2 and S3][frieren] | The second season has 10 episode-local historical broadcast days; the third retains a month-only plan and unknown total. No fabricated February 20 date or exact premiere day. | Live availability or episode-one confirmation for the third season. |
| [Solo Leveling S2 and Shangri-La Frontier S2/S3][continuations] | Separate 13- and 25-episode editions and [opposite reviewed leveling mechanisms][style]. Two historical broadcast days on Shangri-La S2. Its announced third season keeps a day-precision plan but no total, dated episode, or inherited leveling label. | Other genre/style labels or representative discovery/model performance. |

The gate checks published exact UUIDs, identity, known versus unknown
episode totals, selected continuity edges, date-row counts and sampled
local-episode dates, plan precision and the named style contrast.
Historical observations keep public references. Unreviewed claims are
not guessed. No episode schedule, timed confirmations, source fetches,
or notification/delivery work may result from seeding and reading this
cohort.

```sh
LOCAL_PREVIEW_INTEGRATION=1 go test -race -v -count=1 ./cmd/local-preview \
  -run '^TestFreshPreviewPrivateBetaOfflineCohort$'
```

To check a running disposable PostgreSQL preview without reseeding or
opening its files, run the embedded reference against its numeric loopback
API in a separate terminal:

```sh
go run ./cmd/local-preview -audit-reviewed-cohort -api-port=8080
```

This separate mode makes at most fourteen anonymous read requests (readiness,
ten exact detail records, and three genre/style filters). It accepts only the
API port and does not start a preview, use a proxy, follow redirects, or access
any private routes. It prints a JSON receipt with the exact reference SHA-256 only after all
checks pass; an unavailable record, wrong episode scope, changed evidence or different filter
result exits non-zero without a partial receipt. Use a quiet disposable preview:
these reads do not share a database snapshot. The receipt concerns only the
public frozen cohort. It does not inspect delivery tables; the integration
test above independently checks those disposable tables for side effects.

The expected result is 10 exact editions, seven known totals and three
unknown, 34 historical day rows, two plans, genres on the [seven finished editions](GENRES.md), and zero timed confirmations
or delivery work. The test compares the checked-in reference to the
anonymous exact-details route with the restricted runtime role. Keep
the manifest frozen for comparisons; if a publisher updates an
announcement, preserve this baseline and explicitly review a new version.
Published links are citations for this local rehearsal only.
Production retention, display, processing and source permissions remain
unreviewed or unapproved. No track- or territory-specific live release
claims, independent accuracy score, private environment approval, or
real-account clearance follow from a pass.

[readiness]: ../../PRIVATE_BETA_READINESS.md
[doro]: ../preview-dorohedoro/README.md
[numbering]: ../preview-tv-season-numbering/README.md
[frieren]: ../preview-frieren/README.md
[continuations]: ../preview-progression-continuations/README.md
[style]: ../leveling-cases/README.md
