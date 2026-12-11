import assert from "node:assert/strict";
import { chromium, expect } from "@playwright/test";

const port = process.argv[2] ?? "3000";
assert.match(port, /^\d{1,5}$/);
const browser = await chromium.launch({ executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH });
try {
  const page = await browser.newPage();
  const panel = (name) => page.getByRole("region", { name: "Catalog details " + name, exact: true });
  const button = (name) => page.getByRole("button", { name: "View catalog details " + name, exact: true });
  const search = page.getByPlaceholder("Search starter catalog…");
  await page.goto("http://127.0.0.1:" + port);
  await search.fill("Kaiju No. 8");
  await button("Kaiju No. 8 Season 2").click();
  await expect(panel("Kaiju No. 8 Season 2").getByText(/2025 · 11 episodes/)).toBeVisible();
  await panel("Kaiju No. 8 Season 2").getByRole("button", { name: /^View sequel: Kaiju No\. 8 Final Chapter/ }).click();
  const kaiju = panel("Kaiju No. 8 Final Chapter");
  await expect(kaiju.getByText(/^MOVIE.*2027.*No episode total is recorded for this film/)).toBeVisible();
  await expect(kaiju.getByText(/2027 · Year only · Unconfirmed, not an episode schedule/)).toBeVisible();
  await expect(kaiju.getByRole("link", { name: "Premiere announcement source" })).toHaveAttribute("href", "https://kaiju-no8.net/news/detail_261024_01.html");
  await expect(kaiju.getByText("No episode schedule is available.", { exact: true })).toBeVisible();
  await expect(kaiju.getByRole("region", { name: "Confirmed episode dates" })).toHaveCount(0);

  await search.fill("Solo Leveling");
  await button("Solo Leveling Season 2: Arise from the Shadow").click();
  await expect(panel("Solo Leveling Season 2: Arise from the Shadow").getByText(/2025 · 13 episodes/)).toBeVisible();
  await panel("Solo Leveling Season 2: Arise from the Shadow").getByRole("button", { name: /^View sequel: Solo Leveling: Beyond the System/ }).click();
  const solo = panel("Solo Leveling: Beyond the System");
  await expect(solo.getByText(/^MOVIE.*No episode total is recorded for this film/i)).toBeVisible();
  await expect(solo.getByText("Announced · Premiere date unknown", { exact: true })).toBeVisible();
  await expect(solo.getByRole("link", { name: "Premiere announcement source" })).toHaveCount(0);
  await expect(solo.getByText("No episode schedule is available.", { exact: true })).toBeVisible();

  await search.fill("Narumi");
  await button("Kaiju No. 8: Narumi's Week at Work").click();
  const short = panel("Kaiju No. 8: Narumi's Week at Work");
  await expect(short.getByText(/^ONA.*2026 · 4 episodes/)).toBeVisible();
  await expect(short.getByRole("region", { name: "Confirmed episode dates" }).getByText("2026-09-05", { exact: true })).toBeVisible();
  await expect(short.getByText("No episode schedule is available.", { exact: true })).toBeVisible();
  console.log("Verified distinct theatrical sequels, unconfirmed year-only plan, undated Solo Leveling film, and separate four-part Kaiju online extra.");
} finally {
  await browser.close();
}
