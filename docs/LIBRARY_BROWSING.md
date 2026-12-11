# Library browsing

Use **Search your library** for a trimmed, case-insensitive title substring within your loaded library. This is separate from public catalog search and does not search private notes or imported aliases.

Watch status and **Library rating filter** combine with the title query. Ratings can be any, rated, unrated, or an exact score from 1 to 5. Unrated entries never match a numeric score.

**Library sort order** supports the server's default order, title A–Z, highest/lowest rating, or most episodes watched. Both rating orders place unrated titles last. Ties use title and entry ID. Watched-episode order uses the current pass's recorded count, including counts from exact selections; it does not estimate completion percentage or lifetime viewing time.

**Clear library filters** restores every library control, including watch status and ordering. A matching count and empty-state message explain hidden entries. Header statistics continue to describe the whole loaded library.

These controls are in-memory presentation state, reset on account changes and reload, and never write tracker records or browser storage. They operate on the current tracker response; they do not imply server-side pagination or full-catalog search.

Validation: Playwright covers combined filters, rating/tie ordering, unrated behavior, reset/default-order preservation and no writes. The existing account-switch regression also checks that all three new controls reset. Hosted CI is required; no local executor is available.

**Library progress mode** filters the current pass to exact episode selections or episode count, combined with all other filters. Missing `exactProgress` in count-mode/local entries is treated as count mode. The filter does not infer gaps, completion, or availability, and refresh preserves it. Clear, account changes, and reload reset it.

Open **Library summary** to see status totals, exact progress usage and separate series and season rating distributions. Episode estimates use the remaining counts from Watching and On Hold entries with a positive recorded total. Entries beyond a corrected total contribute zero remaining episodes. The summary reports how many active entries are represented. The dashboard calculates these values from the current library, including entries hidden by active library filters. Archived viewing passes are outside this calculation.


## Move a watch list between installations

In PostgreSQL mode, a verified account can **Download watch list** and then **Import watch list** in another installation. Preview the JSON file before adding missing titles. The current download keeps watch status, episode progress, series ratings and exact current season ratings in version 2. A season rating includes its sourced season, optional part, and media format, which must match the resolved title. It does not change the separate series rating. For older installations or a saved rating without an exact catalog scope, use **Older file format → Download version 1 (no season ratings)**. New installations can read either format. Keep downloads private.

The file is not a full backup: it excludes private notes, archived viewing passes, follows, and account data. Import never overwrites an entry already in the destination account and does not subscribe you to alerts.

An older download can still be imported after a reviewed catalog merge if the retired ID has an exact public redirect. Preview and import show a count of the entries with updated catalog IDs, including any skipped because you already track the surviving title. This works only if the destination catalog has the same ID or its reviewed redirect; it does not guess from the written title, season, or a provider name. If two rows now resolve to the same entry, or a title or exact episode selection no longer matches the destination catalog, nothing is imported. The dashboard points out the first incompatible entry by its one-based position
in the file and says whether the title is missing, resolves to the same entry
as an earlier row, or has exact episode selections or season ratings that do not match the
destination. Correct the file or choose an installation with the same
reviewed catalog before retrying. It never echoes file titles or private
tracker data in a validation error.

## Film viewing status

The dashboard uses the catalog's explicit movie format. A film without a
positive catalog episode total or any saved episode progress or total shows
watch status and rating instead of episode controls. It remains eligible for
bulk status and rating changes, but is not eligible for bulk episode progress
or the episode-count view. Film entries with stored progress or totals keep
those controls; unknown formats are not assumed to be films. This changes
presentation, not the tracker API's mutation rules or exported data.

For the two-account browser check, start a new local synthetic rehearsal with
the documented `-rehearsal-state` option, then pass that rehearsal's
`synthetic-accounts.txt` path to `node web/acceptance/movie-library.mjs`.
The script acts only on the two synthetic accounts and loopback addresses.

## If a dashboard read fails

Catalog suggestions and your library are separate. A failed suggestions
request does not hide a successful library response. Search and Browse catalog
use the usual catalog request, independent of suggestions. If the library
cannot be loaded, the dashboard shows a retry message instead of an empty
library or zero counts. Catalog details remain usable, but adding a title from
the catalog waits for a successful library refresh so the dashboard can tell
which titles are already tracked. An expired session still clears the private
view even when the catalog request also fails. This changes presentation only,
not tracker data, permissions, or alert delivery.
