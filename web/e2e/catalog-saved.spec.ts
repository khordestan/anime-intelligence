import { expect, test } from "@playwright/test";

test("saved editions remain in filtered catalog pages without leaking library membership", async ({ page }) => {
  const title = "Synthetic Saved Season";
  const sequel = "Synthetic Unsaved Season";
  const saved = { id: "00000000-0000-4000-8000-000000000001", title, mediaType: "TV" };
  const unsaved = { id: "00000000-0000-4000-8000-000000000002", title: sequel, mediaType: "TV" };
  const entry = { id: "saved-entry", animeId: saved.id, title, mediaType: "TV", watchStatus: "WATCHING", episodesWatched: 1 };
  const trackerWrites: unknown[] = [];
  const headers = {
    "Access-Control-Allow-Origin": "http://127.0.0.1:3000",
    "Access-Control-Allow-Headers": "Authorization, Content-Type",
    "Access-Control-Allow-Methods": "GET, POST, OPTIONS",
  };
  await page.route("http://localhost:8080/api/v1**", async route => {
    const request = route.request();
    const url = new URL(request.url());
    const path = url.pathname.replace("/api/v1", "");
    const send = (json: unknown, status = 200) => route.fulfill({ status, headers, json });
    if (request.method() === "OPTIONS") return route.fulfill({ status: 204, headers });
    if (path === "") return send({ authenticationRequired: true });
    if (path === "/auth/login") {
      const { email } = request.postDataJSON();
      const id = email === "first@example.test" ? "first" : "second";
      return send({ token: id, expiresAt: new Date(Date.now() + 120000).toISOString(),
        user: { id, email, emailVerified: true } });
    }
    if (path === "/auth/logout") return route.fulfill({ status: 204, headers });
    if (path === "/tracker") {
      if (request.method() !== "GET") trackerWrites.push(request.postDataJSON());
      return send({ items: request.headers().authorization === "Bearer first" ? [entry] : [] });
    }
    if (path === "/anime") {
      if (url.searchParams.get("mediaType") !== "TV") return send({ items: [] });
      return url.searchParams.get("cursor") === "next"
        ? send({ items: [unsaved] })
        : send({ items: [saved], nextCursor: "next" });
    }
    if (path === "/anime/" + saved.id + "/details") return send({
      anime: { ...saved, episodeCountKnown: true, episodeCount: 12 },
      genres: [], tags: [], studios: [], synonyms: [], relations: [], episodes: [],
    });
    return send({ items: [] });
  });
  const catalog = page.getByRole("region", { name: "Catalog", exact: true });
  const signIn = async (email: string) => {
    await page.getByLabel("Email", { exact: true }).fill(email);
    await page.getByLabel("Password", { exact: true }).fill("synthetic-password");
    await page.getByRole("button", { name: "Sign in", exact: true }).click();
    await expect(page.getByText(email, { exact: true })).toBeVisible();
  };
  const filter = async () => {
    await catalog.getByRole("button", { name: "Catalog filters", exact: true }).click();
    await catalog.getByLabel("Catalog format", { exact: true }).selectOption("TV");
    await catalog.getByRole("button", { name: "Apply catalog filters", exact: true }).click();
  };
  await page.goto("/");
  await signIn("first@example.test");
  await expect(page.getByRole("region", { name: "My Library" }).getByRole("article")).toHaveCount(1);
  await filter();
  await expect(catalog.getByText("In My Library", { exact: true })).toBeVisible({ timeout: 5000 });
  await expect(catalog.getByRole("button", { name: "Add", exact: true })).toHaveCount(0);
  await catalog.getByRole("button", { name: "View catalog details " + title, exact: true }).click();
  await expect(catalog.getByRole("region", { name: "Catalog details " + title, exact: true })
    .getByText(/12 episodes$/)).toBeVisible();
  await catalog.getByRole("button", { name: "Next catalog page", exact: true }).click();
  await expect(catalog.getByText(sequel, { exact: true })).toBeVisible();
  await expect(catalog.getByRole("button", { name: "Add", exact: true })).toBeEnabled();
  await catalog.getByRole("button", { name: "Previous catalog page", exact: true }).click();
  await expect(catalog.getByText("In My Library", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Sign out", exact: true }).click();
  await expect(catalog.getByText("In My Library", { exact: true })).toHaveCount(0);
  await signIn("second@example.test");
  await filter();
  await expect(catalog.getByRole("button", { name: "View catalog details " + title, exact: true })).toBeVisible();
  await expect(catalog.getByRole("button", { name: "Add", exact: true })).toBeEnabled();
  await expect(catalog.getByText("In My Library", { exact: true })).toHaveCount(0);
  expect(trackerWrites).toEqual([]);
});
