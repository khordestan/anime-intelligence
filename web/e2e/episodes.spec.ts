import { test, expect } from "@playwright/test";

test("exact episode editor replaces counts explicitly and preserves gaps", async ({ page }) => {
  const id = "20000000-0000-4000-8000-000000000001";
  let numbers: number[] | null = null;
  let count = 3;
  const submitted: unknown[] = [];
  await page.route("http://localhost:8080/api/v1**", async route => {
    const request = route.request();
    const path = new URL(request.url()).pathname.replace("/api/v1", "");
    const headers = {
      "Access-Control-Allow-Origin": "http://127.0.0.1:3000",
      "Access-Control-Allow-Headers": "Authorization, Content-Type",
      "Access-Control-Allow-Methods": "GET, POST, PATCH, PUT, DELETE, OPTIONS",
    };
    const respond = (body: unknown) => route.fulfill({ status: 200, headers, contentType: "application/json", body: JSON.stringify(body) });
    if (request.method() === "OPTIONS") return route.fulfill({ status: 204, headers });
    if (path === "") return respond({ authenticationRequired: true });
    if (path === "/anime") return respond({ items: [] });
    if (path === "/auth/login") return respond({ token: "a".repeat(43), user: { id: "one", email: "episodes-browser@example.test", displayName: "", emailVerified: true }, expiresAt: new Date(Date.now() + 86_400_000).toISOString() });
    if (path === "/tracker") return respond({ items: [{ id, animeId: "10000000-0000-4000-8000-000000000001", title: "Synthetic Episode Sky", watchStatus: "WATCHING", episodesWatched: count, exactProgress: numbers !== null, totalEpisodes: 12 }] });
    if (path === "/tracker/" + id + "/episodes") {
      if (request.method() === "PUT") { submitted.push(request.postDataJSON()); numbers = request.postDataJSON().numbers as number[]; count = numbers.length; }
      return respond({ mode: numbers === null ? "COUNT" : "EXACT", count, numbers, total: 12 });
    }
    return route.fulfill({ status: 404, headers, contentType: "application/json", body: "{}" });
  });
  await page.goto("/");
  await page.getByLabel("Email", { exact: true }).fill("episodes-browser@example.test");
  await page.getByLabel("Password", { exact: true }).fill("synthetic-episodes-password");
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  const article = page.getByRole("article").filter({ hasText: "Synthetic Episode Sky" });
  await article.getByRole("button", { name: "Edit watched episodes Synthetic Episode Sky", exact: true }).click();
  await expect(article.getByText("Count mode: 3 watched. Episode identities are unknown; saving replaces this count.")).toBeVisible();
  const input = article.getByLabel("Watched episode numbers Synthetic Episode Sky", { exact: true });
  await expect(input).toHaveValue("");
  await expect(input).toHaveAccessibleDescription(/1-3, 5 skips episode 4/);
  await input.fill("۴، ۱–۲");
  await article.getByRole("button", { name: "Replace episode selection", exact: true }).click();
  await expect(article.getByText("Exact episodes tracked; use the episode editor to change your selection.")).toBeVisible();
  expect(submitted).toEqual([{ numbers: [1, 2, 4] }]);
  await expect(article.getByRole("button", { name: "+1 episode", exact: true })).toBeDisabled();
  await article.getByRole("button", { name: "Edit watched episodes Synthetic Episode Sky", exact: true }).click();
  await expect(input).toHaveValue("1, 2, 4");
  await input.fill("1-3, 2");
  await article.getByRole("button", { name: "Replace episode selection", exact: true }).click();
  await expect(article.getByRole("alert")).toContainText("unique episode numbers");
  expect(submitted).toHaveLength(1);
  await input.fill("10-13");
  await article.getByRole("button", { name: "Replace episode selection", exact: true }).click();
  await expect(article.getByRole("alert")).toHaveText("An episode exceeds the known total.");
  expect(submitted).toHaveLength(1);
  await input.fill("");
  await article.getByRole("button", { name: "Replace episode selection", exact: true }).click();
  await expect(article.getByText("0/12 episodes watched")).toBeVisible();
  expect(submitted).toEqual([{ numbers: [1, 2, 4] }, { numbers: [] }]);
});

