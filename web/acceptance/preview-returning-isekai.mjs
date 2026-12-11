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
    const publicRead = req.method() === "GET" && !req.headers().authorization;
    if ((origin === ui || origin === api) && publicRead &&
      (origin !== api || pathname === "/api/v1" || pathname.startsWith("/api/v1/anime"))) {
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
  const close = name => panel(name).getByRole("button", { name: "Close catalog details", exact: true }).click();
  const noSchedule = details =>
    expect(details.getByText("No episode schedule is available.", { exact: true })).toBeVisible();
  const historical = async (details, ep, day, href) => {
    const row = details.getByRole("region", { name: "Confirmed episode dates", exact: true })
      .getByRole("listitem").filter({ hasText: new RegExp("^Episode " + ep + " ·") });
    await expect(row.getByText(day, { exact: true })).toBeVisible();
    await expect(row).toContainText("Time and track unknown");
    await expect(row.getByRole("link", { name: "Release source", exact: true })).toHaveAttribute("href", href);
    await noSchedule(details);
  };
  const yearOnly = async (details, href) => {
    await expect(details.getByRole("link", { name: "Premiere announcement source", exact: true })).toHaveAttribute("href", href);
    await expect(details.getByText(/Year only · Unconfirmed, not an episode schedule/)).toBeVisible();
    await expect(details.getByText("2027", { exact: true })).toBeVisible();
    await expect(details.getByText(/Episode total unknown/)).toBeVisible();
    await expect(details.locator("time[datetime^='2027']")).toHaveCount(0);
    await noSchedule(details);
  };

  const shield = "The Rising of the Shield Hero";
  const shield3 = shield + " Season 3", shield4 = shield + " Season 4", shield5 = shield + " Season 5";
  await search.fill(shield3);
  await open(shield3);
  await expect(panel(shield3).getByText(/2023 · 12 episodes/)).toBeVisible();
  await sequel(shield3, shield4);
  await expect(panel(shield4).getByText(/2025 · 12 episodes/)).toBeVisible();
  await historical(panel(shield4), 12, "2025-09-24", "https://group.kadokawa.co.jp/information/promotional_topics/article-13180.html");
  await sequel(shield4, shield5);
  await yearOnly(panel(shield5), "https://shieldhero-anime.jp/news/");
  await close(shield5);

  const mushoku = "Mushoku Tensei: Jobless Reincarnation";
  const season2 = mushoku + " Season 2", part1 = mushoku + " Season 3 Part 1", part2 = mushoku + " Season 3 Part 2";
  await search.fill("Mushoku Tensei");
  await open(mushoku);
  await expect(panel(mushoku).getByText(/2021 · 23 episodes/)).toBeVisible();
  await historical(panel(mushoku), 1, "2021-01-10", "https://mushokutensei.jp/5th-anniversary/");
  await sequel(mushoku, season2);
  await expect(panel(season2).getByText(/2023 · 24 episodes/)).toBeVisible();
  await sequel(season2, part1);
  await expect(panel(part1).getByText(/2026 · 14 episodes/)).toBeVisible();
  await expect(panel(part1).getByText("Season 3 · Part 1", { exact: true })).toBeVisible();
  await sequel(part1, part2);
  await expect(panel(part2).getByText("Season 3 · Part 2", { exact: true })).toBeVisible();
  await yearOnly(panel(part2), "https://mushokutensei.jp/news/260929_2/");
  assert.deepEqual(blocked, []);
  console.log("Verified six new editions, existing Shield Hero Season 3, two exact historical days and two year-only plans without sign-in.");
} finally {
  await browser.close();
}
