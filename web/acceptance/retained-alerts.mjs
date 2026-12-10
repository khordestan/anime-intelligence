// Invoked by scripts/check-retained-alerts.sh against its fresh loopback preview.
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { readFile, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { chromium, expect } from "@playwright/test";

const [root, phase] = process.argv.slice(2);
assert.ok(["setup", "restored", "confirmed", "replayed"].includes(phase));
const state = join(root, "state");
const api = "http://127.0.0.1:8080/api/v1";
const web = "http://127.0.0.1:3000";
const one = "Local Preview: Sample Season 1";
const two = "Local Preview: Sample Season 2";
const released = phase === "confirmed" || phase === "replayed";
const accounts = (await readFile(join(state, "synthetic-accounts.txt"), "utf8")).trim().split("\n").map(line => line.split(" "));
assert.deepEqual(accounts.map(([email]) => email), ["preview@example.test", "preview-second@example.test"]);

const browser = await chromium.launch({ executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH });
try {
  for (const [index, [email, password]] of accounts.entries()) {
    const context = await browser.newContext();
    const page = await context.newPage();
    await page.goto(web);
    const preview = page.getByRole("complementary", { name: "Retained local rehearsal", exact: true });
    await expect(preview).toContainText("no live alerts are sent");
    await expect(preview).toContainText("Test progress is kept");
    await expect(page.getByRole("button", { name: "Sign in", exact: true })).toBeVisible();
    await expect(page.getByRole("button", { name: "Create an account", exact: true })).toHaveCount(0);
    await page.getByLabel("Email", { exact: true }).fill(email);
    await page.getByLabel("Password", { exact: true }).fill(password);
    const login = page.waitForResponse(r => r.url() === api + "/auth/login" && r.request().method() === "POST");
    await page.getByRole("button", { name: "Sign in", exact: true }).click();
    const response = await login;
    assert.equal(response.status(), 200);
    const session = await response.json();
    assert.equal(session.user.emailVerified, true);
    await expect(page.getByText(email, { exact: true })).toBeVisible();
    await expect(preview).toBeVisible();
    const headers = { Authorization: "Bearer " + session.token };
    async function get(path) {
      const res = await context.request.get(api + path, { headers });
      assert.equal(res.status(), 200, path);
      return res.json();
    }
    if (index === 0) {
      const historical = (await get("/anime?q=Dorohedoro&limit=100")).items.filter(item => item.title === "Dorohedoro Season 2");
      assert.equal(historical.length, 1);
      const details = await get("/anime/" + historical[0].id + "/details");
      const dates = details.confirmedEpisodeDates.map(d => [d.number, d.date]);
      // Older retained snapshots keep their exact two-date fixture.
      const expected = dates.length !== 2
        ? ["2026-04-01", "2026-04-01", "2026-04-01", "2026-04-08", "2026-04-15", "2026-04-22",
          "2026-04-29", "2026-05-06", "2026-05-13", "2026-05-20", "2026-05-27"].map((day, i) => [i + 1, day])
        : [[6, "2026-04-22"], [11, "2026-05-27"]];
      assert.deepEqual(dates, expected);
      assert.equal(details.episodes.length, 0);
    }
    const catalog = (await get("/anime?q=Local%20Preview&limit=100")).items;
    function exact(title) {
      const rows = catalog.filter(item => item.title === title);
      assert.equal(rows.length, 1);
      return rows[0].id;
    }
    // On season one the second owner matches track only; on season two they match title only.
    const settings = index === 0 ? [[one, "SUB", "FRANCHISE"]] : [[one, "SUB", "ANIME"], [two, "DUB", "ANIME"]];
    const entries = settings.map(([title]) => ({ animeId: exact(title), watchStatus: "WATCHING", episodesWatched: index + 1 }));
    if (phase === "setup") {
      await page.getByRole("button", { name: "Import watch list", exact: true }).click();
      await page.getByLabel("Anime Intelligence watch-list JSON").setInputFiles({
        name: "fictional.json", mimeType: "application/json", buffer: Buffer.from(JSON.stringify({ version: 1, entries })),
      });
      await page.getByRole("button", { name: "Preview import" }).click();
      await page.getByRole("button", { name: "Import new titles" }).click();
      await expect(page.getByText("Watch list imported. Added " + entries.length + ". Skipped 0 already in your library.")).toBeVisible();
      assert.deepEqual((await get("/follows")).items, []);
    }
    const alerts = page.getByRole("region", { name: "Release alerts", exact: true });
    await alerts.getByRole("button", { name: "Manage release alerts", exact: true }).click();
    for (const [title, track, scope] of settings) {
      if (phase === "setup") {
        await alerts.getByLabel("Release scope " + title, { exact: true }).selectOption(scope);
        await alerts.getByLabel("Release track " + title, { exact: true }).selectOption(track);
        await alerts.getByRole("button", { name: "Follow releases " + title, exact: true }).click();
      }
      await expect(alerts.getByRole("button", { name: "Stop alerts " + title, exact: true })).toBeVisible();
    }
    const follows = (await get("/follows")).items;
    assert.deepEqual(follows.map(f => [f.animeId, f.track, f.scope]).sort(), settings.map(([t, track, scope]) => [exact(t), track, scope]).sort());
    const tracker = (await get("/tracker")).items;
    assert.deepEqual(tracker.map(e => [e.animeId, e.episodesWatched]).sort(), entries.map(e => [e.animeId, e.episodesWatched]).sort());
    const notices = (await get("/notifications")).items;
    if (released && index === 0) {
      assert.equal(notices.length, 1);
      const [notice] = notices;
      assert.equal(notice.animeId, exact(two));
      const episodeRows = (await get("/anime/" + exact(two) + "/details")).episodes;
      assert.equal(episodeRows.length, 1);
      const [episode] = episodeRows;
      assert.equal(episode.provider, "offline-local-preview");
      assert.equal(episode.number, 1);
      assert.equal(episode.track, "SUB");
      assert.ok(episode.releasedAt);
      assert.equal(notice.title, "New episode released");
      assert.equal(notice.body, two + " · Episode 1 (SUB)");
      await expect(alerts.getByText(notice.body, { exact: true })).toBeVisible();
      const receipt = join(root, "notice-id");
      if (phase === "confirmed") await writeFile(receipt, notice.id, { flag: "wx", mode: 0o600 });
      else assert.equal(notice.id, await readFile(receipt, "utf8"));
    } else {
      assert.deepEqual(notices, []);
      await expect(alerts.getByText("No release notifications yet.", { exact: true })).toBeVisible();
    }
    await context.close();
  }
} finally {
  await browser.close();
}

// Global counts catch unexpected historical events even if neither owner follows that title.
const { Admin } = JSON.parse(await readFile(join(state, ".anime-intelligence-rehearsal-v1"), "utf8"));
const port = (await readFile(join(state, "pgdata/postmaster.pid"), "utf8")).split("\n")[3];
const counts = execFileSync("psql", ["-XAt", "-h", "127.0.0.1", "-p", port, "-U", "preview_admin", "-d", "postgres", "-c",
  "SELECT (SELECT count(*) FROM domain_events),(SELECT count(*) FROM notifications),(SELECT count(*) FROM release_email_jobs)"],
  { encoding: "utf8", env: { PATH: process.env.PATH, PGPASSWORD: Admin, PGOPTIONS: "-c default_transaction_read_only=on" } }).trim();
assert.equal(counts, released ? "1|1|0" : "0|0|0");
console.log(phase + " passed; events|notifications|email jobs = " + counts);
