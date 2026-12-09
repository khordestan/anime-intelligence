// Use a fresh loopback preview. Both requests and browser sessions are signed out.
import assert from "node:assert/strict";
import { chromium, expect } from "@playwright/test";

function loopback(port) {
  assert.match(port, /^\d{1,5}$/);
  return "http://127.0.0.1:" + port;
}
const dashboard = loopback(process.argv[2] ?? "3000");
const api = loopback(process.argv[3] ?? "8080") + "/api/v1";
const inside = "power.leveling_in_game";
const outside = "power.leveling_outside_game";
const broad = "power.leveling_system";
const both = "لول‌آپش خارج از بازیه یا داخل بازی؟";
const questions = [
  ["Does this have in-game progression?", [inside]],
  ["Does this have leveling outside a game?", [outside]],
  [both, [outside, inside]],
  ["سیستم لول‌آپ داره؟", [broad]],
];
const cases = [
  ["Infinite Dendrogram", "offline-preview-leveling-cases", "infinite-dendrogram-tv", 1, [inside, broad]],
  ["Is It Wrong to Try to Pick Up Girls in a Dungeon?", "editorial-setting-s1", "danmachi-s1", 1, [outside, broad]],
  ["Log Horizon", "offline-preview-leveling-cases", "log-horizon-s1", 1, []],
  ["Shangri-La Frontier", "editorial-progression-sample", "shangri-la-frontier-s1", 1, [inside, broad]],
  ["Shangri-La Frontier Season 2", "offline-preview-progression-continuations", "shangri-la-frontier-s2", 2, []],
];
const browser = await chromium.launch({ executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH });
try {
  const page = await browser.newPage();
  for (const [title, provider, externalId, season, positive] of cases) {
    await page.goto(dashboard);
    await page.getByPlaceholder("Search starter catalog…").fill(title);
    const search = await page.request.get(api + "/anime", { params: { q: title } });
    assert.equal(search.status(), 200);
    const exact = (await search.json()).items.filter(a => a.title === title);
    assert.equal(exact.length, 1);
    const id = exact[0].id;
    const res = await page.request.get(api + "/anime/" + id + "/details");
    assert.equal(res.status(), 200);
    const details = await res.json();
    assert.equal(details.seasonNumber, season);
    assert.ok(details.externalIds.some(x => x.provider === provider && x.externalId === externalId));
    for (const [question, requested] of questions) {
      const response = await page.request.post(api + "/analysis/catalog", { data: { question, animeIds: [id] } });
      assert.equal(response.status(), 200);
      const result = await response.json();
      assert.equal(result.topicMatched, true);
      assert.deepEqual(result.items.map(x => x.animeId), [id]);
      const [fact] = result.items[0].evidence;
      assert.equal(fact.field, "curatedFeatures");
      assert.deepEqual(fact.requestedCuratedFeatures.map(x => x.key), requested);
      assert.deepEqual((fact.curatedFeatures ?? []).map(x => x.key), requested.filter(k => positive.includes(k)));
    }
    await page.getByRole("button", { name: "View catalog details " + title, exact: true }).click();
    await page.getByText("Ask about catalog facts", { exact: true }).click();
    await page.getByLabel("Question about this title").fill(both);
    await page.getByRole("button", { name: "Show evidence" }).click();
    const region = page.getByRole("region", { name: "Catalog evidence" });
    for (const [key, label] of [[inside, "In-game progression"], [outside, "Leveling outside a game"]]) {
      const outcome = positive.includes(key) ? "Reviewed ·" : "No positive review shown (unknown)";
      await expect(region.getByText(label + " · " + outcome, { exact: false })).toBeVisible();
    }
    console.log("Verified exact installment:", title);
  }
} finally {
  await browser.close();
}
