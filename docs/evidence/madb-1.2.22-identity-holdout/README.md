# Four pinned television identity candidates

This offline check tests whether a manually proposed collection ID and a
broadcaster or studio's exact edition describe the same work. The proposed
IDs and independent title/year references below were frozen on
2026-12-10 at 04:42 UTC before reading the selected archive rows. The
reference is not an authoritative crosswalk: a disagreement rejects the
proposed link. These four chosen cases are not a representative sample.

| Proposed collection | Independent edition and first year | Result against the pinned archive |
| --- | --- | --- |
| [C11508](https://mediaarts-db.artmuseums.go.jp/id/C11508) | [CLANNAD, original TV, 2007](https://www.kyotoanimation.co.jp/works/clannad/) | The exact title and year match. The [theatrical collection](https://mediaarts-db.artmuseums.go.jp/id/C411500) was never a candidate for this row. |
| [C11850](https://mediaarts-db.artmuseums.go.jp/id/C11850) | [CLANNAD ～AFTER STORY～, separate TV season, 2008](https://www.kyotoanimation.co.jp/works/clannad02/) | Both fields match the distinct sequel, not the original. |
| [C10836](https://mediaarts-db.artmuseums.go.jp/id/C10836) | [MONSTER, original TV, 2004](https://www.ntv.co.jp/monster/static/story.html) | Both fields match the television work, not the [separate special](https://mediaarts-db.artmuseums.go.jp/id/C14562) or the manga. |
| [C10588](https://mediaarts-db.artmuseums.go.jp/id/C10588) | [Hajime no Ippo, original TV](https://madhouse.co.jp/works/tv_hajimenoippo/), [first aired in 2000](https://www.vap.co.jp/ippo2/info.html) | **Reject for the original series.** In this pinned file the label names Champion Road and both archive date fields read 2003-04-18. The [broadcaster identifies Champion Road separately](https://www.ntv.co.jp/ippo_championroad/). No replacement ID is inferred. |

The CLI matches four supplied keys and scores three exact titles and three
years. The two discrepancies concern **one rejected identity link**, not
two facts to overwrite. The pinned archive class for C10588 is regular TV,
which by itself cannot distinguish the original series from a TV special.
The [candidate](candidate.json) retains the archive label and year and
leaves format, episode totals, and release evidence unasserted. The archive
day is discussed only as evidence for reviewing scope. It is not a timed or
current release confirmation. Nothing is imported or activated.

```sh
go run ./cmd/catalog-convert-madb -input=/path/to/metadata207_json.zip \
  -ids=C11508,C11850,C10836,C10588 -observed-at=2026-12-10T04:42:16Z > /tmp/madb-holdout.json
go run ./cmd/catalog-check -input /tmp/madb-holdout.json \
  -reference docs/evidence/madb-1.2.22-identity-holdout/reference.json \
  -quality-policy docs/evidence/madb-1.2.22-identity-holdout/quality-policy.json \
  -coverage -review-discrepancies
```

The included policy applies only to these four preselected candidates. The
command should write a report and fail: both fields have evidence for all
four keys but only three correct values. Removing the disputed row must
not turn the cohort green. A failed gate does not change catalog data, and
a future pass would not establish a general catalog or launch target.

Source: [Media Arts Database dataset 1.2.22](https://github.com/mediaarts-db/dataset/releases/tag/1.2.22),
regular-series JSON file, verified against SHA-256
`329af44cd6ae30650d5302a15a96cacc812ae55b3a3b63686066e37e054b8129`.
Reuse and attribution follow the [dataset notice](https://github.com/mediaarts-db/dataset/blob/1.2.22/README.md).
The exported fixture contains only selected labels and years; no archive,
synopses, artwork, episode rows, or private records are included.
