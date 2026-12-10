# Can the pinned MADB archive supply alternate TV episode totals?

This bounded offline review tests a specific beta risk: Japanese title strings
can refer to more than one adaptation, and an archive's declared count need not
be a verified tracker total. It measures the archived collection file against
the [four publisher-reviewed preview editions](../preview-alternate-adaptations/README.md)
already present at the [frozen base](https://github.com/khordestan/anime-intelligence/commit/66dd2fad98cc0837c134c6edbf047f36b04c060f).
The edition keys, years, regular counts, and allowed labels in
[reference.json](reference.json) were frozen before reading the matching archive
rows on 2026-12-10. No row was removed after inspection.

The primary comparison requires the regular-TV archive class, a complete
archived start or publication date in the reviewed first year (if both are
present they must agree on year), and an exact label after Unicode, case and
separator normalization. Only one resulting candidate permits scoring an
explicit total. A terminal Japanese new-program marker is also inspected as
a separate diagnostic but never contributes a scored candidate.
Counts are not inferred from linked programs or copied to the app.

| Exact preview edition | Publisher total | Pinned archive result |
| --- | ---: | --- |
| Hunter × Hunter (1999) | 62 | [C9849](https://mediaarts-db.artmuseums.go.jp/id/C9849) declares 62. |
| Hunter × Hunter (2011) | 148 | No exact selected label; [C13191](https://mediaarts-db.artmuseums.go.jp/id/C13191) and [C15369](https://mediaarts-db.artmuseums.go.jp/id/C15369) have the qualified label and the same first date. Neither declares a total. Do not select either by row order or use the 1999 record. |
| Fullmetal Alchemist (2003) | 51 | [C10657](https://mediaarts-db.artmuseums.go.jp/id/C10657) has no explicit total. |
| Fullmetal Alchemist: Brotherhood (2009) | 64 | [C12025](https://mediaarts-db.artmuseums.go.jp/id/C12025) declares 65. The Aniplex reference identifies episode 64 as the finale; this review does not explain the extra archive count. |

[Report](report.json): one agreement, one conflict, one missing declaration,
one identity abstention. Keep the publisher-reviewed totals and the existing
alternate relationships; do not approve a bulk archive backfill or create any
new ID mapping from this check. The candidate grouping is not a curated
authority crosswalk. The sources were consulted separately; their underlying
data lineage was not audited. This is not a representative sample, and it
says nothing about current schedules, distribution rights, tracks, releases,
or notification readiness.

Run from the repository root with Python 3 and the original
`metadata207_json.zip` asset:

```sh
d=docs/evidence/madb-1.2.22-alternate-tv
python3 "$d/audit.py" /path/to/metadata207_json.zip > /tmp/madb-alternate-tv.json
diff -u "$d/report.json" /tmp/madb-alternate-tv.json
PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -s "$d"
```

Source: Media Arts Database, [dataset 1.2.22](https://github.com/mediaarts-db/dataset/releases/tag/1.2.22).
Its metadata is freely reusable under the [versioned notice](https://github.com/mediaarts-db/dataset/blob/1.2.22/README.md)
(§1.2). This project selected and normalized candidate labels and scored
their declared counts. The script verifies the original published ZIP digest
before reading it. No archive, program records, images, publisher prose,
provider activation, credentials, or data about users are included.
