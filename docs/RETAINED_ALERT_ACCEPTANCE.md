# Rehearse linked-season alerts across preview restarts

From the checkout root, run the opt-in acceptance check with Go 1.26, Node.js 22+, npm, PostgreSQL 17 server and client binaries on PATH, and ports 3000 and 8080 available.

```sh
(cd web && npm ci && npx playwright install chromium)
scripts/check-retained-alerts.sh
```

For a locally installed Chromium, set `PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH` to its executable. Each of the three preview launches builds the dashboard from pinned npm dependencies. Allow network access to the package registry. The runner owns a new private temporary directory for each run, signals the preview to stop between launches, and removes its state on exit. It never takes an existing rehearsal directory as input.

Both generated test accounts sign in afresh through Chromium at every checkpoint. Before the first shutdown, the first imports one watched episode of fictional Season 1 and explicitly follows its linked seasons on SUB. The second imports two watched episodes on each fictional season and saves two exact-season follows: SUB on Season 1 and DUB on Season 2. This separates a matching track on the wrong installment from a matching installment on the wrong track.

| Checkpoint | Action | Expected event / in-app notice / release email job counts |
| --- | --- | --- |
| First launch | Import watch progress, check zero implicit follows, then save follows in the dashboard | 0 / 0 / 0 |
| Second launch | Sign in to both accounts and check retained follows and watch history before releasing | 0 / 0 / 0 |
| Same launch | Send the preview's fictional `release` command | 1 / 1 / 0 |
| Third launch | Replay `release` and check the original notice ID | 1 / 1 / 0 |

Each account's exact follow set, private tracker entries and notification history are checked through the restricted API. The dashboard must show the Season 2 episode 1 SUB notice for the first account and an empty inbox for the second. The historical Dorohedoro Season 2 catalog record retains its exact day-only observations (eleven in a fresh rehearsal, two in the older fixture) and zero timed episodes. A read-only SQL count on this disposable cluster checks for any extra event, including events outside these accounts' follow scopes.
