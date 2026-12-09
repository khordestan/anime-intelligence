# Original Japanese theatrical dates: ten studio-reviewed films

This offline benchmark checks ten already [reviewed Studio Ghibli films](../preview-films/README.md)
against the film collection and film item classes in the pinned Media Arts
Database (MADB) 1.2.22 snapshot. The independently maintained
[Studio Ghibli filmography](https://www.ghibli.jp/works/) is the reference for
the original Japanese theatrical day. The [crosswalk](reference.json) names
individual primary pages, exact collection IDs, and exact item IDs where reviewed.
A pair is valid only when both records carry the reference's Japanese name and
the theatrical item explicitly links to the theatrical collection. Similar
titles, current streaming offers, package releases and parent work dates are
not substitutes.

The [reproduced audit](audit.json) found **nine exact pairs and nine matching
days**. Both the collection publication and start dates match the studio for
each of these nine films; the date itself does not come from the item.
For example, [Spirited Away's collection](https://mediaarts-db.artmuseums.go.jp/id/C411128)
and [linked theatrical item](https://mediaarts-db.artmuseums.go.jp/id/M4511)
agree in scope, and the collection date is 2001-07-20, the same as
[the producer's original release](https://www.ghibli.jp/works/chihiro/).
The two checked files had no exact label or reviewed ID pair for
[The Boy and the Heron](https://www.ghibli.jp/works/kimitachi/), dated
2023-07-14 by the studio. That is a coverage gap in these exact files and
this search, not proof the wider database omits it. The sample is deliberately
limited to existing reviewed preview titles, not a catalog-wide estimate.

## Reproduce

Download two unchanged assets of the public
[MADB 1.2.22 release](https://github.com/mediaarts-db/dataset/releases/tag/1.2.22).
The command accepts only the pinned digests:

| Asset | SHA-256 |
| --- | --- |
| `metadata210_json.zip` (theatrical collection) | `7f02171ff504be469e88fd8ea88d4159db2a0ec3f2e8d057fde3bb7c653ee045` |
| `metadata205_json.zip` (theatrical item) | `529f8a0b033fa22aca4a08bbebcf1e8c732dfa86eb5f634fb58a23cdda9c4182` |

```sh
go run ./cmd/audit-madb-theatrical \
  /path/to/metadata210_json.zip /path/to/metadata205_json.zip \
  docs/evidence/madb-1.2.22-theatrical/reference.json
```

Source: Media Arts Database, dataset version 1.2.22. The
[versioned reuse notice, §1.2](https://github.com/mediaarts-db/dataset/blob/1.2.22/README.md)
permits free secondary reuse. The project's editors paired and compared
selected factual records; no source archive, prose or imagery is reproduced.
The report has no importable provider, release, or notification data. It
asserts no episode, time zone, track, release time or streaming availability.
