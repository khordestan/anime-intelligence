import assert from "node:assert/strict";
import { chromium, expect } from "@playwright/test";

const port = process.argv[2] ?? "3000";
assert.match(port, /^\d{1,5}$/);
const browser = await chromium.launch({ executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH });
try {
  const page = await browser.newPage();
  const original = "Black Clover";
  const sequel = "Black Clover Season 2";
  const details = name => page.getByRole("region", { name: "Catalog details " + name, exact: true });
  const dates = name => details(name).getByRole("region", { name: "Confirmed episode dates", exact: true });
  await page.goto("http://127.0.0.1:" + port);
  await page.getByPlaceholder("Search starter catalog…").fill(original);
  await page.getByRole("button", { name: "View catalog details " + original, exact: true }).click();
  await expect(details(original).getByText(/2017 · 170 episodes/)).toBeVisible();
  await expect(dates(original).getByText("2021-03-30", { exact: true })).toBeVisible();
  await details(original).getByRole("button", { name: "View sequel: " + sequel }).click();
  const panel = details(sequel);
  await expect(panel.getByText(/Episode total unknown/)).toBeVisible();
  await expect(dates(sequel).getByRole("link", { name: "Release source", exact: true })).toHaveCount(10);
  await expect(dates(sequel).getByText("2026-10-10", { exact: true })).toBeVisible();
  await expect(dates(sequel).getByText("2026-12-05", { exact: true })).toBeVisible();
  await expect(dates(sequel).getByText("2026-12-12", { exact: true })).toHaveCount(0);
  await expect(panel.getByText("No episode schedule is available.", { exact: true })).toBeVisible();

  await panel.getByText("Ask about catalog facts", { exact: true }).click();
  await panel.getByRole("combobox", { name: "Evidence topic", exact: true }).selectOption("confirmedReleases");
  await panel.getByText("Narrow to release evidence", { exact: true }).click();
  const episode = panel.getByLabel("Episode number", { exact: true });
  const show = panel.getByRole("button", { name: "Show evidence", exact: true });
  const result = panel.getByRole("region", { name: "Catalog evidence", exact: true });
  await episode.fill("10");
  await show.click();
  await expect(result.getByText("2026-12-05", { exact: true })).toBeVisible();
  for (const outsideScope of ["11", "180"]) {
    await episode.fill(outsideScope);
    await show.click();
    await expect(result.getByText("Unknown", { exact: true })).toBeVisible();
  }
  await episode.fill("10");
  await panel.getByRole("combobox", { name: "Release track", exact: true }).selectOption("DUB");
  await show.click();
  await expect(result.getByText("Unknown", { exact: true })).toBeVisible();
  await expect(result.getByText("2026-12-05", { exact: true })).toHaveCount(0);
  console.log("Verified ten season-local historical dates, no confirmed episode 11 or dub and an unknown season total.");
} finally {
  await browser.close();
}
