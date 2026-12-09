# Original Attack on Titan TV seasons in a fresh local preview

Search for **Attack on Titan** in the dashboard. Open any season’s catalog details or add it to My Library. **Browse linked titles** shows the two prequel-to-sequel links. A fresh preview loads this offline slice once. Previously initialized rehearsal directories keep their existing catalog by default. To add just this review to an older synthetic rehearsal while keeping progress, stop it and restart with the same `-rehearsal-state` path and `-add-reviewed-titan`. This reuses the original UUID, refuses conflicting or incomplete mappings, and does not create schedules, events or notifications.

| Exact TV work | Preview source key | Regular episodes | Identity and scope |
| --- | --- | ---: | --- |
| Attack on Titan (2013) | original-tv | 25 | Uses the starter catalog UUID `10000000-0000-4000-8000-000000000002`. The production site lists the original series separately with 25 episodes, followed by Seasons 2 and 3. The native title, premiere year and finished status are retained from the [starter row](../../../migrations/000002_catalog_seed.up.sql). [Producer’s series breakdown](https://shingeki.tv/news/archives/7612) |
| Season 2 (2017) | C16209 | 12 | The production range is 26–37. The reviewed MADB collection declares 13 and includes a separate S entry. The tracker uses the 12 numbered episodes. [Producer’s numbering](https://shingeki.tv/news/archives/4739) · [Season 2 broadcast record](https://shingeki.tv/season2/onair/) |
| Season 3 (2018) | C440816 | 22 | This collection spans both parts. Episodes 38–49 and 50–59 together account for the producer’s 22. [Premiere](https://shingeki.tv/news/archives/4181) · [First part](https://shingeki.tv/news/archives/4797) · [Second part](https://shingeki.tv/news/archives/4739) · [Whole season](https://shingeki.tv/news/archives/5747) |

Source review, 2026-12-09. The project's editors selected factual identity, numbering and continuity fields from the linked production records and the existing [pinned MADB 1.2.22 crosswalk](../madb-1.2.22-episode-scope/README.md), which records the archive hashes, attribution and reuse terms. C16209 and C440816 are reviewed collection identifiers under the preview source namespace. The original TV key is local. Each preview record represents one whole season. Status for Seasons 2 and 3 remains unknown. The historical announcements supply episode counts only for this rehearsal; the preview derives no schedule or release observation from them.

## Browser acceptance

Use the default loopback ports and a new private rehearsal directory. From the repository root:

```sh
(cd web && npm ci && npx playwright install chromium)
rehearsal_parent=$(mktemp -d)
go run ./cmd/local-preview -rehearsal-state "$rehearsal_parent/state"
```

After the dashboard is ready, pass that same state path to the acceptance script in a second terminal. PostgreSQL 17 client tools must be on PATH. An installed Chromium can be selected with `PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH`.

```sh
node web/acceptance/preview-titan.mjs /path/to/rehearsal-parent/state
```

The script signs in to the generated first test account and requires an empty
library. It checks the three exact original seasons and the four separately
[reviewed finale editions](../preview-titan-final/README.md), keeping the film
outside the prequel/sequel chain. It verifies seven distinct tracker entries
and zero schedules, domain events, notifications and release email jobs in
the isolated database. Stop the preview and discard this test directory after use.


## Retained-state upgrade regression

With PostgreSQL 17 tools on PATH, run from the checkout root:

```sh
LOCAL_PREVIEW_INTEGRATION=1 go test -race -v ./cmd/local-preview -run '^TestReviewedTitan'
```

The test owns a new disposable PostgreSQL state, saves different progress and follows for both synthetic accounts, and opens it again before attempting the catalog change. A lookalike row blocks the import, and a forced database failure rolls back both the provider setup and the title changes. A subsequent successful run adds exactly three reviewed mappings and two continuity edges, with no change to either owner's tracker or follows. Replaying the option leaves the bundle alone.
