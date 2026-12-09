// Run against a newly started, private synthetic rehearsal. See preview-titan/README.md.
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { readFile } from "node:fs/promises";
import { join } from "node:path";
import { chromium, expect } from "@playwright/test";

const state = process.argv[2];
assert.ok(state, "pass the fresh rehearsal's state directory");
const [email, password] = (await readFile(join(state, "synthetic-accounts.txt"), "utf8")).split("\n")[0].split(" ");
assert.equal(email, "preview@example.test");
const loopback = port => {
  assert.match(port, /^\d{1,5}$/);
  return "http://127.0.0.1:" + port;
};
const ui = loopback(process.argv[3] ?? "3000");
const base = loopback(process.argv[4] ?? "8080") + "/api/v1";
const cases = [
  ["Attack on Titan", 25, "TV", 1, undefined, "original-tv"],
  ["Attack on Titan Season 2", 12, "TV", 2, undefined, "C16209"],
  ["Attack on Titan Season 3", 22, "TV", 3, undefined, "C440816"],
  ["Attack on Titan The Final Season Part 1", 16, "TV", 4, 1, "final-part-1"],
  ["Attack on Titan The Final Season Part 2", 12, "TV", 4, 2, "final-part-2"],
  ["Attack on Titan: The Final Chapters", 2, "SPECIAL", 4, undefined, "final-chapters-specials"],
  ["Attack on Titan: The Last Attack", undefined, "MOVIE", undefined, undefined, "last-attack-film"],
];
const titles = cases.map(([title]) => title);
const browser = await chromium.launch({ executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH });
try {
  const page = await browser.newPage();
  await page.goto(ui);
  await page.getByLabel("Email", { exact: true }).fill(email);
  await page.getByLabel("Password", { exact: true }).fill(password);
  const login = page.waitForResponse(r => r.url() === base + "/auth/login" && r.request().method() === "POST");
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  const session = await (await login).json();
  assert.equal(session.user.emailVerified, true);
  await expect(page.getByText(email, { exact: true })).toBeVisible();
  async function get(path) {
    const res = await page.request.get(base + path, { headers: { Authorization: "Bearer " + session.token } });
    assert.equal(res.status(), 200);
    return res.json();
  }
  assert.deepEqual((await get("/tracker")).items, [], "requires an empty synthetic account");
  const catalog = (await get("/anime?q=Attack%20on%20Titan")).items;
  assert.deepEqual(catalog.map(a => a.title).sort(), titles.toSorted());
  const ids = titles.map(title => catalog.find(a => a.title === title).id);
  assert.equal(ids[0], "10000000-0000-4000-8000-000000000002");
  assert.equal(new Set(ids).size, cases.length);
  const library = page.getByRole("region", { name: "My Library", exact: true });
  for (const [i, [title, total, format, season, part, external]] of cases.entries()) {
    await page.getByPlaceholder("Search starter catalog…").fill("Attack on Titan");
    const detail = await get("/anime/" + ids[i] + "/details");
    assert.equal(detail.seasonNumber, season);
    assert.equal(detail.partNumber, part);
    assert.equal(detail.anime.episodeCount, total);
    assert.equal(detail.anime.mediaType, format);
    assert.ok(detail.externalIds.some(x => x.provider === (i < 3 ? "offline-preview-titan" : "offline-preview-titan-final") && x.externalId === external));
    assert.deepEqual(detail.episodes, []);
    assert.deepEqual((detail.confirmedEpisodeDates ?? []).map(d => d.date), format === "SPECIAL" ? ["2023-03-04", "2023-11-05"] : []);
    const button = page.getByRole("button", { name: "View catalog details " + title, exact: true });
    await button.click();
    const panel = page.getByRole("region", { name: "Catalog details " + title, exact: true });
    await expect(panel.getByRole("heading", { name: title, exact: true })).toBeVisible();
    if (format === "MOVIE") {
      await expect(panel.getByText("No episode total is recorded for this film.", { exact: false })).toBeVisible();
      await expect(panel.getByRole("button", { name: /^View alternative: Attack on Titan: The Final Chapters/ })).toBeVisible();
      await expect(panel.getByRole("button", { name: /^View sequel:/ })).toHaveCount(0);
    } else {
      await expect(panel.getByText(new RegExp(total + " episodes$"))).toBeVisible();
    }
    if (format === "SPECIAL") {
      const dates = panel.getByRole("region", { name: "Confirmed episode dates", exact: true });
      await expect(dates.getByText("2023-03-04", { exact: true })).toBeVisible();
      await expect(dates.getByText("2023-11-05", { exact: true })).toBeVisible();
      await expect(dates.getByRole("link", { name: "Release source", exact: true })).toHaveCount(2);
      await expect(panel.getByRole("button", { name: /^View alternative: Attack on Titan: The Last Attack/ })).toBeVisible();
    }
    if (i === 0) {
      await panel.getByRole("button", { name: "Browse linked titles" }).click();
      const linked = panel.getByRole("region", { name: "Linked titles for " + title });
      await expect(linked.getByRole("button", { name: /^View linked title:/ })).toHaveCount(6);
      const graph = await get("/anime/" + ids[0] + "/continuity");
      assert.deepEqual(graph.edges.map(e => [e.fromId, e.toId]).sort(), ids.slice(0, 5).map((id, j) => [id, ids[j+1]]).sort());
      assert.equal(graph.truncated, false);
    }
    await panel.getByRole("button", { name: "Close catalog details" }).click();
    const row = page.locator("div.rounded-xl").filter({ has: button }).filter({ has: page.getByRole("button", { name: "Add", exact: true }) });
    await row.getByRole("button", { name: "Add", exact: true }).click();
    const entry = library.getByRole("article").filter({ has: page.getByRole("heading", { name: title, exact: true }) });
    await expect(entry).toBeVisible();
    if (format === "MOVIE") {
      await entry.getByRole("combobox").first().selectOption("COMPLETED");
      await expect(entry.getByText("Film · tracked by watch status", { exact: true })).toBeVisible();
      await expect(entry.getByRole("button", { name: "+1 episode", exact: true })).toHaveCount(0);
    } else if (i >= 3) {
      await entry.getByRole("button", { name: "+1 episode", exact: true }).click();
      await expect(entry.getByText("1/" + total + " episodes watched", { exact: true })).toBeVisible();
    }
  }
  const entries = (await get("/tracker")).items;
  assert.deepEqual(entries.map(e => [e.animeId, e.totalEpisodes]).sort(), ids.map((id,i) => [id, cases[i][1]]).sort());
  assert.equal(new Set(entries.map(e => e.id)).size, cases.length);
  assert.deepEqual((await get("/notifications")).items, []);
} finally {
  await browser.close();
}

const { Admin } = JSON.parse(await readFile(join(state, ".anime-intelligence-rehearsal-v1"), "utf8"));
const port = (await readFile(join(state, "pgdata/postmaster.pid"), "utf8")).split("\n")[3];
const counts = execFileSync("psql", ["-XAt", "-h", "127.0.0.1", "-p", port, "-U", "preview_admin", "-d", "postgres", "-c",
  "SELECT (SELECT count(*) FROM airing_schedule),(SELECT count(*) FROM domain_events),(SELECT count(*) FROM notifications),(SELECT count(*) FROM release_email_jobs)"],
  { encoding: "utf8", env: { PATH: process.env.PATH, PGPASSWORD: Admin, PGOPTIONS: "-c default_transaction_read_only=on" } }).trim();
assert.equal(counts, "0|0|0|0");
console.log("Seven distinct library entries; 16/12 regular final parts, two dated specials, one theatrical alternative, and no alert side effects.");
