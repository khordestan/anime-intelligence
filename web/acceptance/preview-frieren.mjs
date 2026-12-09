// Run against a new disposable loopback preview with no user accounts required.
import assert from "node:assert/strict";
import { chromium, expect } from "@playwright/test";

const loopback = port => {
  assert.match(port, /^\d{1,5}$/);
  return "http://127.0.0.1:" + port;
};
const ui = loopback(process.argv[2] ?? "3000");
const api = loopback(process.argv[3] ?? "8080") + "/api/v1";
const title = "Frieren: Beyond Journey's End";

const browser = await chromium.launch({ executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH });
try {
  const page = await browser.newPage();
  await page.goto(ui);
  await page.getByPlaceholder("Search starter catalog…").fill("Frieren");
  await page.getByRole("button", { name: "View catalog details " + title, exact: true }).click();
  const panel = season => page.getByRole("region", {
    name: "Catalog details " + title + (season === 1 ? "" : " Season " + season), exact: true,
  });
  const dates = season => panel(season).getByRole("region", { name: "Confirmed episode dates", exact: true });
  await expect(panel(1).getByText(/2023 · 28 episodes/)).toBeVisible();
  await expect(dates(1).getByText("2023-09-29", { exact: true })).toHaveCount(4);
  await expect(dates(1).getByText("2024-03-22", { exact: true })).toBeVisible();
  await panel(1).getByRole("button", { name: "View sequel: " + title + " Season 2", exact: false }).click();
  await expect(panel(2).getByText(/2026 · 10 episodes/)).toBeVisible();
  await expect(dates(2).getByRole("link", { name: "Release source", exact: true })).toHaveCount(10);
  await expect(dates(2).getByText("2026-02-20", { exact: true })).toHaveCount(0);
  await expect(dates(2).getByText("2026-02-27", { exact: true })).toBeVisible();
  await panel(2).getByText("Ask about catalog facts", { exact: true }).click();
  await panel(2).getByRole("combobox", { name: "Evidence topic", exact: true }).selectOption("confirmedReleases");
  await panel(2).getByText("Narrow to release evidence", { exact: true }).click();
  const episode = panel(2).getByLabel("Episode number", { exact: true });
  const show = panel(2).getByRole("button", { name: "Show evidence", exact: true });
  const evidence = panel(2).getByRole("region", { name: "Catalog evidence", exact: true });
  await episode.fill("1");
  await show.click();
  await expect(evidence.getByText("2026-01-16", { exact: true })).toBeVisible();
  await episode.fill("29");
  await show.click();
  await expect(evidence.getByText("Unknown", { exact: true })).toBeVisible();
  await episode.fill("10");
  await show.click();
  await expect(evidence.getByText("2026-03-27", { exact: true })).toBeVisible();
  await panel(2).getByRole("combobox", { name: "Release track", exact: true }).selectOption("DUB");
  await show.click();
  await expect(evidence.getByText("Unknown", { exact: true })).toBeVisible();
  await panel(2).getByRole("button", { name: "View sequel: " + title + " Season 3", exact: false }).click();
  await expect(panel(3).getByText(/2027 · Episode total unknown/)).toBeVisible();
  await expect(dates(3)).toHaveCount(0);
  await expect(panel(3).getByText("No episode schedule is available.", { exact: true })).toBeVisible();
  await panel(3).getByRole("button", { name: /Show synopsis/ }).click();
  await expect(panel(3).getByText(/October 2027 as the planned Japanese television premiere month/)).toBeVisible();
  const timed = await page.request.get(api + "/anime", { params: { q:"Frieren", confirmedRelease:"true" } });
  assert.equal(timed.status(), 200);
  assert.deepEqual((await timed.json()).items, []);
  console.log("Verified three exact seasons, 15 date-only facts and no timed or DUB availability claims.");
} finally {
  await browser.close();
}
