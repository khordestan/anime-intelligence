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
  for (const title of ["86 Eighty-Six", "Code Geass: Lelouch of the Rebellion", "Code Geass: Lelouch of the Rebellion R2", "Cowboy Bebop", "Neon Genesis Evangelion"]) {
    await expect(details(title)).toBeVisible();
  }
  await expect(details("Mob Psycho 100")).toHaveCount(0);

  const format = page.getByLabel("Catalog format", { exact: true });
  const special = "Hajime no Ippo: Champion Road";
  const television = ["Hajime no Ippo: The Fighting!", "Hajime no Ippo: New Challenger", "Hajime no Ippo: Rising", "Hikaru no Go"];
  await genre.fill("Sports");
  await format.selectOption("TV");
  await apply.click();
  for (const title of television) await expect(details(title)).toBeVisible();
  await expect(details(special)).toHaveCount(0);

  await format.selectOption("SPECIAL");
  await apply.click();
  await expect(details(special)).toBeVisible();
  for (const title of television) await expect(details(title)).toHaveCount(0);
  await details(special).click();
  const championRoad = page.getByRole("region", { name: "Catalog details " + special, exact: true });
  await expect(championRoad.getByText("Genres: Sports", { exact: true })).toBeVisible();
  await expect(championRoad.getByRole("link", { name: "Release source", exact: true }))
    .toHaveAttribute("href", "https://www.ntv.co.jp/ippo_championroad/");
  await championRoad.getByRole("button", { name: "Close catalog details", exact: true }).click();
  await format.selectOption("");

  await genre.fill("Fantasy");
  await style.fill("Leveling outside a game");
  await apply.click();
  for (const title of ["Solo Leveling", "Is It Wrong to Try to Pick Up Girls in a Dungeon?"]) {
    await expect(details(title)).toBeVisible();
  }
  await expect(details("Wistoria: Wand and Sword")).toHaveCount(0);
  await expect(details("Solo Leveling Season 2: Arise from the Shadow")).toBeVisible();
  await details("Solo Leveling").click();
  const panel = page.getByRole("region", { name: "Catalog details Solo Leveling", exact: true });
  await expect(panel.getByText("Genres: Action, Fantasy", { exact: true })).toBeVisible();
  await expect(panel.getByRole("link", { name: "Style source: Leveling outside a game", exact: true })).toBeVisible();

  const sequel = await page.request.get(api + "/anime", { params: { q: "Solo Leveling Season 2" } });
  assert.equal(sequel.status(), 200);
  const items = (await sequel.json()).items.filter(item => item.title === "Solo Leveling Season 2: Arise from the Shadow");
  assert.equal(items.length, 1);
  const response = await page.request.get(api + "/anime/" + items[0].id + "/details");
  assert.equal(response.status(), 200);
  const edition = await response.json();
  assert.deepEqual(edition.genres, ["Action", "Fantasy"]);
  assert.equal(edition.anime.episodeCount, 13);
  await genre.fill("Comedy");
  await style.fill("Overpowered protagonist");
  await apply.click();
  const reviewed = [
    ["Mashle: Magic and Muscles", "https://mashleanime.com/1st/character/"],
    ["Mob Psycho 100", "https://mobpsycho100.com/1st/special/officialcomment01.html"],
  ];
  for (const [title, source] of reviewed) {
    await expect(details(title)).toBeVisible();
    await details(title).click();
    const edition = page.getByRole("region", { name: "Catalog details " + title, exact: true });
    await expect(edition.getByRole("link", { name: "Style source: Overpowered protagonist", exact: true })).toHaveAttribute("href", source);
    await edition.getByRole("button", { name: "Close catalog details", exact: true }).click();
  }
  await expect(details("Mob Psycho 100 II")).toHaveCount(0);
  await expect(details("Little Witch Academia")).toHaveCount(0);

  await genre.fill("");
  await apply.click();
  await details("One-Punch Man Season 2").click();
  const punch = page.getByRole("region", { name: "Catalog details One-Punch Man Season 2", exact: true });
  await expect(punch.getByRole("link", { name: "Style source: Overpowered protagonist", exact: true })).toHaveAttribute("href",
    "https://www.viz.com/anime/tv-show/one-punch-man-video/video-unit/44");
  await punch.getByRole("button", { name: "Close catalog details", exact: true }).click();

  await style.fill("Dungeon exploration");
  await apply.click();
  await expect(details("Delicious in Dungeon")).toBeVisible();
  await expect(details("Frieren: Beyond Journey's End")).toHaveCount(0);
  await genre.fill("Romance");
  await style.fill("");
  await format.selectOption("TV");
  await apply.click();
  await expect(details("Clannad")).toBeVisible();
  await details("Clannad: After Story").click();
  const after = page.getByRole("region", { name: "Catalog details Clannad: After Story", exact: true });
  await expect(after.getByText("Season 2", { exact: true })).toBeVisible();
  await expect(after.getByText(/22 episodes$/)).toBeVisible();
  await expect(after.getByText("Genres: Drama, Romance", { exact: true })).toBeVisible();
  await after.getByRole("button", { name: /^View prequel: Clannad · TV/ }).click();
  const original = page.getByRole("region", { name: "Catalog details Clannad", exact: true });
  await expect(original.getByText("Season 1", { exact: true })).toBeVisible();
  await expect(original.getByText(/22 episodes$/)).toBeVisible();
  await original.getByRole("button", { name: "Close catalog details", exact: true }).click();
  await genre.fill("Fantasy");
  await format.selectOption("");
  await page.getByPlaceholder("Search starter catalog…").fill("Dorohedoro");
  await apply.click();
  await expect(details("Dorohedoro")).toBeVisible();
  await expect(details("Dorohedoro Season 2")).toBeVisible();
  await expect(details("Dorohedoro Season 3")).toHaveCount(0);

  await page.getByPlaceholder("Search starter catalog…").fill("Shangri-La Frontier");
  await genre.fill("Action");
  await style.fill("In-game progression");
  await apply.click();
  await expect(details("Shangri-La Frontier Season 2")).toBeVisible();
  await expect(details("Shangri-La Frontier Season 3")).toHaveCount(0);
  await details("Shangri-La Frontier Season 2").click();
  const shangri = page.getByRole("region", { name: "Catalog details Shangri-La Frontier Season 2", exact: true });
  await expect(shangri.getByText("Genres: Action", { exact: true })).toBeVisible();
  await expect(shangri.getByRole("link", { name: "Style source: In-game progression", exact: true }))
    .toHaveAttribute("href", "https://anime.shangrilafrontier.com/1st2nd/story/ep30/");
  console.log("Verified genre suggestions, TV/special separation, combined genre/style, citation links, Dorohedoro TV/ONA without future inheritance, and exact Shangri-La Frontier S2.");
} finally {
  await browser.close();
}
