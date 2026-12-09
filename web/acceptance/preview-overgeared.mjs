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
  const title = "Overgeared";
  const search = page.getByPlaceholder("Search starter catalog…");
  const button = page.getByRole("button", { name: "View catalog details " + title, exact: true });
  const panel = page.getByRole("region", { name: "Catalog details " + title, exact: true });
  await search.fill("Tempal");
  await button.click();
  await expect(panel.getByText(/2026 · 12 episodes/)).toBeVisible();
  const styles = panel.getByRole("region", { name: "Reviewed styles and traits", exact: true });
  await expect(styles.getByRole("link", { name: "Style source: In-game progression", exact: true }))
    .toHaveAttribute("href", "https://tempal-anime.net/introduction/");
  await expect(styles.getByText("Leveling outside a game", { exact: true })).toHaveCount(0);

  const observed = panel.getByRole("region", { name: "Confirmed episode dates", exact: true });
  await expect(observed.getByText(/Episode 10 · 2026-11-29/)).toBeVisible();
  await expect(observed.getByText(/Episode 11 · 2026-12-06/)).toBeVisible();
  await expect(observed.getByRole("link", { name: "Release source", exact: true })).toHaveCount(2);
  await expect(observed.getByText(/2026-12-1[138]/)).toHaveCount(0);
  await expect(panel.getByText("No episode schedule is available.", { exact: true })).toBeVisible();
  await panel.getByText("Ask about catalog facts", { exact: true }).click();
  await panel.getByRole("combobox", { name: "Evidence topic", exact: true }).selectOption("confirmedReleases");
  await panel.getByText("Narrow to release evidence", { exact: true }).click();
  const ep = panel.getByLabel("Episode number", { exact: true });
  const show = panel.getByRole("button", { name: "Show evidence", exact: true });
  const result = panel.getByRole("region", { name: "Catalog evidence", exact: true });
  await ep.fill("11");
  await show.click();
  await expect(result.getByText("2026-12-06", { exact: true })).toBeVisible();
  await panel.getByRole("combobox", { name: "Release track", exact: true }).selectOption("SUB");
  await show.click();
  await expect(result.getByText("Unknown", { exact: true })).toBeVisible();
  await panel.getByRole("combobox", { name: "Release track", exact: true }).selectOption("");
  await ep.fill("12");
  await show.click();
  await expect(result.getByText("Unknown", { exact: true })).toBeVisible();

  const byEnglish = await page.request.get(api + "/anime", { params: { q:"Overgeared" } });
  const byAlias = await page.request.get(api + "/anime", { params: { q:"Tempal", style:"In-game progression" } });
  assert.equal(byEnglish.status(), 200);
  assert.equal(byAlias.status(), 200);
  const a = (await byEnglish.json()).items, b = (await byAlias.json()).items;
  assert.equal(a.length, 1);
  assert.deepEqual(b.map(x => x.id), a.map(x => x.id));
  const live = await page.request.get(api + "/anime", { params: { q: title, confirmedRelease:"true" } });
  assert.equal(live.status(), 200);
  assert.deepEqual((await live.json()).items, []);
  console.log("Verified one exact edition, two historical days, sourced in-game progression, unknown finale and no timed or track claims.");
} finally {
  await browser.close();
}
