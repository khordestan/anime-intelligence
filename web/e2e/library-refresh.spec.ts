import { expect, test, type Page } from "@playwright/test";

const title = "Synthetic recovered library entry";
const safeCatalogTitle = "Synthetic public catalog result";
const headers = {
  "Access-Control-Allow-Origin": "http://127.0.0.1:3000",
  "Access-Control-Allow-Headers": "Authorization, Content-Type",
  "Access-Control-Allow-Methods": "GET, POST, OPTIONS",
};

async function arrange(page: Page, initial: { starter: number; tracker: number }) {
  const status: typeof initial & { starterWait?: Promise<void> } = { ...initial };
  const entry = {
    id: "00000000-0000-4000-8000-000000000001",
    animeId: "00000000-0000-4000-8000-000000000002",
    title,
    watchStatus: "WATCHING",
    episodesWatched: 3,
    totalEpisodes: 8,
  };
  await page.route("**/api/v1**", async route => {
    const request = route.request();
    const url = new URL(request.url());
    const path = url.pathname.replace("/api/v1", "");
    const send = (body: unknown, code = 200) =>
      route.fulfill({ status: code, headers, contentType: "application/json", body: JSON.stringify(body) });
    if (request.method() === "OPTIONS") return route.fulfill({ status: 204, headers });
    if (path === "") return send({ authenticationRequired: true });
    if (path === "/auth/login") return send({
      token: "synthetic-browser-session",
      expiresAt: new Date(Date.now() + 60_000).toISOString(),
      user: { id: "synthetic-user", email: "refresh@example.test", displayName: "Refresh", emailVerified: true },
    });
    if (path === "/anime") {
      if (!url.search) {
        await status.starterWait;
        if (status.starter !== 200) return send({ error: "internal_details" }, status.starter);
      }
      return send({ items: [{ id: entry.animeId, title: safeCatalogTitle }] });
    }
    if (path === "/tracker") return status.tracker === 200
      ? send({ items: [entry] })
      : send({ error: "internal_details" }, status.tracker);
    if (path === "/notifications") return send({ items: [] });
    if (path === "/release-follows") return send({ items: [] });
    return send({}, 404);
  });
  await page.goto("/");
  await page.getByLabel("Email", { exact: true }).fill("refresh@example.test");
  await page.getByLabel("Password", { exact: true }).fill("synthetic-browser-password");
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  return status;
}

test("a failed catalog starter read does not hide a successful private library read", async ({ page }) => {
  const status = await arrange(page, { starter: 503, tracker: 200 });
  const catalog = page.getByRole("region", { name: "Catalog", exact: true });
  const library = page.getByRole("region", { name: "My Library", exact: true });
  await expect(library.getByRole("heading", { name: title, exact: true })).toBeVisible({ timeout: 5000 });
  await expect(library.getByText("3/8 episodes watched", { exact: true })).toBeVisible();
  await expect(catalog.getByRole("alert")).toContainText("Could not load catalog suggestions.");
  await expect(library.getByRole("alert")).toHaveCount(0);
  status.starter = 200;
  await library.getByRole("button", { name: "Refresh", exact: true }).click();
  await expect(catalog.getByRole("alert")).toHaveCount(0);
  await expect(library.getByRole("heading", { name: title, exact: true })).toBeVisible();
});

test("a failed library read does not imply an empty list or unlock duplicate adds", async ({ page }) => {
  const status = await arrange(page, { starter: 200, tracker: 503 });
  const catalog = page.getByRole("region", { name: "Catalog", exact: true });
  const library = page.getByRole("region", { name: "My Library", exact: true });
  await expect(library.getByRole("alert")).toHaveText("Could not load your library. Use Refresh to try again.", { timeout: 5000 });
  await expect(library.getByText(/Your library is empty/)).toHaveCount(0);
  await expect(library.getByText(/Showing 0 of 0 library titles/)).toHaveCount(0);
  await catalog.getByRole("button", { name: "Browse catalog", exact: true }).click();
  await expect(catalog.getByText(safeCatalogTitle, { exact: true })).toBeVisible();
  await expect(catalog.getByRole("button", { name: "Add", exact: true })).toBeDisabled();
  status.tracker = 200;
  await library.getByRole("button", { name: "Refresh", exact: true }).click();
  await expect(library.getByRole("alert")).toHaveCount(0);
  await expect(library.getByRole("heading", { name: title, exact: true })).toBeVisible();
  await expect(catalog.getByText("In My Library", { exact: true })).toBeVisible();
});

test("an expired session still clears the private library when the catalog also fails", async ({ page }) => {
  const status = await arrange(page, { starter: 200, tracker: 200 });
  const library = page.getByRole("region", { name: "My Library", exact: true });
  await expect(library.getByRole("heading", { name: title, exact: true })).toBeVisible();
  status.starter = 503;
  status.tracker = 401;
  await library.getByRole("button", { name: "Refresh", exact: true }).click();
  await expect(page.getByRole("button", { name: "Sign in", exact: true })).toBeVisible({ timeout: 5000 });
  await expect(library.getByRole("heading", { name: title, exact: true })).toHaveCount(0);
  await expect(library.getByRole("alert")).toHaveText("Your session ended. Sign in again.");
});


test("revocation does not wait for a stalled catalog response", async ({ page }) => {
  const status = await arrange(page, { starter: 200, tracker: 200 });
  const library = page.getByRole("region", { name: "My Library", exact: true });
  await expect(library.getByRole("heading", { name: title, exact: true })).toBeVisible();
  let releaseCatalog!: () => void;
  status.starterWait = new Promise<void>(resolve => { releaseCatalog = resolve; });
  status.tracker = 401;
  try {
    await library.getByRole("button", { name: "Refresh", exact: true }).click();
    await expect(page.getByRole("button", { name: "Sign in", exact: true })).toBeVisible({ timeout: 5000 });
    await expect(library.getByRole("heading", { name: title, exact: true })).toHaveCount(0);
  } finally {
    releaseCatalog();
  }
});
