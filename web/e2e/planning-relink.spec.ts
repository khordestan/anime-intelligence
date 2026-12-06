import { expect, test } from "@playwright/test";

for (const progress of [
  { status: "Planning", name: "exact progress", entry: { episodesWatched: 2, exactProgress: true } },
  { status: "Planning", name: "a stored total and series rating", entry: { episodesWatched: 0, exactProgress: false, storedEpisodeTotal: 0, rating: 4 } },
  { status: "Watching", name: "exact progress and a series rating", entry: { episodesWatched: 2, exactProgress: true, rating: 4 } },
  { status: "rewatch", name: "exact progress, an archive, and a season rating", entry: { episodesWatched: 2, exactProgress: true, watchCycle: 2, seasonRating: 3 } },
  { status: "completed", name: "exact progress and an archive", entry: { episodesWatched: 2, exactProgress: true, watchCycle: 2 } },
  { status: "on-hold", name: "exact progress and an archive", entry: { episodesWatched: 2, exactProgress: true, watchCycle: 2 } },
  { status: "dropped", name: "exact progress", entry: { episodesWatched: 2, exactProgress: true } },
  { status: "Watching", name: "progress and a reviewed Planning destination", entry: { episodesWatched: 2, exactProgress: true }, planningDestination: true },
]) test(`correcting a ${progress.status} title with ${progress.name} reviews the exact destination and refreshed entry version`, async ({ page }) => {
  const mode = progress.status.toLowerCase();
  const confirmName = `Confirm ${mode} title correction`;
  const source = { id: "10000000-0000-4000-8000-000000000011", title: "Synthetic duplicate" };
  const target = { id: "10000000-0000-4000-8000-000000000012", title: "Intended synthetic title", releaseYear: 2025, mediaType: "TV" };
  const tracked = { id: "10000000-0000-4000-8000-000000000013", title: "Already tracked title" };
  const oldVersion = "2026-01-01T00:00:00Z", reviewedVersion = "2026-01-01T00:01:00Z";
  const requests: unknown[] = [];
  const planningVersion = progress.planningDestination ? "2025-12-01T00:00:00Z" : undefined;
  const targetOption = target.title + " · 2025 · TV" + (planningVersion ? " · Planning entry" : "");
  let entry = { id: "old-entry", animeId: source.id, title: source.title, watchStatus: mode === "rewatch" ? "WATCHING" : progress.status.toUpperCase().replace("-", "_"), ...progress.entry, updatedAt: oldVersion };
  await page.route("**/api/v1**", async route => {
    const request = route.request();
    const url = new URL(request.url());
    const path = url.pathname.replace("/api/v1", "");
    const headers = {
      "Access-Control-Allow-Origin": "http://127.0.0.1:3000",
      "Access-Control-Allow-Headers": "Content-Type, Authorization",
      "Access-Control-Allow-Methods": "GET, POST, OPTIONS",
    };
    const reply = (json: unknown, status = 200) => route.fulfill({ status, headers, json });
    if (request.method() === "OPTIONS") return route.fulfill({ status: 204, headers });
    if (path === "") return reply({ authenticationRequired: true });
    if (path === "/auth/login") return reply({
      token: "a".repeat(43),
      expiresAt: new Date(Date.now() + 60_000).toISOString(),
      user: { id: "synthetic", email: "planner@example.test", emailVerified: true },
    });
    if (path === "/tracker") return reply({ items: [
      entry, { ...entry, id: "tracked-entry", animeId: tracked.id, title: tracked.title },
      ...(planningVersion && entry.animeId !== target.id ? [{ id: "planning-destination", animeId: target.id, title: target.title,
        watchStatus: "PLANNING", episodesWatched: 0, updatedAt: planningVersion }] : []),
    ] });
    if (path === "/anime") return reply({ items: url.searchParams.get("q") === "synthetic" ? [source, tracked, target] : [] });
    if (path === "/tracker/old-entry/relink-" + mode) {
      expect(request.headers().authorization).toBe("Bearer " + "a".repeat(43));
      requests.push(request.postDataJSON());
      if (requests.length === 1) {
        entry = { ...entry, updatedAt: reviewedVersion };
        return reply({ error: mode + "_entry_changed" }, 409);
      }
      if (requests.length === 2) {
        return reply({ error: mode.replace("-", "_") + "_destination_progress_incompatible" }, 409);
      }
      if (requests.length === 3 && progress.entry.seasonRating) {
        return reply({ error: "relink_season_rating_incompatible" }, 409);
      }
      entry = { ...entry, id: "new-entry", animeId: target.id, title: target.title };
      return reply(entry);
    }
    return reply({ error: "not_found" }, 404);
  });
  await page.goto("/");
  await page.getByLabel("Email", { exact: true }).fill("planner@example.test");
  await page.getByLabel("Password", { exact: true }).fill("synthetic-planning-password");
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  const library = page.getByRole("region", { name: "My Library", exact: true });
  const correction = `Correct ${mode} title for ${source.title}`;
  async function review() {
    await library.getByRole("button", { name: correction, exact: true }).click();
    const panel = library.getByRole("region", { name: correction, exact: true });
    await panel.getByLabel("Find the intended title").fill("synthetic");
    await panel.getByRole("button", { name: "Search titles", exact: true }).click();
    await expect(panel.getByRole("button", { name: tracked.title + " · Combine watch histories", exact: true })).toBeEnabled();
    await panel.getByRole("button", { name: targetOption, exact: true }).click();
    await panel.getByRole("button", { name: "Back to search results" }).click();
    await panel.getByRole("button", { name: targetOption, exact: true }).click();
    await expect(panel.getByText(`Replace the ${progress.status} entry`)).toContainText(target.title);
    const confirm = panel.getByRole("button", { name: confirmName });
    await expect(confirm).toBeDisabled();
    await panel.getByRole("checkbox", { name: /Keep my episode progress/ }).check();
    if (progress.entry.rating) {
      await expect(confirm).toBeDisabled();
      await panel.getByRole("checkbox", { name: "Keep my series rating of 4 out of 5." }).check();
    }
    if (progress.entry.watchCycle === 2) {
      await expect(confirm).toBeDisabled();
      await panel.getByRole("checkbox", { name: "Keep my archived viewing passes" }).check();
    }
    if (progress.entry.seasonRating) {
      await expect(confirm).toBeDisabled();
      await panel.getByRole("checkbox", { name: "Keep my season rating of 3 out of 5." }).check();
    }
    if (planningVersion) {
      await expect(confirm).toBeDisabled();
      await panel.getByRole("checkbox", { name: "Replace my existing Planning entry if it has no saved activity" }).check();
    }
    await expect(confirm).toBeEnabled();
    return panel;
  }
  const initial = await review();
  expect(requests).toEqual([]);
  await initial.getByRole("button", { name: confirmName }).click();
  await expect(initial.getByRole("alert")).toContainText("Refresh the library");
  await initial.getByRole("button", { name: "Cancel correction" }).click();
  await library.getByRole("button", { name: "Refresh", exact: true }).click();
  const next = await review();
  await next.getByRole("checkbox", { name: "Keep my existing note, if any" }).check();
  await next.getByRole("button", { name: confirmName }).click();
  await expect(next.getByRole("alert")).toContainText("Choose a title with a known episode total");
  await next.getByRole("button", { name: confirmName }).click();
  if (progress.entry.seasonRating) {
    await expect(next.getByRole("alert")).toContainText("matching sourced season and part");
    await next.getByRole("button", { name: confirmName }).click();
  }
  await expect(library.getByRole("heading", { name: target.title, exact: true })).toBeVisible();
  await expect(library.getByRole("heading", { name: source.title, exact: true })).toHaveCount(0);
  const approvals = { ...(planningVersion ? { replacePlanningUpdatedAt: planningVersion } : {}), ...(progress.entry.rating ? { keepSeriesRating: true } : {}), ...(progress.entry.watchCycle === 2 ? { keepHistory: true } : {}), ...(progress.entry.seasonRating ? { keepSeasonRating: true } : {}) };
  expect(requests).toEqual([
    { targetAnimeId: target.id, expectedUpdatedAt: oldVersion, keepProgress: true, ...approvals },
    { targetAnimeId: target.id, expectedUpdatedAt: reviewedVersion, keepNote: true, keepProgress: true, ...approvals },
    { targetAnimeId: target.id, expectedUpdatedAt: reviewedVersion, keepNote: true, keepProgress: true, ...approvals },
    ...(progress.entry.seasonRating ? [{ targetAnimeId: target.id, expectedUpdatedAt: reviewedVersion, keepNote: true, keepProgress: true, ...approvals }] : []),
  ]);
});

