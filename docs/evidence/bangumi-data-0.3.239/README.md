# Does an open schedule index close the release-evidence gap?

**Decision, 2026-12-11:** keep this snapshot offline. It is a useful candidate
for checking selected title identities, not a way to fill missing episode
totals or send confirmed-release notices.

We compared [bangumi-data v0.3.239](https://github.com/bangumi-data/bangumi-data/releases/tag/v0.3.239)
(2026-12-02) with sixteen predeclared editions in
[the frozen application base](https://github.com/khordestan/anime-intelligence/commit/b6a01a3346d76d0b563b664920165b01e9634185).
The [reference](reference.json) combines the ten [offline beta cases](../private-beta-offline-cohort/README.md)
and six [theatrical or extra editions](../preview-theatrical-continuations/README.md).
The editions and allowed labels were frozen before reading the matching
source rows. Neither negative results nor ambiguous editions were removed.

The checker uses the original title and documented Japanese/English
translations, with Unicode width, case and whitespace normalization.
Punctuation and installment numbers remain meaningful. Multiple candidates
are withheld without using year or format to force a match. A match is a
label comparison, not a verified canonical-ID link. For the sole match to
the combined *86 Eighty-Six* record the script abstains: a single listing
does not establish both cours, and this [data shape](https://github.com/bangumi-data/bangumi-data/blob/v0.3.239/data.d.ts)
has no episode list to settle that. Supported format values are compared
literally after mapping. Only the numeric year is compared from a valid
offset-bearing start timestamp converted to Japan time, not an actual
date/track/territory release.

| Check | Result |
| --- | --- |
| Frozen label comparison | 6 of 16 unique; 9 had no frozen match; the combined run's scope was withheld. |
| Format among the 6 compared | 5 agree; the archive labels **Hoshina's Day Off** as a movie while the preview tracks its separately shown single special. Its shared theatrical program does not justify replacing the tracker format. |
| Start year among the 6 compared | 6 agree. This is not a premiere-date or release check. |
| 5 announced editions | No frozen matches. The index snapshot predates this review; absence does not contradict a publisher announcement or establish that a film does not exist. |
| Regular episode totals, confirmed episode dates/times, release tracks and territory availability | Not scored; the export shape does not establish them. |

Separate post-run inspection found likely aliases for the Kaiju, Solo
Leveling and Frieren second seasons in the snapshot; spacing or a shorter
season label alone explains why those rows are potential matches, not
canonically verified. The index also has a separately labeled second cour
for *86*. Those observations do not revise the frozen comparison or its
denominator. They do show why this is **not** an estimate of index
completeness. The two sources were inspected separately, but upstream
lineage was not audited. No record was imported, and no existing catalog
entry, source crosswalk, forecast, release claim or alert was changed.

The [source documentation](https://github.com/bangumi-data/bangumi-data/blob/v0.3.239/CONTRIBUTING.md)
describes the recurrence as optional and notes that it can differ from
actual broadcasts. Do not generate numbered episodes, exact distribution
times, confirmed releases or notifications from a recurrence, an elapsed
start time, a service link or missing rows. Retain the publisher evidence
and unknowns where the source is missing or disagrees.

## Reproduce

Obtain the original [export at commit 89ebc8f](https://github.com/bangumi-data/bangumi-data/blob/89ebc8fe3b31c80ecddd78497aaf1b4187c68fd2/dist/data.json)
as an unchanged local file. The audit makes no network requests and emits no
source records, service URLs, links, provider IDs or credentials.

```sh
d=docs/evidence/bangumi-data-0.3.239
PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -s "$d"
python3 "$d/audit.py" /path/to/data.json > /tmp/bangumi-data-review.json
diff -u "$d/report.json" /tmp/bangumi-data-review.json
```

Source: **bangumi-data**, [v0.3.239](https://github.com/bangumi-data/bangumi-data/tree/v0.3.239),
published under [CC BY 4.0](https://github.com/bangumi-data/bangumi-data/blob/v0.3.239/README.md#license).
We normalized labels and compared the projected format and year; the original
dataset, embedded site and resource links, and other fields are not
redistributed. This is a separate project from Bangumi's API and Wiki Archive.
