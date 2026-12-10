# Seven reviewed classic TV records for the disposable preview

These are exact television installments, not whole franchises or current streaming records. Use the checked totals for library progress only. The base fixture leaves status unknown and supplies no episode dates, confirmed availability, genres, prose or broad source approval, and does not change the default catalog or runtime provider configuration.

The fresh preview separately seeds [attributed dates for the original Naruto and Bleach finales](../preview-finales/README.md), without release tracks or confirmed availability.

| Exact TV installment | Start year | MADB 1.2.22 record and reported count | Regular TV total | Primary publisher evidence |
| --- | ---: | --- | ---: | --- |
| Naruto, original | 2002 | C10296 · 221 | 220 | [Pierrot television archive](https://en.pierrot.jp/archive/2000/tv00_13.html). Not Shippuden or a rebroadcast. |
| Bleach, original | 2004 | C10997 · 369 | 366 | [Pierrot television archive](https://en.pierrot.jp/archive/2000/tv00_20.html). Not Thousand-Year Blood War. |
| Code Geass: Lelouch of the Rebellion, first series | 2006 | C12499 · 28 | 25 | [Official first-series and R2 episode ranges](https://geass.jp/news/archives/2129). Not R2 or the later compilation films. |
| Mob Psycho 100, season one | 2016 | C15838 · 13 | 12 | [Season-one broadcast announcement](https://mobpsycho100.com/1st/news/index00050000.html) and [publisher's full first-season rerun count](https://mobpsycho100.com/2nd/news/hp0001/index00080000.html). No later special. |
| Cowboy Bebop, complete WOWOW run | 1998 | C12663 · 26 | 26 | [Sunrise work record](https://www.sunrise-world.net/titles/titles.php?id=41) and [broadcast history](https://www.sunrise-world.net/titles/pickup_041.php). The separate TV Tokyo record C9604 reports 13; that narrower run is excluded, not treated as an incorrect count for the full program. |
| Sailor Moon, original | 1992 | C8806 · 46 | 46 | [Toei first-series record](https://lineup.toei-anim.co.jp/ja/tv/sailor_moon/). Not R, Crystal or a combined franchise count. |
| Neon Genesis Evangelion, original TV | 1995 | C9249 · 26 | 26 | [Official TV listing](https://www.evangelion.jp/news/neongenesis_tv/) and [box-set breakdown](https://www.evangelion.jp/news/eva_bdboxse/) distinguish the 26 TV episodes from four additional home-video versions. |

The archive identifiers and dates were cross-checked from the unmodified regular-series ZIP at [MADB 1.2.22](https://github.com/mediaarts-db/dataset/releases/tag/1.2.22), provided by the Media Arts Database. The notice in [section 1.2](https://github.com/mediaarts-db/dataset/blob/1.2.22/README.md) permits reuse. This is a factual title/identity projection with episode counts based on publisher scope. Where archive counts disagree, the cause is not inferred. No archive or publisher copy is redistributed.

To reproduce the neutral archive-side review of the eight identities (including the excluded broadcast):

```sh
go run ./cmd/catalog-convert-madb -input=/path/to/metadata207_json.zip \
  -ids=C10296,C10997,C12499,C15838,C12663,C9604,C8806,C9249 \
  -observed-at=2026-12-09T01:10:00Z
```

The converter emits labels and unambiguous years only. [The reviewed fixture](catalog.json) is separate; its counts are not copied from the candidate and the timestamp is the date of the bounded offline review, not a measure of freshness. These seven deliberately selected cases do not estimate accuracy across the catalog.

The fresh preview can separately project [edition-scoped genre reviews](../preview-genres/README.md#classic-television-batch). The underlying count and identity fixture is unchanged.
