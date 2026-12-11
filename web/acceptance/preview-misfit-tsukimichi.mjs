import assert from "node:assert/strict";
import { chromium, expect } from "@playwright/test";

const [dashboardPort = "3000", apiPort = "8080", ...extra] = process.argv.slice(2);
assert.equal(extra.length, 0, "Use only the dashboard and API ports of a local preview.");
function loopback(port) {
  assert.match(port, /^[1-9][0-9]{3,4}$/);
  assert.ok(Number(port) > 1023 && Number(port) < 65536);
  return "http://127.0.0.1:" + port;
}
const ui = loopback(dashboardPort);
const api = loopback(apiPort);
assert.notEqual(ui, api);
const browser = await chromium.launch({ executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH });
try {
  const page = await browser.newPage({ serviceWorkers: "block" });
  const blocked = [];
  await page.route("**/*", route => {
    const req = route.request();
    const { origin, pathname } = new URL(req.url());
    if (req.method() === "GET" && !req.headers().authorization &&
      (origin === ui || (origin === api && (pathname === "/api/v1" || pathname.startsWith("/api/v1/anime"))))) {
      return route.continue();
    }
    blocked.push(req.method());
    return route.abort();
  });
  await page.goto(ui);
  await expect(page.getByRole("complementary", { name: /^(Disposable local preview|Retained local rehearsal)$/ })).toBeVisible();
  const catalog = page.getByRole("region", { name: "Catalog", exact: true });
  const search = catalog.getByPlaceholder("Search starter catalog…");
  const panel = name => catalog.getByRole("region", { name: "Catalog details " + name, exact: true });
  const open = name => catalog.getByRole("button", { name: "View catalog details " + name, exact: true }).click();
  const sequel = (from, to) => panel(from).getByRole("button", { name: "View sequel: " + to, exact: false }).click();
  const noSchedule = details =>
    expect(details.getByText("No episode schedule is available.", { exact: true })).toBeVisible();
  const citedCount = async (name, year, count, source) => {
    const details = panel(name);
    await expect(details.getByText(new RegExp(year + " · " + count + " episodes"))).toBeVisible();
    await expect(details.getByRole("link", { name: /Episode total source/ })).toHaveAttribute("href", source);
    await noSchedule(details);
  };

  const misfit = "The Misfit of Demon King Academy";
  const first = misfit + " Season 2 Part 1", second = misfit + " Season 2 Part 2";
  const numbering = "The official Season 2 episodes 13–24 are episodes 1–12 in this part’s tracker.";
  await search.fill("Maou Gakuin no Futekigousha");
  await open(misfit);
  await citedCount(misfit, 2020, 13, "https://www.aniplex.co.jp/lineup/maougakuin/news/detail/?id=54508");
  await sequel(misfit, first);
  await citedCount(first, 2023, 12, "https://maohgakuin.com/");
  await expect(panel(first).getByText("Season 2 · Part 1", { exact: true })).toBeVisible();
  await expect(panel(first).getByText(numbering, { exact: true })).toHaveCount(0);
  await sequel(first, second);
  await citedCount(second, 2024, 12, "https://maohgakuin.com/");
  await expect(panel(second).getByText("Season 2 · Part 2", { exact: true })).toBeVisible();
  await expect(panel(second).getByText(numbering, { exact: true })).toBeVisible();

  const tsukimichi = "Tsukimichi: Moonlit Fantasy";
  const season2 = tsukimichi + " Season 2", season3 = tsukimichi + " Season 3";
  await search.fill("Tsuki ga Michibiku Isekai Douchuu");
  await open(tsukimichi);
  await citedCount(tsukimichi, 2021, 12, "https://tsukimichi.com/1st/story/");
  await sequel(tsukimichi, season2);
  await citedCount(season2, 2024, 25, "https://tsukimichi.com/bd/vol4/");
  await sequel(season2, season3);
  const third = panel(season3);
  await expect(third.getByText("Season 3", { exact: true })).toBeVisible();
  await expect(third.getByText(/Episode total unknown/)).toBeVisible();
  await expect(third.getByRole("link", { name: /Premiere announcement source|Episode total source/ })).toHaveCount(0);
  await expect(third.locator("time")).toHaveCount(0);
  await noSchedule(third);
  assert.deepEqual(blocked, []);
  console.log("Verified six TV editions, five exact citations, part-local numbering and an undated Season 3 without schedules.");
} finally {
  await browser.close();
}
