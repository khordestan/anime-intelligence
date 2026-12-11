# Exact episode progress

Migration 000013 extends the existing forced-RLS watch_progress table with an optional exact episode-number set. No new private table, worker privilege or user-ID input is added.

GET /api/v1/tracker/{entryId}/episodes returns mode COUNT or EXACT, count, numbers and nullable catalog total. COUNT preserves existing aggregate records and returns numbers=null. EXACT returns an ordered unique number array, including [] for an empty selection.

PUT the same route with {"numbers":[1,2,4]} explicitly replaces progress with that exact set and count=3. An empty array clears it. Missing/null numbers, duplicates, nonpositive numbers, values above 100000, more than 10000 selections and episodes above a known catalog total are rejected. Unknown totals remain usable. The body is bounded to 128 KiB and unknown fields/trailing JSON are rejected.

All operations require a verified authenticated account. Owner predicates, forced RLS and account/session/tracker lock ordering prevent foreign reads/writes and removal races. Foreign/missing entries both return 404. A database constraint additionally enforces unique valid arrays with matching counts.

Changing only watch status preserves exact selections. Explicit aggregate Add/Update switches back to COUNT and erases the exact set; it never guesses episode identities. The library exposes exactProgress so clients can avoid accidentally replacing exact tracking through a count shortcut. Private export includes the set; tracker/account deletion removes it.

Franchise seasons are separate canonical titles linked by relations, so each has its own entry and progress. Completed-pass archives and explicit rewatches are available in PostgreSQL; see [rewatches](REWATCHES.md). Cour/season-number conventions, specials with nonnumeric labels and per-language viewing histories remain pending. No local JSON exact-progress API is implemented.

## Dashboard

Verified PostgreSQL accounts can use Edit watched episodes on a library title. Count mode starts with an empty editor and explains that episode identities are unknown. Saving explicitly replaces the count with exact numbers. Enter individual
numbers or inclusive ranges, separated by commas: `1-120, 125` records 121
episodes and leaves 121–124 unwatched. Persian and Arabic digits and the
`،` comma are accepted (for example, `۱–۱۲۰، ۱۲۵`). Reversed ranges,
duplicates, overlaps, more than 10,000 selections and numbers beyond the
known total are rejected before saving. Empty input still clears progress.
The browser expands the input to the existing integer-array API; it sends
no new format and applies the selection only to the current tracker entry. Exact-mode cards disable +1 episode so the shortcut cannot silently erase selections. Status/rating controls continue to work. The editor resets with account/entry changes and fences late responses.

Episode reads include watchCycle. Exact PUT and tracker PATCH accept optional expectedCycle and the current dashboard supplies it; stale values return 409 without overwriting the new pass. Legacy clients omitting the field retain unconditional behavior. A rewatch archives the original exact set or aggregate count and starts a new count-mode pass at zero; it never guesses episode identities.

If a viewing pass changes while the editor is open, it keeps the rejected
selection visible as an unsaved draft and stops further writes. **Load current
viewing progress** reads the latest pass without writing, populates the editor
from that pass, and requires a new edit before saving. It does not carry the
previous draft into the new pass or replace newly recorded count-mode progress
with an empty selection. The unsaved draft is local to the current editor.
