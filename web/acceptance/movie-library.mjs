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
  const view = async (i) => {
    const context = await browser.newContext();
    const page = await context.newPage();
    await page.goto(frontend);
    const [email, password] = accounts[i];
    await page.getByLabel("Email", { exact: true }).fill(email);
    await page.getByLabel("Password", { exact: true }).fill(password);
    const signedIn = page.waitForResponse(r => r.url() === api + "/auth/login" && r.request().method() === "POST");
    await page.getByRole("button", { name: "Sign in", exact: true }).click();
    const response = await signedIn;
    assert.equal(response.status(), 200);
    const { token } = await response.json();
    await expect(page.getByText(email, { exact: true })).toBeVisible();
    const library = page.getByRole("region", { name: "My Library", exact: true });
    const card = (name) => library.getByRole("article").filter({
      has: page.getByRole("heading", { name, exact: true }),
    });
    const getTracker = async () => {
      const result = await page.request.get(api + "/tracker", { headers: { Authorization: "Bearer " + token } });
      assert.equal(result.status(), 200);
      return (await result.json()).items;
    };
    return { context, page, library, card, getTracker };
  };
  const first = await view(0);
  assert.deepEqual(await first.getTracker(), []);
  const add = async (title) => {
    await first.page.getByPlaceholder("Search starter catalog…").fill(title);
    const details = first.page.getByRole("button", { name: "View catalog details " + title, exact: true });
    const result = first.page.locator("div.rounded-xl").filter({ has: details });
    await result.getByRole("button", { name: "Add", exact: true }).click();
    await expect(first.card(title)).toBeVisible();
  };
  await add("Spirited Away");
  await add("Solo Leveling");

  const film = first.card("Spirited Away");
  const television = first.card("Solo Leveling");
  await expect(film.getByText("Film · tracked by watch status", { exact: true })).toBeVisible();
  await expect(film.getByRole("button", { name: "+1 episode", exact: true })).toHaveCount(0);
  await expect(film.getByRole("button", { name: /Edit watched episodes/ })).toHaveCount(0);
  await film.getByRole("combobox").first().selectOption("COMPLETED");
  await film.getByLabel("Rating Spirited Away", { exact: true }).selectOption("4");
  await television.getByRole("button", { name: "+1 episode", exact: true }).click();
  await expect(television.getByText(/1\/12 episodes watched/)).toBeVisible();

  await first.library.getByRole("button", { name: "Edit multiple entries" }).click();
  const movieSelect = film.getByRole("checkbox", { name: "Select Spirited Away for bulk edit" });
  const tvSelect = television.getByRole("checkbox", { name: "Select Solo Leveling for bulk edit" });
  const advance = first.library.getByRole("button", { name: "Add one watched episode to selected" });
  await movieSelect.check();
  await tvSelect.check();
  await expect(advance).toBeDisabled();
  await movieSelect.uncheck();
  await expect(advance).toBeEnabled();

  const tracked = await first.getTracker();
  const movieEntry = tracked.find(x => x.title === "Spirited Away");
  const tvEntry = tracked.find(x => x.title === "Solo Leveling");
  assert.deepEqual([movieEntry.mediaType, movieEntry.watchStatus, movieEntry.episodesWatched, movieEntry.rating], ["MOVIE", "COMPLETED", 0, 4]);
  assert.deepEqual([tvEntry.mediaType, tvEntry.episodesWatched, tvEntry.totalEpisodes], ["TV", 1, 12]);

  const second = await view(1);
  assert.deepEqual(await second.getTracker(), []);
  await expect(second.card("Spirited Away")).toHaveCount(0);
  await first.context.close();
  await second.context.close();
  console.log("Movie status/rating saved with zero episodes; TV advances, bulk film progress is unavailable, and the second account remains empty.");
} finally {
  await browser.close();
}
