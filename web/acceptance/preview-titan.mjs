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
const base = "http://127.0.0.1:8080/api/v1";
const titles = ["Attack on Titan", "Attack on Titan Season 2", "Attack on Titan Season 3"];
const totals = [25, 12, 22];
const external = ["original-tv", "C16209", "C440816"];
const browser = await chromium.launch({ executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH });
try {
  const page = await browser.newPage();
  await page.goto("http://127.0.0.1:3000");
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
  assert.deepEqual(catalog.map(a => a.title).sort(), titles);
  const ids = titles.map(title => catalog.find(a => a.title === title).id);
  assert.equal(ids[0], "10000000-0000-4000-8000-000000000002");
  assert.equal(new Set(ids).size, 3);
  const library = page.getByRole("region", { name: "My Library", exact: true });
  for (const [i, title] of titles.entries()) {
    await page.getByPlaceholder("Search starter catalog…").fill("Attack on Titan");
    const detail = await get("/anime/" + ids[i] + "/details");
    assert.equal(detail.seasonNumber, i + 1);
    assert.equal(detail.partNumber, undefined);
    assert.equal(detail.anime.episodeCount, totals[i]);
    assert.equal(detail.anime.mediaType, "TV");
    assert.ok(detail.externalIds.some(x => x.provider === "offline-preview-titan" && x.externalId === external[i]));
    assert.deepEqual(detail.episodes, []);
    assert.equal(detail.confirmedEpisodeDates?.length ?? 0, 0);
    const button = page.getByRole("button", { name: "View catalog details " + title, exact: true });
    await button.click();
    const panel = page.getByRole("region", { name: "Catalog details " + title, exact: true });
    await expect(panel.getByRole("heading", { name: title, exact: true })).toBeVisible();
    await expect(panel.getByText(new RegExp(totals[i] + " episodes$"))).toBeVisible();
    if (i === 0) {
      await panel.getByRole("button", { name: "Browse linked titles" }).click();
      const linked = panel.getByRole("region", { name: "Linked titles for " + title });
      await expect(linked.getByRole("button", { name: /^View linked title:/ })).toHaveCount(3);
      const graph = await get("/anime/" + ids[0] + "/continuity");
      assert.deepEqual(graph.edges.map(e => [e.fromId,e.toId]).sort(), [[ids[0],ids[1]],[ids[1],ids[2]]].sort());
      assert.equal(graph.truncated, false);
    }
    await panel.getByRole("button", { name: "Close catalog details" }).click();
    const row = page.locator("div.rounded-xl").filter({ has: button }).filter({ has: page.getByRole("button", { name: "Add", exact: true }) });
    await row.getByRole("button", { name: "Add", exact: true }).click();
    await expect(library.getByRole("button", { name: "View catalog details " + title, exact: true })).toBeVisible();
  }
  const entries = (await get("/tracker")).items;
  assert.deepEqual(entries.map(e => [e.animeId, e.totalEpisodes]).sort(), ids.map((id,i) => [id,totals[i]]).sort());
  assert.equal(new Set(entries.map(e => e.id)).size, 3);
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
console.log("Three library entries, 25/12/22 regular episodes, two continuity edges, zero schedule, event, notice or delivery rows.");
