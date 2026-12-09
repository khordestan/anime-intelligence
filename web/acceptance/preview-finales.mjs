// Against a fresh loopback preview. Uses public catalog evidence without sign-in.
import assert from "node:assert/strict";
import { chromium, expect } from "@playwright/test";

const loopback = port => {
  assert.match(port, /^\d{1,5}$/);
  return "http://127.0.0.1:" + port;
};
const ui = loopback(process.argv[2] ?? "3000");
const api = loopback(process.argv[3] ?? "8080") + "/api/v1";

const cases = [
  ["Naruto", 220, ["2007-01-25", "2007-02-01", "2007-02-08"]],
  ["Naruto Shippuden", 500, ["2017-03-09", "2017-03-16", "2017-03-23"]],
  ["Bleach", 366, ["2012-03-13", "2012-03-20", "2012-03-27"]],
  ["Bleach: Thousand-Year Blood War", 50, ["2026-09-12", "2026-10-20", "2026-10-27"]],
];

const browser = await chromium.launch({ executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH });
try {
  const page = await browser.newPage();
  for (const [title, episode, dates] of cases) {
    await page.goto(ui);
    await page.getByPlaceholder("Search starter catalog…").fill(title);
    await page.getByRole("button", { name: "View catalog details " + title, exact: true }).click();
    const details = page.getByRole("region", { name: "Catalog details " + title, exact: true });
    const broadcastDates = details.getByRole("region", { name: "Confirmed episode dates", exact: true });
    for (const date of dates) {
      await expect(broadcastDates.getByText(date, { exact: true })).toBeVisible();
    }
    await expect(broadcastDates.getByRole("link", { name: "Release source", exact: true })).toHaveCount(3);
    await expect(details.getByText("No episode schedule is available.", { exact: true })).toBeVisible();
    await details.getByText("Ask about catalog facts", { exact: true }).click();
    const topic = details.getByRole("combobox", { name: "Evidence topic", exact: true });
    const show = details.getByRole("button", { name: "Show evidence", exact: true });
    const evidence = details.getByRole("region", { name: "Catalog evidence", exact: true });
    if (title === "Naruto Shippuden") {
      await details.getByRole("textbox", { name: "Question about this title", exact: true }).fill("قسمت آخر کی پخش شد؟");
      await show.click();
      await expect(evidence.getByText("Recorded final episode date", { exact: true })).toBeVisible();
      await expect(evidence.getByText("Episode 500", { exact: false })).toBeVisible();
      await expect(evidence.getByRole("link", { name: "Release source", exact: true })).toHaveAttribute("href", "https://www.tv-tokyo.co.jp/anime/naruto/sp/episodes/episodes41/index.html");
      await expect(evidence.getByText(dates[2], { exact: true })).toBeVisible();
      await expect(evidence.getByText(dates[1], { exact: true })).toHaveCount(0);
    }
    await topic.selectOption("finalEpisodeDate");
    await show.click();
    await expect(evidence.getByText(dates[2], { exact: true })).toBeVisible();
    await expect(evidence.getByText(dates[1], { exact: true })).toHaveCount(0);
    await expect(evidence.getByText("Time and track unknown", { exact: false })).toBeVisible();
    await details.getByRole("combobox", { name: "Evidence topic", exact: true }).selectOption("confirmedReleases");
    await details.getByText("Narrow to release evidence", { exact: true }).click();
    await details.getByLabel("Episode number", { exact: true }).fill(String(episode));
    await show.click();
    await expect(evidence.getByText(dates[2], { exact: true })).toBeVisible();
    await expect(evidence.getByText(dates[1], { exact: true })).toHaveCount(0);
    await expect(evidence.getByText("Time and track unknown", { exact: false })).toBeVisible();

    for (const track of ["SUB", "DUB"]) {
      await details.getByRole("combobox", { name: "Release track", exact: true }).selectOption(track);
      const response = page.waitForResponse(r => r.url() === api + "/analysis/catalog" && r.request().method() === "POST");
      await show.click();
      const actual = await (await response).json();
      assert.equal(actual.engine, "catalog-facts-v1");
      assert.deepEqual(actual.items.map(x => x.title), [title]);
      assert.deepEqual(actual.items[0].evidence[0].confirmedEpisodeDates ?? [], []);
      assert.deepEqual(actual.items[0].evidence[0].episodeFacts ?? [], []);
      await expect(evidence.getByText(dates[2], { exact: true })).toHaveCount(0);
      await expect(evidence.getByText("Unknown", { exact: true })).toBeVisible();
    }
  }
  await page.goto(ui);
  await page.getByPlaceholder("Search starter catalog…").fill("Black Clover");
  await page.getByRole("button", { name: "View catalog details Black Clover Season 2", exact: true }).click();
  const unknown = page.getByRole("region", { name: "Catalog details Black Clover Season 2", exact: true });
  await expect(unknown.getByRole("region", { name: "Confirmed episode dates", exact: true }).getByText("2026-12-05", { exact: true })).toBeVisible();
  await unknown.getByText("Ask about catalog facts", { exact: true }).click();
  await unknown.getByRole("combobox", { name: "Evidence topic", exact: true }).selectOption("finalEpisodeDate");
  await unknown.getByRole("button", { name: "Show evidence", exact: true }).click();
  const result = unknown.getByRole("region", { name: "Catalog evidence", exact: true });
  await expect(result.getByText("Unknown", { exact: true })).toBeVisible();
  await expect(result.getByText("2026-12-05", { exact: true })).toHaveCount(0);
  console.log("Verified twelve dated broadcasts, four exact finale scopes, and no SUB/DUB availability.");
} finally {
  await browser.close();
}