test("combining two watch histories reviews both versions and conflicting ratings", async ({ page }) => {
  const source = {
    id: "synthetic-source-entry", animeId: "10000000-0000-4000-8000-000000000011",
    title: "Synthetic original", watchStatus: "WATCHING", episodesWatched: 2, rating: 5, updatedAt: "2026-01-01T00:00:00Z",
  };
  const target = {
    id: "synthetic-target-entry", animeId: "10000000-0000-4000-8000-000000000012",
    title: "Synthetic destination", watchStatus: "WATCHING", episodesWatched: 3, rating: 3, updatedAt: "2026-01-02T00:00:00Z",
  };
  const combined = { ...target, id: "synthetic-combined-entry", episodesWatched: 4, rating: 5 };
  let saved = false;
  await page.route("**/api/v1**", async route => {
    const request = route.request();
    const path = new URL(request.url()).pathname.replace("/api/v1", "");
    const headers = {
      "Access-Control-Allow-Origin": "http://127.0.0.1:3000",
      "Access-Control-Allow-Headers": "Content-Type, Authorization",
      "Access-Control-Allow-Methods": "GET, POST, OPTIONS",
    };
    const reply = (json: unknown, status = 200) => route.fulfill({ status, headers, json });
    if (request.method() === "OPTIONS") return route.fulfill({ status: 204, headers });
    if (path === "") return reply({ authenticationRequired: true });
    if (path === "/auth/login") return reply({
      token: "a".repeat(43), expiresAt: new Date(Date.now() + 60_000).toISOString(),
      user: { id: "synthetic", email: "combine@example.test", emailVerified: true },
    });
    if (path === "/tracker") return reply({ items: saved ? [combined] : [source, target] });
    if (path === "/anime") return reply({ items: [{ id: target.animeId, title: target.title }] });
    if (path === "/tracker/" + source.id + "/combine") {
      expect(request.postDataJSON()).toEqual({
        targetAnimeId: target.animeId, expectedUpdatedAt: source.updatedAt,
        destinationUpdatedAt: target.updatedAt, ratingPreference: "source",
      });
      saved = true;
      return reply(combined);
    }
    return reply({ error: "not_found" }, 404);
  });
  await page.goto("/");
  await page.getByLabel("Email", { exact: true }).fill("combine@example.test");
  await page.getByLabel("Password", { exact: true }).fill("synthetic-combination-password");
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  const library = page.getByRole("region", { name: "My Library", exact: true });
  const correction = "Correct watching title for " + source.title;
  await library.getByRole("button", { name: correction, exact: true }).click();
  const panel = library.getByRole("region", { name: correction, exact: true });
  await panel.getByLabel("Find the intended title").fill("synthetic");
  await panel.getByRole("button", { name: "Search titles", exact: true }).click();
  await panel.getByRole("button", { name: target.title + " · Combine watch histories", exact: true }).click();
  const confirm = panel.getByRole("button", { name: "Confirm combination" });
  await expect(confirm).toBeDisabled();
  await panel.getByRole("combobox", { name: "Choose which ratings to keep where they differ" }).selectOption("source");
  await confirm.click();
  await expect(library.getByText(source.title, { exact: true })).toHaveCount(0);
  await expect(library.getByText(target.title, { exact: true })).toBeVisible();
  expect(saved).toBe(true);
});
