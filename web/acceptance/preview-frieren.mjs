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
  await expect(panel(3).getByText("2027-10", { exact: true })).toBeVisible();
  await expect(panel(3).getByRole("link", { name: "Premiere announcement source", exact: true }))
    .toHaveAttribute("href", "https://frieren-anime.jp/news/5417/");
  await panel(3).getByText("Ask about catalog facts", { exact: true }).click();
  await panel(3).getByLabel("Question about this title", { exact: true }).fill("فصل سوم فریرن کی شروع می‌شه؟");
  const showPlan = panel(3).getByRole("button", { name: "Show evidence", exact: true });
  const upcoming = panel(3).getByRole("region", { name: "Catalog evidence", exact: true });
  await showPlan.click();
  const currentMonth = new Date().toISOString().slice(0, 7);
  if (currentMonth <= "2027-10") {
    await expect(upcoming.getByText("2027-10", { exact: true })).toBeVisible();
    await expect(upcoming.getByText("Unknown", { exact: true })).toHaveCount(0);
  } else {
    await expect(upcoming.getByText("Unknown", { exact: true })).toBeVisible();
  }
  await panel(3).getByText("Narrow to release evidence", { exact: true }).click();
  await panel(3).getByLabel("Episode number", { exact: true }).fill("1");
  await showPlan.click();
  await expect(upcoming.getByText("Unknown", { exact: true })).toBeVisible();
  await expect(upcoming.getByText("2027-10", { exact: true })).toHaveCount(0);
  await panel(3).getByRole("button", { name: /Show synopsis/ }).click();
  await expect(panel(3).getByText(/October 2027 as the planned Japanese television premiere month/)).toBeVisible();
  const timed = await page.request.get(api + "/anime", { params: { q:"Frieren", confirmedRelease:"true" } });
  assert.equal(timed.status(), 200);
  assert.deepEqual((await timed.json()).items, []);
  for (const [q, name, period, reference] of [
    ["Shangri-La", "Shangri-La Frontier Season 3", "2027-01-10", "https://anime.shangrilafrontier.com/onair/"],
    ["Dorohedoro", "Dorohedoro Season 3", undefined, undefined],
  ]) {
    await page.reload();
    await page.getByPlaceholder("Search starter catalog…").fill(q);
    await page.getByRole("button", { name: "View catalog details " + name, exact: true }).click();
    const third = page.getByRole("region", { name: "Catalog details " + name, exact: true });
    const source = third.getByRole("link", { name: "Premiere announcement source", exact: true });
    if (period) {
      await expect(third.getByText(period, { exact: true })).toBeVisible();
      await expect(source).toHaveAttribute("href", reference);
      await expect(third.getByText(/Month only/)).toHaveCount(0);
    } else {
      await expect(source).toHaveCount(0);
    }
    await expect(third.getByText("No episode schedule is available.", { exact: true })).toBeVisible();
  }
  console.log("Verified three Frieren seasons, 15 historical dates, month/day/undated premiere scope and no timed or DUB availability claims.");
} finally {
  await browser.close();
}
