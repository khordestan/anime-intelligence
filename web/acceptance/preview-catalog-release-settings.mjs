import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { chromium, expect } from "@playwright/test";

const [accountFile, dashboardPort = "3000", apiPort = "8080"] = process.argv.slice(2);
assert.ok(accountFile, "Supply the synthetic accounts file from a new local rehearsal.");
const loopback = (port) => {
  assert.match(port, /^\d{1,5}$/);
  return "http://127.0.0.1:" + port;
};
const frontend = loopback(dashboardPort);
const api = loopback(apiPort) + "/api/v1";
const accounts = (await readFile(accountFile, "utf8")).trim().split("\n").map(line => line.split(" "));
assert.deepEqual(accounts.map(([email]) => email), ["preview@example.test", "preview-second@example.test"]);

const browser = await chromium.launch({ executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH });
try {
  const film = "Kaiju No. 8 Final Chapter";
  const scope = "Release scope " + film;
  const track = "Release track " + film;
  const entry = async (page) => {
    const catalog = page.getByRole("region", { name: "Catalog", exact: true });
    await catalog.getByPlaceholder("Search starter catalog…").fill("Kaiju No. 8");
    await catalog.getByRole("button", { name: "View catalog details Kaiju No. 8 Season 2", exact: true }).click();
    const tv = catalog.getByRole("region", { name: "Catalog details Kaiju No. 8 Season 2", exact: true });
    const matches = await page.request.get(api + "/anime", { params: { q: film, mediaType: "MOVIE" } });
    assert.equal(matches.status(), 200);
    const exact = (await matches.json()).items.filter(item => item.title === film);
    assert.equal(exact.length, 1);
    const details = page.waitForResponse(r => r.url() === api + "/anime/" + exact[0].id + "/details");
    await tv.getByRole("button", { name: /^View sequel: Kaiju No\. 8 Final Chapter/ }).click();
    const response = await details;
    assert.equal(response.status(), 200);
    const { anime } = await response.json();
    assert.equal(anime.title, film);
    assert.equal(anime.mediaType, "MOVIE");
    const filmDetails = catalog.getByRole("region", { name: "Catalog details " + film, exact: true });
    await expect(filmDetails.getByText(/2027 · Year only · Unconfirmed/)).toBeVisible();
    return { anime, button: filmDetails.getByRole("button", { name: "Open catalog release settings for " + film, exact: true }) };
  };
  const page = await browser.newPage();
  await page.goto(frontend);
  await expect(page.getByRole("button", { name: "Sign in", exact: true })).toBeVisible();
  const anonymous = await entry(page);
  await expect(anonymous.button).toHaveCount(0);

  const asOwner = async (n) => {
    const context = await browser.newContext();
    const page = await context.newPage();
    await page.goto(frontend);
    const [email, password] = accounts[n];
    await page.getByLabel("Email", { exact: true }).fill(email);
    await page.getByLabel("Password", { exact: true }).fill(password);
    const signedIn = page.waitForResponse(r => r.url() === api + "/auth/login" && r.request().method() === "POST");
    await page.getByRole("button", { name: "Sign in", exact: true }).click();
    const response = await signedIn;
    assert.equal(response.status(), 200);
    const { token } = await response.json();
    await expect(page.getByText(email, { exact: true })).toBeVisible();
    const items = async (path) => {
      const result = await page.request.get(api + path, { headers: { Authorization: "Bearer " + token } });
      assert.equal(result.status(), 200);
      return (await result.json()).items;
    };
    return { page, context, items };
  };
  const first = await asOwner(0);
  assert.deepEqual(await first.items("/tracker"), []);
  assert.deepEqual(await first.items("/follows"), []);
  const details = await entry(first.page);
  const panel = first.page.getByRole("region", { name: "Release alerts", exact: true });
  const row = panel.getByRole("listitem").filter({ has: first.page.getByLabel(track, { exact: true }) });
  const follow = panel.getByRole("button", { name: "Follow releases " + film, exact: true });
  const writes = [];
  first.page.on("request", r => {
    if (r.url().startsWith(api) && ["POST", "PUT", "DELETE", "PATCH"].includes(r.method())) {
      writes.push([r.method(), r.url().slice(api.length)]);
    }
  });
  await details.button.click();
  await expect(row).toBeFocused();
  await expect(follow).toBeVisible();
  assert.deepEqual(await first.items("/follows"), []);
  assert.deepEqual(writes, []);
  await panel.getByLabel(scope, { exact: true }).selectOption({ label: "Only this title" });
  await panel.getByLabel(track, { exact: true }).selectOption("DUB");
  await follow.click();
  await expect(panel.getByRole("button", { name: "Stop alerts " + film, exact: true })).toBeVisible();
  const saved = await first.items("/follows");
  assert.deepEqual(saved.map(({animeId, title, track, scope, scheduleNotices}) => [animeId, title, track, scope, scheduleNotices]),
    [[details.anime.id, film, "DUB", "ANIME", false]]);
  assert.deepEqual(await first.items("/tracker"), []);
  assert.deepEqual(writes, [["PUT", "/follows/" + details.anime.id]]);
  await panel.getByRole("button", { name: "Hide release alerts", exact: true }).click();
  await details.button.click();
  await expect(row).toBeFocused();
  await expect(panel.getByLabel(track, { exact: true })).toHaveValue("DUB");
  assert.deepEqual(writes, [["PUT", "/follows/" + details.anime.id]]);

  const second = await asOwner(1);
  assert.deepEqual(await second.items("/follows"), []);
  assert.deepEqual(await second.items("/tracker"), []);
  const secondDetails = await entry(second.page);
  await secondDetails.button.click();
  const secondPanel = second.page.getByRole("region", { name: "Release alerts", exact: true });
  await expect(secondPanel.getByRole("button", { name: "Follow releases " + film, exact: true })).toBeVisible();
  await expect(secondPanel.getByLabel(track, { exact: true })).toHaveValue("SUB");
  assert.deepEqual(await second.items("/follows"), []);
  assert.deepEqual(await first.items("/notifications"), []);
  assert.deepEqual(await second.items("/notifications"), []);
  await first.context.close();
  await second.context.close();
  console.log("Exact film follow saved only on explicit opt-in; catalog details did not change either watch list, other account or notice inbox.");
} finally {
  await browser.close();
}
