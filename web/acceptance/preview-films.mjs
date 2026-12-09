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
  const form = page.getByRole("form", { name: "Catalog metadata filters", exact: true });
  const apply = form.getByRole("button", { name: "Apply catalog filters", exact: true });
  const details = (title) => page.getByRole("button", { name: "View catalog details " + title, exact: true });

  await form.getByLabel("Catalog format", { exact: true }).selectOption("MOVIE");
  await form.getByLabel("Source studio", { exact: true }).fill("Studio Ghibli");
  await form.getByLabel("Catalog sort order", { exact: true }).selectOption("NEWEST");
  await apply.click();
  await expect(details("The Boy and the Heron")).toBeVisible();
  await expect(details("Spirited Away")).toBeVisible();
  await expect(details("Solo Leveling")).toHaveCount(0);

  await form.getByLabel("Source genre", { exact: true }).fill("Fantasy");
  await apply.click();
  for (const name of ["Kiki's Delivery Service", "Ponyo", "Spirited Away"]) {
    await expect(details(name)).toBeVisible();
  }
  await expect(details("The Boy and the Heron")).toHaveCount(0);

  await page.getByPlaceholder("Search starter catalog…").fill("千と千尋の神隠し");
  await details("Spirited Away").click();
  const panel = page.getByRole("region", { name: "Catalog details Spirited Away", exact: true });
  await expect(panel.getByText("千と千尋の神隠し", { exact: true })).toBeVisible();
  await expect(panel.getByText(/MOVIE.*2001/)).toBeVisible();
  await expect(panel.getByText("No episode schedule is available.", { exact: true })).toBeVisible();

  const args = { mediaType: "MOVIE", studio: "Studio Ghibli", confirmedRelease: "true" };
  const response = await page.request.get(api + "/anime", { params: args });
  assert.equal(response.status(), 200);
  assert.deepEqual((await response.json()).items, []);
  console.log("Verified movie and studio filters, exact Japanese title search, reviewed Fantasy and no confirmed releases.");
} finally {
  await browser.close();
}
