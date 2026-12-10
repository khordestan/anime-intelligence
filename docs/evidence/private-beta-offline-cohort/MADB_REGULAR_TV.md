# Does the pinned MADB television archive cover this beta cohort?

Reviewed December 10, 2026. **No usable independent comparison for the six
finished television editions in this cohort.** The pinned regular-series
file contains 6,176 collections. Its latest full publication year is 2019
and its latest full start year is 2017, even though the archive package was
published in November 2026. All six finished TV editions begin in
2020–2026. The three announced installments and one online installment
remain in the 10-edition denominator but were not comparable in this
regular-television check.

The [predeclared title spellings](madb-regular-tv-aliases.json) were frozen
at 10:12:43 UTC before inspecting the selected archive rows. A normalized
substring probe found no candidate across the six subject families. A
hit would only be a lookup candidate, not an edition match; a miss does
not prove a title is absent throughout MADB. The latest full dates are
observed bounds of the two named fields, not promises of complete archive
coverage through those years. Three separately reviewed controls
([Monster, Clannad, and After Story](../madb-1.2.22-identity-holdout/README.md))
matched by exact collection ID, normalized label and year. They guard
against a broken scan, not against other title spellings.

## Reproduce the result

Manually obtain `metadata207_json.zip` from the [pinned public release][release].
The script verifies the exact SHA-256 and reads only that ZIP locally. It
writes aggregate JSON; it never creates mappings, feeds, or provider jobs.

```sh
python3 docs/evidence/private-beta-offline-cohort/audit-madb-regular-tv.py \
  /path/to/metadata207_json.zip > /tmp/madb-regular-tv-report.json
diff -u docs/evidence/private-beta-offline-cohort/madb-regular-tv-report.json \
  /tmp/madb-regular-tv-report.json
```

Source: Media Arts Database dataset 1.2.22, published by the National
Center for Art Research, National Museum of Art. Its [reuse notice][reuse]
permits secondary reuse. We processed the regular-series metadata locally
to produce counts; the archive and raw records are not redistributed here.

## Decision for the beta evidence gate

Do not change the preview or fill the gap with a similarly named season.
The current cohort still needs eligible independent evidence for recent
editions. Separately reviewed broadcaster or publisher records can validate
specific historical fields within their scope, but they do not establish
a live feed or ongoing data-use rights.

| Source checked | Can support | Does not clear |
| --- | --- | --- |
| [Pinned MADB regular television archive][release] | Older identity and year comparisons when an exact edition can be corroborated. | Recent cohort coverage, exact track events, or live confirmation. |
| [TVmaze's published API license][tvmaze] | A separate candidate for approved, attributed schedule or limited season-metadata review under ShareAlike. | Actual release time, track availability, exact cohort coverage, or operational approval. No TVmaze rows were fetched in this review. |
| [Taizen's API terms][taizen] | Public documentation distinguishes reported counts from inferred counts. | Terms bar using its data to power competing trackers, including their catalog. No API use. |
| [FillerLists' source credits][filler] | A possible separate review of editorial filler labels outside this gate. | Its declared air-date source is TVmaze, so it is not an independent date cross-check against TVmaze. No data use here. |

No timing, scope, deployment, approval status or release-alert behavior
changes. A future feed needs a separately approved scope and evidence of
the exact release, not just a scheduled date.

[release]: https://github.com/mediaarts-db/dataset/releases/tag/1.2.22
[reuse]: https://github.com/mediaarts-db/dataset/blob/1.2.22/README.md#12-データセットの権利
[tvmaze]: https://www.tvmaze.com/api#licensing
[taizen]: https://taizen.moe/terms
[filler]: https://fillerlists.com/terms
