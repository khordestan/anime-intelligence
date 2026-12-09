import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { chromium, expect } from "@playwright/test";

const [accountFile, dashboardPort = "3000", apiPort = "8080"] = process.argv.slice(2);
assert.ok(accountFile, "Supply the synthetic accounts file from a fresh rehearsal.");
const loopback = port => {
  assert.match(port, /^\d{1,5}$/);
  return "http://127.0.0.1:" + port;
};
const ui = loopback(dashboardPort);
const api = loopback(apiPort) + "/api/v1";
const accounts = (await readFile(accountFile, "utf8")).trim().split("\n").map(line => line.split(" "));
assert.deepEqual(accounts.map(([email]) => email), ["preview@example.test", "preview-second@example.test"]);

const base = "Demon Slayer: Kimetsu no Yaiba";
const train = base + " Mugen Train Arc";
const movie = base + " - The Movie: Mugen Train";
const district = base + " Entertainment District Arc";
const village = base + " Swordsmith Village Arc";
const hashira = base + " Hashira Training Arc";

const browser = await chromium.launch({ executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH });
try {
  const page = await browser.newPage();
  await page.goto(ui);
  const search = page.getByPlaceholder("Search starter catalog…");
  const detailButton = name => page.getByRole("button", { name: "View catalog details " + name, exact: true });
  const panel = name => page.getByRole("region", { name: "Catalog details " + name, exact: true });
  const link = (from, type, to) => panel(from).getByRole("button", { name: "View " + type + ": " + to, exact: false });

  await search.fill("Demon Slayer");
  await detailButton(base).click();
  await expect(panel(base).getByText(/2019 · 26 episodes/)).toBeVisible();
  await link(base, "sequel", train).click();
  await expect(panel(train).getByText(/2021 · 7 episodes/)).toBeVisible();
  await link(train, "alternative", movie).click();
  await expect(panel(movie).getByText(/2020 · No episode total is recorded for this film/)).toBeVisible();
  await expect(panel(movie).getByRole("button", { name: /^View sequel:/ })).toHaveCount(0);
  await link(movie, "alternative", train).click();
  await link(train, "sequel", district).click();
  await expect(panel(district).getByText(/2021 · 11 episodes/)).toBeVisible();
  await link(district, "sequel", village).click();
  await expect(panel(village).getByText(/2023 · 11 episodes/)).toBeVisible();
  await link(village, "sequel", hashira).click();
  await expect(panel(hashira).getByText(/2024 · 8 episodes/)).toBeVisible();
  await expect(panel(hashira).getByText("No episode schedule is available.", { exact: true })).toBeVisible();

  const [email, password] = accounts[0];
  await page.getByLabel("Email", { exact: true }).fill(email);
  await page.getByLabel("Password", { exact: true }).fill(password);
  const login = page.waitForResponse(r => r.url() === api + "/auth/login" && r.request().method() === "POST");
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  assert.equal((await login).status(), 200);
  await expect(page.getByText(email, { exact: true })).toBeVisible();

  const library = page.getByRole("region", { name: "My Library", exact: true });
  const card = name => library.getByRole("article").filter({ has: page.getByRole("heading", { name, exact: true }) });
  for (const name of [train, district, movie]) {
    await search.fill(name);
    await page.locator("div.rounded-xl").filter({ has: detailButton(name) }).getByRole("button", { name: "Add", exact: true }).click();
    await expect(card(name)).toBeVisible();
  }
  await card(train).getByRole("button", { name: "+1 episode", exact: true }).click();
  await expect(card(train).getByText(/1\/7 episodes watched/)).toBeVisible();
  await expect(card(district).getByText(/0\/11 episodes watched/)).toBeVisible();
  await card(movie).getByRole("combobox").first().selectOption("COMPLETED");
  await expect(card(movie).getByText("Film · tracked by watch status", { exact: true })).toBeVisible();
  await expect(card(movie).getByRole("button", { name: "+1 episode", exact: true })).toHaveCount(0);

  const timed = await page.request.get(api + "/anime", { params: { q:"Demon Slayer", confirmedRelease:"true" } });
  assert.equal(timed.status(), 200);
  assert.deepEqual((await timed.json()).items, []);
  console.log("Verified five linked TV arcs, independent progress, the theatrical alternative, and no confirmed timed releases.");
} finally {
  await browser.close();
}
