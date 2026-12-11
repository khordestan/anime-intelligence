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
  ["Solo Leveling", "editorial-progression-sample", "solo-leveling-s1", 1, [outside, broad]],
  ["Shangri-La Frontier Season 2", "offline-preview-progression-continuations", "shangri-la-frontier-s2", 2, [inside, broad]],
  ["Solo Leveling Season 2: Arise from the Shadow", "offline-preview-progression-continuations", "solo-leveling-s2", 2, [outside, broad]],
  ["BOFURI: I Don't Want to Get Hurt, so I'll Max Out My Defense. Season 2", "offline-preview-progression-continuations", "bofuri-s2", 2, [inside, broad]],
  ["The Rising of the Shield Hero Season 2", "offline-preview-progression-continuations", "shield-hero-s2", 2, [outside, broad]],
  ["The Rising of the Shield Hero Season 3", "offline-preview-progression-continuations", "shield-hero-s3", 3, []],
  ["Shangri-La Frontier Season 3", "offline-preview-progression-continuations", "shangri-la-frontier-s3", 3, []],
  ["Sword Art Online the Movie: Ordinal Scale", "offline-preview-reviewed-sword-art-online", "ordinal-scale", undefined, [inside, broad]],
  ["Sword Art Online the Movie: Progressive - Aria of a Starless Night", "offline-preview-reviewed-sword-art-online", "aria", undefined, []],
  ["Sword Art Online: Alicization - War of Underworld", "offline-preview-reviewed-sword-art-online", "war-of-underworld", 3, []],
];
const sourceByKey = new Map([
  ["infinite-dendrogram-tv", "https://dendro-anime.jp/special/words/"],
  ["danmachi-s1", "https://danmachi.com/danmachi/special/index.html"],
  ["shangri-la-frontier-s1", "https://anime.shangrilafrontier.com/1st2nd/en/"],
  ["shangri-la-frontier-s2", "https://anime.shangrilafrontier.com/1st2nd/story/ep30/"],
  ["solo-leveling-s1", "https://sololeveling-anime.net/1st/character/"],
  ["solo-leveling-s2", "https://www.aniplex.co.jp/lineup/sololeveling-2/story/"],
  ["bofuri-s2", "https://bofuri.jp/story/episode.html"],
  ["shield-hero-s2", "https://shieldhero-anime.jp/2nd/"],
  ["ordinal-scale", "https://sao-movie.net/sp/story/ordinal-scale.html"],
]);
const browser = await chromium.launch({ executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH });
try {
  const page = await browser.newPage();
  await page.goto(dashboard);
  await page.getByRole("button", { name: "Catalog filters", exact: true }).click();
  const style = page.getByLabel("Reviewed style", { exact: true });
  const apply = page.getByRole("button", { name: "Apply catalog filters", exact: true });
  const titleButton = name => page.getByRole("button", { name: "View catalog details " + name, exact: true });
  const solo = titleButton("Solo Leveling Season 2: Arise from the Shadow");
  const shangri = titleButton("Shangri-La Frontier Season 2");
  await style.fill("Leveling outside a game");
  await apply.click();
  await expect(solo).toBeVisible();
  await expect(shangri).toHaveCount(0);
  const bofuri = titleButton("BOFURI: I Don't Want to Get Hurt, so I'll Max Out My Defense. Season 2");
  const shield = titleButton("The Rising of the Shield Hero Season 2");
  await expect(shield).toBeVisible();
  await expect(bofuri).toHaveCount(0);
  await style.fill("In-game progression");
  await apply.click();
  await expect(shangri).toBeVisible();
  await expect(solo).toHaveCount(0);
  await expect(bofuri).toBeVisible();
  await expect(shield).toHaveCount(0);
  await expect(titleButton("Shangri-La Frontier Season 3")).toHaveCount(0);
  // The focused franchise query avoids first-page rank and checks the
  // public filter for the reviewed film and the unreviewed alternate.
  const movie = titleButton("Sword Art Online the Movie: Ordinal Scale");
  const alternate = titleButton("Sword Art Online the Movie: Progressive - Aria of a Starless Night");
  await page.getByPlaceholder("Search starter catalog…").fill("Sword Art Online");
  await expect(movie).toBeVisible();
  await expect(alternate).toHaveCount(0);
  await style.fill("Leveling outside a game");
  await apply.click();
  await expect(page.getByText("No matching anime.", { exact: true })).toBeVisible();
  await expect(movie).toHaveCount(0);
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
    for (const feature of details.curatedFeatures ?? []) {
      if (positive.includes(feature.key)) assert.equal(feature.publicReference, sourceByKey.get(externalId));
    }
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
      for (const feature of fact.curatedFeatures ?? []) {
        assert.equal(feature.publicReference, sourceByKey.get(externalId));
      }
    }
    await page.getByRole("button", { name: "View catalog details " + title, exact: true }).click();
    const detailsPanel = page.getByRole("region", { name: "Catalog details " + title, exact: true });
    const detailsLinks = detailsPanel.getByRole("link", { name: /^Style source: / });
    await expect(detailsLinks).toHaveCount(positive.length);
    for (const link of await detailsLinks.all()) await expect(link).toHaveAttribute("href", sourceByKey.get(externalId));
    await page.getByText("Ask about catalog facts", { exact: true }).click();
    await page.getByLabel("Question about this title").fill(both);
    await page.getByRole("button", { name: "Show evidence" }).click();
    const region = page.getByRole("region", { name: "Catalog evidence" });
    for (const [key, label] of [[inside, "In-game progression"], [outside, "Leveling outside a game"]]) {
      const outcome = positive.includes(key) ? "Reviewed ·" : "No positive review shown (unknown)";
      await expect(region.getByText(label + " · " + outcome, { exact: false })).toBeVisible();
      const cite = region.getByRole("link", { name: "Style source: " + label, exact: true });
      if (positive.includes(key)) {
        await expect(cite).toHaveAttribute("href", sourceByKey.get(externalId));
        await expect(cite).toHaveAttribute("rel", "noopener noreferrer");
      } else {
        await expect(cite).toHaveCount(0);
      }
    }
    console.log("Verified exact installment:", title);
  }
} finally {
  await browser.close();
}
