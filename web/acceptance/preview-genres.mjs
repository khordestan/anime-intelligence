import assert from "node:assert/strict";
import { chromium, expect } from "@playwright/test";

function loopback(port) {
  assert.match(port, /^\d{1,5}$/);
  return "http://127.0.0.1:" + port;
}
const dashboard = loopback(process.argv[2] ?? "3000");
const api = loopback(process.argv[3] ?? "8080") + "/api/v1";
const browser = await chromium.launch({ executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH });
try {
  const page = await browser.newPage();
  await page.goto(dashboard);
  await page.getByRole("button", { name: "Catalog filters", exact: true }).click();
  const genre = page.getByLabel("Source genre", { exact: true });
  const style = page.getByLabel("Reviewed style", { exact: true });
  const apply = page.getByRole("button", { name: "Apply catalog filters", exact: true });
  const details = (title) => page.getByRole("button", { name: "View catalog details " + title, exact: true });

  await page.getByRole("button", { name: "Find genres labels", exact: true }).click();
  await page.getByRole("button", { name: "Comedy", exact: true }).click();
  await expect(genre).toHaveValue("Comedy");
  await apply.click();
  for (const title of ["Delicious in Dungeon", "Mashle: Magic and Muscles", "Mob Psycho 100"]) {
    await expect(details(title)).toBeVisible();
  }
  await expect(details("Mob Psycho 100 II")).toHaveCount(0);

  await genre.fill("Sci-Fi");
  await apply.click();
  await expect(details("Code Geass: Lelouch of the Rebellion")).toBeVisible();
  await expect(details("Mob Psycho 100")).toHaveCount(0);

  await genre.fill("Fantasy");
  await style.fill("Leveling outside a game");
  await apply.click();
  for (const title of ["Solo Leveling", "Is It Wrong to Try to Pick Up Girls in a Dungeon?"]) {
    await expect(details(title)).toBeVisible();
  }
  await expect(details("Wistoria: Wand and Sword")).toHaveCount(0);
  await expect(details("Solo Leveling Season 2: Arise from the Shadow")).toHaveCount(0);
  await details("Solo Leveling").click();
  const panel = page.getByRole("region", { name: "Catalog details Solo Leveling", exact: true });
  await expect(panel.getByText("Genres: Action, Fantasy", { exact: true })).toBeVisible();
  await expect(panel.getByText("Leveling outside a game", { exact: true })).toBeVisible();

  const sequel = await page.request.get(api + "/anime", { params: { q: "Solo Leveling Season 2" } });
  assert.equal(sequel.status(), 200);
  const items = (await sequel.json()).items.filter(item => item.title === "Solo Leveling Season 2: Arise from the Shadow");
  assert.equal(items.length, 1);
  const response = await page.request.get(api + "/anime/" + items[0].id + "/details");
  assert.equal(response.status(), 200);
  const edition = await response.json();
  assert.deepEqual(edition.genres, []);
  assert.equal(edition.anime.episodeCount, 13);
  console.log("Verified genre suggestions, Comedy/Sci-Fi contrast, genre + reviewed style, and unchanged unknown sequel.");
} finally {
  await browser.close();
}
