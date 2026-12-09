// Run each phase against the same isolated retained synthetic state.
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { chromium, expect } from "@playwright/test";

const [state, phase, webPort = "3000", apiPort = "8080"] = process.argv.slice(2);
assert.ok(["old", "unchanged", "added", "replayed"].includes(phase));
const loopback = port => {
  assert.match(port, /^\d{1,5}$/);
  return "http://127.0.0.1:" + port;
};
const ui = loopback(webPort);
const api = loopback(apiPort) + "/api/v1";
const accounts = (await readFile(state + "/synthetic-accounts.txt", "utf8")).trim().split("\n").map(line => line.split(" "));
assert.deepEqual(accounts.map(([email]) => email), ["preview@example.test", "preview-second@example.test"]);
const added = phase === "added" || phase === "replayed";
const browser = await chromium.launch({ executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH });
try {
  for (const [i, [email, password]] of accounts.entries()) {
    const context = await browser.newContext();
    const page = await context.newPage();
    await page.goto(ui);
    await page.getByLabel("Email", { exact: true }).fill(email);
    await page.getByLabel("Password", { exact: true }).fill(password);
    const login = page.waitForResponse(r => r.url() === api + "/auth/login" && r.request().method() === "POST");
    await page.getByRole("button", { name: "Sign in", exact: true }).click();
    const res = await login;
    assert.equal(res.status(), 200);
    const session = await res.json();
    assert.equal(session.user.emailVerified, true);
    const headers = { Authorization: "Bearer " + session.token };
    const get = async path => {
      const result = await context.request.get(api + path, { headers });
      assert.equal(result.status(), 200, path);
      return result.json();
    };
    const [tracked] = (await get("/anime?q=Solo%20Leveling")).items.filter(row => row.title === "Solo Leveling");
    assert.ok(tracked);
    if (phase === "old") {
      await page.getByRole("button", { name: "Import watch list", exact: true }).click();
      await page.getByLabel("Anime Intelligence watch-list JSON").setInputFiles({
        name: "fictional.json", mimeType: "application/json",
        buffer: Buffer.from(JSON.stringify({version: 1, entries: [{animeId: tracked.id, watchStatus: "WATCHING", episodesWatched: i + 1}]})),
      });
      await page.getByRole("button", { name: "Preview import" }).click();
      await page.getByRole("button", { name: "Import new titles" }).click();
      await expect(page.getByText("Watch list imported. Added 1. Skipped 0 already in your library.")).toBeVisible();
    }
    const entries = (await get("/tracker")).items;
    assert.deepEqual(entries.map(row => [row.animeId,row.episodesWatched]), [[tracked.id,i + 1]]);
    assert.deepEqual((await get("/notifications")).items, []);
    if (i === 0) {
      const frieren = await get("/anime?q=Frieren&limit=100");
      const clover = await get("/anime?q=Black%20Clover&limit=100");
      assert.deepEqual([frieren.items.length, clover.items.length], added ? [3,2] : [0,0]);
      const search = page.getByPlaceholder("Search starter catalog…");
      await search.fill("Frieren");
      const secondSeason = page.getByRole("button", { name: "View catalog details Frieren: Beyond Journey's End Season 2", exact: true });
      if (added) {
        await secondSeason.click();
        const panel = page.getByRole("region", { name: "Catalog details Frieren: Beyond Journey's End Season 2", exact: true });
        await expect(panel.getByText(/2026 · 10 episodes/)).toBeVisible();
        const dates = panel.getByRole("region", { name: "Confirmed episode dates", exact: true });
        await expect(dates.getByRole("link", { name: "Release source", exact: true })).toHaveCount(10);
        let dateCount = 0;
        for (const title of [...frieren.items, ...clover.items]) {
          const d = await get("/anime/" + title.id + "/details");
          assert.deepEqual(d.episodes, []);
          dateCount += (d.confirmedEpisodeDates ?? []).length;
        }
        assert.equal(dateCount,17);
      } else {
        await expect(secondSeason).toHaveCount(0);
      }
    }
    await context.close();
  }
  console.log("Verified private tracker and broadcast catalog:", phase);
} finally {
  await browser.close();
}
