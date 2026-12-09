// Download from one disposable loopback preview and import into a second.
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { chromium, expect } from "@playwright/test";

const [sourceAccounts, targetAccounts, sourceWeb, sourceAPI, targetWeb, targetAPI] = process.argv.slice(2);
assert.ok(sourceAccounts && targetAccounts);
const loopback = port => {
  assert.match(port, /^\d{1,5}$/);
  return "http://127.0.0.1:" + port;
};
const exact = "Black Clover Season 2";
const browser = await chromium.launch({ executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH });
try {
  async function signIn(file, webPort, apiPort, index = 0) {
    const accounts = (await readFile(file, "utf8")).trim().split("\n").map(line => line.split(" "));
    assert.deepEqual(accounts.map(([email]) => email), ["preview@example.test", "preview-second@example.test"]);
    const context = await browser.newContext();
    const page = await context.newPage();
    const api = loopback(apiPort) + "/api/v1";
    const [email, password] = accounts[index];
    await page.goto(loopback(webPort));
    await page.getByLabel("Email", { exact: true }).fill(email);
    await page.getByLabel("Password", { exact: true }).fill(password);
    const received = page.waitForResponse(r => r.url() === api + "/auth/login" && r.request().method() === "POST");
    await page.getByRole("button", { name: "Sign in", exact: true }).click();
    const login = await received;
    assert.equal(login.status(), 200);
    const session = await login.json();
    assert.equal(session.user.emailVerified, true);
    const get = async path => {
      const r = await context.request.get(api + path, { headers: { Authorization: "Bearer " + session.token } });
      assert.equal(r.status(), 200, path);
      return r.json();
    };
    return { page, context, get };
  }
  async function upload(page, file) {
    const input = page.getByLabel("Anime Intelligence watch-list JSON");
    if (await input.count() === 0) await page.getByRole("button", { name: "Import watch list", exact: true }).click();
    await input.setInputFiles({name: "synthetic-watch-list.json", mimeType: "application/json", buffer: Buffer.from(JSON.stringify(file))});
  }
  async function download(page, label) {
    const pending = page.waitForEvent("download");
    await page.getByRole("button", { name: label, exact: true }).click();
    return JSON.parse(await readFile(await (await pending).path(), "utf8"));
  }

  const source = await signIn(sourceAccounts, sourceWeb, sourceAPI);
  const title = (await source.get("/anime?q=Black%20Clover")).items.find(row => row.title === exact);
  assert.ok(title);
  await upload(source.page, {version: 1, entries: [{animeId: title.id, watchStatus: "WATCHING", episodesWatched: 1, rating: 4}]});
  await source.page.getByRole("button", { name: "Import new titles", exact: true }).click();
  await expect(source.page.getByText("Watch list imported. Added 1. Skipped 0 already in your library.")).toBeVisible();
  const season = source.page.getByLabel("Season rating " + exact, { exact: true });
  const put = source.page.waitForResponse(r => r.url().endsWith("/season-rating") && r.request().method() === "PUT");
  await season.selectOption("2");
  assert.equal((await put).status(), 200);
  const data = await download(source.page, "Download watch list");
  assert.equal(data.version, 2);
  assert.deepEqual(data.entries.map(row => [row.animeId, row.episodesWatched, row.rating, row.seasonRating]), [
    [title.id, 1, 4, {score: 2, seasonNumber: 2, mediaType: "TV"}],
  ]);
  assert.equal(data.entries[0].notes, undefined);
  await source.page.getByText("Older file format", { exact: true }).click();
  const legacy = await download(source.page, "Download version 1 (no season ratings)");
  assert.equal(legacy.version, 1);
  assert.equal(legacy.entries[0].seasonRating, undefined);

  const target = await signIn(targetAccounts, targetWeb, targetAPI);
  const wrongPart = structuredClone(data);
  wrongPart.entries[0].seasonRating.partNumber = 1;
  await upload(target.page, wrongPart);
  await target.page.getByRole("button", { name: "Preview import", exact: true }).click();
  await expect(target.page.getByText("Entry 1 in your watch-list file contains a season rating whose season, part, or format does not match this catalog. No titles were added.")).toBeVisible();
  assert.deepEqual((await target.get("/tracker")).items, []);
  await upload(target.page, data);
  await target.page.getByRole("button", { name: "Preview import", exact: true }).click();
  await expect(target.page.getByText("Would add 1. Would skip 0 already in your library.")).toBeVisible();
  assert.deepEqual((await target.get("/tracker")).items, []);
  await target.page.getByRole("button", { name: "Import new titles", exact: true }).click();
  await expect(target.page.getByLabel("Rating " + exact, { exact: true })).toHaveValue("4");
  await expect(target.page.getByLabel("Season rating " + exact, { exact: true })).toHaveValue("2");
  const differentScore = structuredClone(data);
  differentScore.entries[0].seasonRating.score = 5;
  await upload(target.page, differentScore);
  await target.page.getByRole("button", { name: "Import new titles", exact: true }).click();
  await expect(target.page.getByText("Watch list imported. Added 0. Skipped 1 already in your library.")).toBeVisible();
  await expect(target.page.getByLabel("Season rating " + exact, { exact: true })).toHaveValue("2");
  assert.deepEqual((await target.get("/follows")).items, []);
  assert.deepEqual((await target.get("/notifications")).items, []);
  const second = await signIn(targetAccounts, targetWeb, targetAPI, 1);
  assert.deepEqual((await second.get("/tracker/export?version=2")).entries, []);
  console.log("Verified real download and restore: series 4/5, exact season 2/5, no overwrites or cross-account data.");
} finally {
  await browser.close();
}
