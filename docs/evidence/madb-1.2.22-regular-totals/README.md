# Regular television episode totals: nine exact archive records

This audit checks whether an archive's declared count agrees with an independent producer's count of the main television episodes of the **same installment**. It is an offline evaluation of nine deliberately selected records, not an estimate of catalog-wide quality or current availability.

The [reference crosswalk](reference.json) combines the seven [publisher-reviewed classic TV entries](../preview-tv/README.md) with the two [reviewed Attack on Titan seasons](../madb-1.2.22-episode-scope/README.md). Those reviews document the primary publisher sources and exactly which editions were compared. Only the complete Cowboy Bebop WOWOW run is scored; its separately archived partial TV Tokyo broadcast has a different scope. The Detective Conan television special and the unlinked Dorohedoro program rows are outside this regular-series comparison. Exact IDs were chosen by review, not matched by title or inferred from matching counts.

## Result

The [reproduced audit](audit.json) found **3 agreements, 5 conflicts, and 1 undeclared total**. For example, the archive declares 221 for original Naruto and 369 for original Bleach; [Pierrot's Naruto archive](https://en.pierrot.jp/archive/2000/tv00_13.html) and [Bleach archive](https://en.pierrot.jp/archive/2000/tv00_20.html) give 220 and 366 regular TV episodes. The entire Attack on Titan Season 3 has no declared total in this collection, while the [producer's archive](https://shingeki.tv/news/archives/5747) gives 22 across both parts. File or program counts cannot substitute for a missing series total. These outcomes explain why bare archive totals are not copied into the tracker.

## Reproduce

Download the original `metadata207_json.zip` asset from [Media Arts Database dataset release 1.2.22](https://github.com/mediaarts-db/dataset/releases/tag/1.2.22). Its SHA-256 must equal `329af44cd6ae30650d5302a15a96cacc812ae55b3a3b63686066e37e054b8129`. The [versioned reuse notice, §1.2](https://github.com/mediaarts-db/dataset/blob/1.2.22/README.md) permits reuse of this metadata. The archive, publisher prose and imagery are not included here.

```sh
go run ./cmd/catalog-convert-madb \
  -input=/path/to/metadata207_json.zip \
  -audit-episode-totals=docs/evidence/madb-1.2.22-regular-totals/reference.json \
  -observed-at=2026-12-09T04:13:00Z
```

The audit accepts up to 20 explicit collection IDs from an independently reviewed TV reference with a positive regular-episode total for each. It reads only `schema:numberOfEpisodes` for the archive count; missing declarations and invalid declarations are distinct. Its JSON is an audit report, not a catalog snapshot and cannot be imported. The existing `-ids` mode still returns neutral titles/years only. The timestamps label this review, not broadcasts or freshness. No source, import, availability status, release date, or notification is enabled by this check.
