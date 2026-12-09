import { expect, test } from "@playwright/test";

test("status-only films do not offer episode edits or block legacy film and TV progress", async ({ page }) => {
  const fixtures = [
    { id: "film", title: "Status Only Film", mediaType: "MOVIE", episodesWatched: 0 },
    { id: "legacy", title: "Legacy Film", mediaType: "MOVIE", episodesWatched: 1 },
    { id: "known", title: "Film with Known Episodes", mediaType: "MOVIE", episodesWatched: 0, totalEpisodes: 2 },
    { id: "stored", title: "Film with Retained Total", mediaType: "MOVIE", episodesWatched: 0, storedEpisodeTotal: 1 },
    { id: "exact", title: "Film with Exact Progress", mediaType: "MOVIE", episodesWatched: 0, exactProgress: true },
    { id: "tv", title: "TV without a Total", mediaType: "TV", episodesWatched: 0 },
    { id: "unknown", title: "Unknown Format", episodesWatched: 0 },
  ];
  const entries = fixtures.map(f => ({ ...f, animeId: "anime-" + f.id, watchStatus: "WATCHING", watchCycle: 1 }));
  const mutations: unknown[] = [];
  await page.route("http://localhost:8080/api/v1**", async route => {
    const req = route.request();
    const path = new URL(req.url()).pathname.replace("/api/v1", "");
    const headers = {
      "Access-Control-Allow-Origin": "http://127.0.0.1:3000",
      "Access-Control-Allow-Headers": "Authorization, Content-Type",
      "Access-Control-Allow-Methods": "GET, POST, PATCH, OPTIONS",
    };
    const send = (json: unknown) => route.fulfill({ status: 200, headers, json });
    if (req.method() === "OPTIONS") return route.fulfill({ status: 204, headers });
    if (path === "") return send({ authenticationRequired: true });
    if (path === "/auth/login") return send({
      token: "synthetic-token",
      expiresAt: new Date(Date.now() + 60000).toISOString(),
      user: { id: "synthetic-owner", email: "movie@example.test", emailVerified: true },
    });
    if (path === "/tracker") return send({ items: entries });
    if (path === "/tracker/film" && req.method() === "PATCH") {
      const body = req.postDataJSON();
      mutations.push(body);
      entries[0].watchStatus = body.watchStatus;
      return send(entries[0]);
    }
    return send({ items: [] });
  });

  await page.goto("/");
  await page.getByLabel("Email", { exact: true }).fill("movie@example.test");
  await page.getByLabel("Password", { exact: true }).fill("synthetic-password");
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  const library = page.getByRole("region", { name: "My Library" });
  const card = (name: string) => library.getByRole("article").filter({ has: page.getByRole("heading", { name, exact: true }) });
  const movie = card("Status Only Film");
  const episodeButton = (name: string) => card(name).getByRole("button", { name: "+1 episode", exact: true });
  await expect(movie.getByText("Film · tracked by watch status", { exact: true })).toBeVisible();
  await expect(episodeButton("Status Only Film")).toHaveCount(0);
  await expect(movie.getByRole("button", { name: /Edit watched episodes/ })).toHaveCount(0);
  await expect(movie.getByLabel("Rating Status Only Film")).toBeEnabled();

  for (const name of ["Legacy Film", "Film with Known Episodes", "Film with Retained Total", "TV without a Total", "Unknown Format"]) {
    await expect(episodeButton(name)).toBeEnabled();
  }
  await expect(episodeButton("Film with Exact Progress")).toBeDisabled();

  const status = movie.getByRole("combobox").first();
  await status.selectOption("COMPLETED");
  await expect(status).toHaveValue("COMPLETED");
  expect(mutations).toEqual([{ watchStatus: "COMPLETED", expectedCycle: 1 }]);

  await library.getByRole("button", { name: "Edit multiple entries" }).click();
  const selectMovie = movie.getByRole("checkbox", { name: "Select Status Only Film for bulk edit" });
  const selectTV = card("TV without a Total").getByRole("checkbox", { name: "Select TV without a Total for bulk edit" });
  const advance = library.getByRole("button", { name: "Add one watched episode to selected" });
  await selectMovie.check();
  await expect(advance).toBeDisabled();
  await library.getByLabel("Bulk watch status").selectOption("COMPLETED");
  await expect(library.getByRole("button", { name: "Apply status to selected" })).toBeEnabled();
  await selectTV.check();
  await expect(advance).toBeDisabled();
  await selectMovie.uncheck();
  await expect(advance).toBeEnabled();

  await page.getByLabel("Library progress mode", { exact: true }).selectOption("COUNT");
  await expect(movie).toHaveCount(0);
  await expect(card("TV without a Total")).toBeVisible();
});
