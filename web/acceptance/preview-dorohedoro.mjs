import assert from "node:assert/strict";
import { chromium, expect } from "@playwright/test";

const loopback = port => {
  assert.match(port, /^\d{1,5}$/);
  return "http://127.0.0.1:" + port;
};
const ui = loopback(process.argv[2] ?? "3000");
const api = loopback(process.argv[3] ?? "8080") + "/api/v1";

const browser = await chromium.launch({ executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH });
try {
  const page = await browser.newPage();
  await page.goto(ui);
  const title = "Dorohedoro";
  const second = title + " Season 2";
  const third = title + " Season 3";
  const panel = name => page.getByRole("region", { name: "Catalog details " + name, exact: true });
  const dates = name => panel(name).getByRole("region", { name: "Confirmed episode dates", exact: true });
  await page.getByPlaceholder("Search starter catalog…").fill(title);
  await page.getByRole("button", { name: "View catalog details " + title, exact: true }).click();
  await expect(panel(title).getByText(/2020 · 12 episodes/)).toBeVisible();
  await expect(dates(title)).toHaveCount(0);

  await panel(title).getByRole("button", { name: "View sequel: " + second, exact: false }).click();
  await expect(panel(second).getByText(/2026 · 11 episodes/)).toBeVisible();
  await expect(dates(second).getByRole("link", { name: "Release source", exact: true })).toHaveCount(11);
  await expect(dates(second).getByText("2026-04-01", { exact: true })).toHaveCount(3);
  await expect(dates(second).getByText("2026-05-13", { exact: true })).toBeVisible();
  await expect(dates(second).getByText("2026-05-27", { exact: true })).toBeVisible();
  await expect(dates(second).getByText(/2026-03-22|2026-03-31/)).toHaveCount(0);
  await expect(panel(second).getByText("No episode schedule is available.", { exact: true })).toBeVisible();

  await panel(second).getByText("Ask about catalog facts", { exact: true }).click();
  await panel(second).getByRole("combobox", { name: "Evidence topic", exact: true }).selectOption("confirmedReleases");
  await panel(second).getByText("Narrow to release evidence", { exact: true }).click();
  const episode = panel(second).getByLabel("Episode number", { exact: true });
  const show = panel(second).getByRole("button", { name: "Show evidence", exact: true });
  const result = panel(second).getByRole("region", { name: "Catalog evidence", exact: true });
  await episode.fill("3");
  await show.click();
  await expect(result.getByText("2026-04-01", { exact: true })).toBeVisible();
  await episode.fill("15");
  await show.click();
  await expect(result.getByText("Unknown", { exact: true })).toBeVisible();
  await episode.fill("3");
  await panel(second).getByRole("combobox", { name: "Release track", exact: true }).selectOption("DUB");
  await show.click();
  await expect(result.getByText("Unknown", { exact: true })).toBeVisible();

  await panel(second).getByRole("button", { name: "View sequel: " + third, exact: false }).click();
  await expect(panel(third).getByText(/Episode total unknown/)).toBeVisible();
  await expect(dates(third)).toHaveCount(0);
  const timed = await page.request.get(api + "/anime", { params: { q:"Dorohedoro", confirmedRelease:"true" } });
  assert.equal(timed.status(), 200);
  assert.deepEqual((await timed.json()).items, []);
  console.log("Verified eleven exact historical dates, three simultaneous season-local episodes, no track inference or timed release and an undated Season 3.");
} finally {
  await browser.close();
}