test("stale episode drafts cannot overwrite a new viewing pass, even after retry", async ({ page }) => {
  const id = "20000000-0000-4000-8000-000000000001";
  const title = "Synthetic Episode Sky";
  let cycle = 1;
  let numbers: number[] | null = [1, 3];
  let failNextRead = false;
  let omitNextCycle = false;
  const submitted: unknown[] = [];
  await page.route("http://localhost:8080/api/v1**", async route => {
    const req = route.request();
    const path = new URL(req.url()).pathname.replace("/api/v1", "");
    const headers = {
      "Access-Control-Allow-Origin": "http://127.0.0.1:3000",
      "Access-Control-Allow-Headers": "Authorization, Content-Type",
      "Access-Control-Allow-Methods": "GET, POST, PUT, OPTIONS",
    };
    const respond = (body: unknown, status = 200) => route.fulfill({ status, headers, json: body });
    if (req.method() === "OPTIONS") return route.fulfill({ status: 204, headers });
    if (path === "") return respond({ authenticationRequired: true });
    if (path === "/anime") return respond({ items: [] });
    if (path === "/auth/login") return respond({ token: "a".repeat(43), user: { id: "one", email: "episodes-browser@example.test", displayName: "", emailVerified: true }, expiresAt: new Date(Date.now() + 86_400_000).toISOString() });
    if (path === "/tracker") return respond({ items: [{ id, animeId: "10000000-0000-4000-8000-000000000001", title, watchStatus: "WATCHING", episodesWatched: numbers?.length ?? 2, exactProgress: numbers !== null, totalEpisodes: 12, watchCycle: cycle }] });
    if (path === "/tracker/" + id + "/episodes") {
      if (req.method() === "PUT") {
        const payload = req.postDataJSON();
        submitted.push(payload);
        if (payload.expectedCycle !== cycle) return respond({ error: "rewatch_state_changed" }, 409);
        numbers = payload.numbers;
      } else if (failNextRead) {
        failNextRead = false;
        return respond({ error: "unavailable" }, 503);
      }
      const watchCycle = omitNextCycle ? undefined : cycle;
      omitNextCycle = false;
      return respond({ mode: numbers === null ? "COUNT" : "EXACT", count: numbers?.length ?? 2, numbers, total: 12, watchCycle });
    }
    return respond({}, 404);
  });
  await page.goto("/");
  await page.getByLabel("Email", { exact: true }).fill("episodes-browser@example.test");
  await page.getByLabel("Password", { exact: true }).fill("synthetic-episodes-password");
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await page.getByRole("button", { name: "Edit watched episodes " + title, exact: true }).click();
  const panel = page.getByRole("group", { name: "Episode selection " + title, exact: true });
  const input = panel.getByLabel("Watched episode numbers " + title, { exact: true });
  const save = panel.getByRole("button", { name: "Replace episode selection", exact: true });
  const reload = panel.getByRole("button", { name: "Load current viewing progress", exact: true });
  await expect(input).toHaveValue("1, 3");
  await input.fill("4, 6");
  cycle = 2;
  numbers = null; // Another tab started a rewatch and logged two count-mode episodes.
  failNextRead = true;
  await save.click();
  await expect(panel.getByRole("alert")).toHaveText("The viewing pass changed. Your selection was not saved.");
  await expect(save).toBeDisabled();
  await expect(input).toBeDisabled();
  await expect(panel.getByText("Previous unsaved selection: 4, 6", { exact: true })).toBeVisible();
  expect(submitted).toEqual([{ numbers: [4, 6], expectedCycle: 1 }]);
  await reload.click();
  await expect(panel.getByRole("alert")).toHaveText("Could not load episode progress. Try again.");
  await expect(save).toBeDisabled();
  expect(submitted).toHaveLength(1);
  omitNextCycle = true;
  await reload.click();
  await expect(panel.getByRole("alert")).toHaveText("Could not load episode progress. Try again.");
  await expect(save).toBeDisabled();
  expect(submitted).toHaveLength(1);
  await reload.click();
  await expect(panel.getByText("Editing viewing pass 2", { exact: true })).toBeVisible();
  await expect(panel.getByText(/Count mode: 2 watched/)).toBeVisible();
  await expect(input).toHaveValue("");
  await expect(save).toBeDisabled(); // No implicit clearing or reapplying the old draft.
  expect(submitted).toHaveLength(1);
  await input.fill("2, 5");
  await save.click();
  await expect(panel).toHaveCount(0);
  expect(submitted).toEqual([{ numbers: [4, 6], expectedCycle: 1 }, { numbers: [2, 5], expectedCycle: 2 }]);
});
