import { expect, test } from "@playwright/test";

for (const assisted of [false, true]) {
test(`${assisted ? "model-assisted" : "deterministic"} catalog questions show reviewed evidence`, async ({ page }) => {
  const id = "10000000-0000-4000-8000-000000000001";
  const title = "Synthetic evidence";
  const secondID = "10000000-0000-4000-8000-000000000002";
  const secondTitle = "Synthetic comparison";
  const retryQuestion = "Was the selected episode already released?";
  let failedModelCalls = 0;
  let catalogRetries = 0;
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
    if (path === "") return reply({ authenticationRequired: assisted, assistedCatalogAnalysisAvailable: assisted });
    if (path === "/auth/login") return reply({
      token: "a".repeat(43),
      expiresAt: new Date(Date.now() + 60_000).toISOString(),
      user: { id: "analyst", email: "analyst@example.test", displayName: "Analyst", emailVerified: true },
    });
    if (path === "/anime") return reply({
      items: url.searchParams.get("q") === "Synthetic" ? [{ id, title }, { id: secondID, title: secondTitle }] : [],
    });
    if (path === "/tracker") return reply({ items: [{ id: "entry", animeId: id, title, watchStatus: "PLANNING", episodesWatched: 0 }] });
    if (path === "/anime/" + id + "/details") {
      return reply({
        anime: { id, title, episodeCountKnown: true, synopsis: "Synthetic spoiler" },
        genres: [], studios: [], tags: [], synonyms: [], relations: [], episodes: [],
      });
    }
    if (assisted && request.method() === "POST" && path.startsWith("/analysis/catalog") &&
      request.postDataJSON().question === retryQuestion) {
      if (path === "/analysis/catalog/assisted") {
        failedModelCalls++;
        expect(request.postDataJSON()).toEqual({
          question: retryQuestion, animeIds: [id, secondID],
          releaseScope: { episodeNumber: 2, track: failedModelCalls === 1 ? "DUB" : "SUB" },
        });
        return reply({ error: "analysis_unavailable" }, 503);
      }
      catalogRetries++;
      expect(request.postDataJSON()).toEqual({
        question: retryQuestion, animeIds: [id, secondID], releaseScope: { episodeNumber: 2, track: "SUB" },
      });
      return reply({ engine: "catalog-facts-v1", topicMatched: true, items: [
        { animeId: id, title, evidence: [{ field: "confirmedReleases", values: [] }] },
        { animeId: secondID, title: secondTitle, evidence: [{ field: "confirmedReleases", values: [] }] },
      ] });
    }
    if (path === "/analysis/catalog" && request.postDataJSON().topics) {
      expect(request.postDataJSON()).toEqual({ topics: ["episodeCount"], animeIds: [id] });
      return reply({ engine: "catalog-facts-v1", topicMatched: true, items: [
        { animeId: id, title, evidence: [{ field: "episodeCount", values: ["0"], provider: "synthetic-direct" }] },
      ] });
    }
    if (path === (assisted ? "/analysis/catalog/assisted" : "/analysis/catalog")) {
      if (assisted) expect(request.headers().authorization).toBe("Bearer " + "a".repeat(43));
      const payload = request.postDataJSON();
      if (!assisted && payload.animeIds.length === 2) {
        expect(payload).toEqual({ question: "How many episodes and which genres?", animeIds: [id, secondID] });
        return reply({ engine: "catalog-facts-v1", topicMatched: true, comparisons: [{field: "episodeCount", difference: -12, animeIds: [id, secondID]}], sharedEvidence: [{ field: "genres", values: ["Adventure"] }], items: [
          { animeId: id, title, evidence: [{ field: "episodeCount", values: ["0"] }, { field: "genres", values: ["Adventure", "Drama"] }] },
          { animeId: secondID, title: secondTitle, evidence: [{ field: "episodeCount", values: ["12"] }, { field: "genres", values: ["Adventure"] }] },
        ] });
      }
      if (payload.question === "What has been confirmed and what is scheduled?") {
        expect(payload.animeIds).toEqual([id]);
        return reply({ engine: "catalog-facts-v1", topicMatched: true, items: [{ animeId: id, title, evidence: [
          { field: "confirmedReleases", values: [], episodeFacts: [{ number: 1, track: "SUB", time: "2026-01-01T00:00:00Z", provider: "synthetic-confirmed" }],
            confirmedEpisodeDates: [{ number: 3, date: "2026-01-02", provider: "synthetic-secondary-date", reference: "https://example.test/reviewed-release" }] },
          { field: "upcomingSchedule", values: [], episodeFacts: [{ number: 2, track: "DUB", time: "2027-01-01T00:00:00Z", provider: "synthetic-prediction" }] },
        ] }] });
      }
      if (payload.question === "Is the selected track scheduled?") {
        expect(payload).toEqual({ question: "Is the selected track scheduled?", animeIds: [id], releaseScope: { episodeNumber: 2, track: "DUB" } });
        return reply({ engine: "catalog-facts-v1", topicMatched: true, items: [{ animeId: id, title, evidence: [
          { field: "upcomingSchedule", values: [], episodeFacts: [{ number: 2, track: "DUB", time: "2027-01-01T00:00:00Z", provider: "synthetic-scoped" }] },
        ] }] });
      }
      if (!assisted && payload.question === "لول‌آپش خارج از بازیه یا داخل بازی؟") {
        expect(payload).toEqual({ question: "لول‌آپش خارج از بازیه یا داخل بازی؟", animeIds: [id] });
        return reply({ engine: "catalog-facts-v1", topicMatched: true, items: [{ animeId: id, title, evidence: [
          { field: "curatedFeatures", values: [], requestedCuratedFeatures: [
            { key: "power.leveling_outside_game", name: "Leveling outside a game" },
            { key: "power.leveling_in_game", name: "In-game progression" },
          ], curatedFeatures: [
            { key: "power.leveling_outside_game", name: "Leveling outside a game", confidence: 0.8, observedAt: "2026-01-01T00:00:00Z" },
          ] },
        ] }] });
      }
      if (payload.question === "Which traits are reviewed?") {
        expect(payload).toEqual({ question: "Which traits are reviewed?", animeIds: [id] });
        return reply({ engine: "catalog-facts-v1", topicMatched: true, items: [{ animeId: id, title, evidence: [
          { field: "curatedFeatures", values: [], truncated: true, curatedFeatures: [
            { key: "synthetic.reviewed", name: "Synthetic reviewed trait", confidence: 0.8, observedAt: "2026-01-01T00:00:00Z" },
          ] },
        ] }] });
      }
      if (payload.question === "Which season is this?") {
        expect(payload).toEqual({ question: "Which season is this?", animeIds: [id] });
        return reply({ engine: "catalog-facts-v1", topicMatched: true, items: [{ animeId: id, title, evidence: [
          { field: "season", values: ["FALL"], provider: "synthetic-quarter" },
          { field: "installment", values: [], provider: "synthetic-installments", installment: { seasonNumber: 3, partNumber: 2 } },
        ] }] });
      }
      if (payload.question === "Who directed this?") {
        expect(payload).toEqual({ question: "Who directed this?", animeIds: [id] });
        return reply({ engine: "catalog-facts-v1", topicMatched: true, items: [{ animeId: id, title, evidence: [
          { field: "staffCredits", values: [], provider: "synthetic-credits", staffCredits: [
            { name: "Synthetic Person", role: "Director" },
          ] },
        ] }] });
      }
      if (payload.question === "Which sequel is recorded?") {
        expect(payload.animeIds).toEqual([id]);
        return reply({ engine: "catalog-facts-v1", topicMatched: true, items: [{ animeId: id, title, evidence: [
          { field: "continuity", values: [], truncated: true, continuityFacts: [
            { animeId: secondID, title: secondTitle, relation: "SEQUEL", providers: ["synthetic-continuity"] },
          ] },
        ] }] });
      }
      expect(payload).toEqual({ question: "How many episodes?", animeIds: [id] });
      return reply({
        engine: "catalog-facts-v1", model: assisted ? "synthetic-model" : undefined, topicMatched: true, items: [
          { animeId: id, title, evidence: [{ field: "episodeCount", values: ["0"], provider: "synthetic-review" }] },
        ],
      });
    }
    return reply({ error: "not_found" }, 404);
  });
  await page.goto("/");
  if (assisted) {
    await page.getByLabel("Email", { exact: true }).fill("analyst@example.test");
    await page.getByLabel("Password", { exact: true }).fill("synthetic-analyst-password");
    await page.getByRole("button", { name: "Sign in", exact: true }).click();
  }
  await page.getByRole("button", { name: "View catalog details " + title }).click();
  await page.getByText("Ask about catalog facts", { exact: true }).click();
  await page.getByLabel("Question about this title").fill("How many episodes?");
  const mode = page.getByRole("checkbox", { name: "Let OpenAI select topics using your question" });
  if (assisted) {
    await expect(mode).not.toBeChecked();
    await mode.check();
  } else {
    await expect(mode).toHaveCount(0);
  }
  await page.getByRole("button", { name: "Show evidence" }).click();
  const evidence = page.getByRole("region", { name: "Catalog evidence" });
  await expect(evidence.getByText("Episode count", { exact: true })).toBeVisible();
  await expect(evidence.getByText("0", { exact: true })).toBeVisible();
  await expect(evidence.getByText("Source: synthetic-review")).toBeVisible();
  if (assisted) await expect(evidence.getByText("Topics selected by synthetic-model")).toBeVisible();
  await expect(page.getByText("Synthetic spoiler")).toHaveCount(0);
  if (!assisted) {
    await page.getByLabel("Question about this title").fill("لول‌آپش خارج از بازیه یا داخل بازی؟");
    await page.getByRole("button", { name: "Show evidence" }).click();
    await expect(evidence.getByText("Leveling outside a game · Reviewed · 80% curator confidence", { exact: false })).toBeVisible();
    await expect(evidence.getByText("In-game progression · No positive review shown (unknown)", { exact: true })).toBeVisible();
  }

  await page.getByLabel("Question about this title").fill("Who directed this?");
  await page.getByRole("button", { name: "Show evidence" }).click();
  await expect(evidence.getByText("Reviewed staff credits", { exact: true })).toBeVisible();
  await expect(evidence.getByText("Synthetic Person · Director", { exact: true })).toBeVisible();
  await expect(evidence.getByText("Source: synthetic-credits")).toBeVisible();
  await page.getByLabel("Question about this title").fill("Which season is this?");
  await page.getByRole("button", { name: "Show evidence" }).click();
  await expect(evidence.getByText("Sourced installment", { exact: true })).toBeVisible();
  await expect(evidence.getByText("Season 3 · Part 2", { exact: true })).toBeVisible();
  await expect(evidence.getByText("Source: synthetic-installments")).toBeVisible();
  await expect(evidence.getByText("FALL", { exact: true })).toBeVisible();
  await page.getByLabel("Question about this title").fill("Which traits are reviewed?");
  await page.getByRole("button", { name: "Show evidence" }).click();
  await expect(evidence.getByText(/Synthetic reviewed trait · 80% curator confidence/)).toBeVisible();
  await expect(evidence.getByText("Curated evidence is limited", { exact: false })).toBeVisible();
  if (!assisted) {
    await page.getByLabel("Question about this title").fill("What has been confirmed and what is scheduled?");
    await page.getByRole("button", { name: "Show evidence" }).click();
    await expect(evidence.getByText("Confirmed releases", { exact: true })).toBeVisible();
    await expect(evidence.getByText("Upcoming schedule (unconfirmed)", { exact: true })).toBeVisible();
    await expect(evidence.getByText("Source: synthetic-confirmed")).toBeVisible();
    await expect(evidence.getByText("2026-01-02")).toBeVisible();
    await expect(evidence.getByText(/Time and track unknown/)).toBeVisible();
    await expect(evidence.getByText(/Secondary source: synthetic-secondary-date/)).toBeVisible();
    await expect(evidence.getByRole("link", { name: "Release source" })).toHaveAttribute("href", "https://example.test/reviewed-release");
    await expect(evidence.getByText("Source: synthetic-prediction")).toBeVisible();
    await page.getByLabel("Question about this title").fill("Which sequel is recorded?");
    await page.getByRole("button", { name: "Show evidence" }).click();
    await expect(evidence.getByText("Direct continuity", { exact: true })).toBeVisible();
    await expect(evidence.getByText("Sequel · " + secondTitle)).toBeVisible();
    await expect(evidence.getByText("Source: synthetic-continuity")).toBeVisible();
    await expect(evidence.getByText("Continuity evidence is limited")).toBeVisible();
    await page.getByText("Narrow to release evidence", { exact: true }).click();
    const episode = page.getByLabel("Episode number", { exact: true });
    const track = page.getByRole("combobox", { name: "Release track", exact: true });
    await episode.fill("2");
    await track.selectOption("DUB");
    await page.getByLabel("Question about this title").fill("Is the selected track scheduled?");
    await page.getByRole("button", { name: "Show evidence" }).click();
    await expect(evidence.getByText("Source: synthetic-scoped")).toBeVisible();
    const submittedScope = evidence.getByText("Release evidence for episode 2 · DUB", { exact: true });
    await expect(submittedScope).toBeVisible();
    await episode.clear();
    await track.selectOption("");
    await expect(submittedScope).toBeVisible();
    await page.getByLabel("Question about this title").fill("How many episodes?");
  }
  if (!assisted) {
    await page.getByText("Compare with another title", { exact: true }).click();
    await page.getByLabel("Find a comparison title").fill("Synthetic");
    await page.getByRole("button", { name: "Search titles", exact: true }).click();
    await page.getByRole("button", { name: secondTitle, exact: true }).click();
    await page.getByLabel("Question about these titles").fill("How many episodes and which genres?");
    await page.getByRole("button", { name: "Show evidence" }).click();
    await expect(evidence.getByText("Release evidence for episode 2 · DUB", { exact: true })).toHaveCount(0);
    await expect(evidence.getByRole("heading", { name: title, exact: true })).toBeVisible();
    await expect(evidence.getByRole("heading", { name: secondTitle, exact: true })).toBeVisible();
    await expect(evidence.getByText("12", { exact: true })).toBeVisible();
    await expect(evidence.getByText(title + " has 12 fewer episodes than " + secondTitle + ".")).toBeVisible();
    await expect(evidence.getByText("Shared genres", { exact: true }).locator("..")).toContainText("Adventure");
    await page.getByRole("button", { name: "Remove comparison" }).click();
    await expect(evidence).toHaveCount(0);
  }
  if (assisted) {
    await page.getByText("Compare with another title", { exact: true }).click();
    await page.getByLabel("Find a comparison title").fill("Synthetic");
    await page.getByRole("button", { name: "Search titles", exact: true }).click();
    await page.getByRole("button", { name: secondTitle, exact: true }).click();
    await page.getByText("Narrow to release evidence", { exact: true }).click();
    await page.getByLabel("Episode number", { exact: true }).fill("2");
    const track = page.getByRole("combobox", { name: "Release track", exact: true });
    const retry = page.getByRole("button", { name: "Retry without AI" });
    await track.selectOption("DUB");
    await page.getByLabel("Question about these titles").fill(retryQuestion);
    await page.getByRole("button", { name: "Show evidence" }).click();
    await expect(retry).toBeVisible();
    expect(catalogRetries).toBe(0);
    await track.selectOption("SUB");
    await expect(retry).toHaveCount(0);
    await page.getByRole("button", { name: "Show evidence" }).click();
    await expect(retry).toBeVisible();
    expect(catalogRetries).toBe(0);
    await retry.click();
    await expect(evidence.getByText("Retried without AI", { exact: true })).toBeVisible();
    await expect(evidence.getByText("Release evidence for episode 2 · SUB", { exact: true })).toBeVisible();
    await expect(evidence.getByRole("heading", { name: secondTitle, exact: true })).toBeVisible();
    expect(failedModelCalls).toBe(2);
    expect(catalogRetries).toBe(1);
    await page.getByRole("button", { name: "Remove comparison" }).click();
  }
  await page.getByRole("combobox", { name: "Evidence topic", exact: true }).selectOption("episodeCount");
  await expect(page.getByLabel("Question about this title")).toHaveCount(0);
  await expect(mode).toHaveCount(0);
  await page.getByRole("button", { name: "Show evidence" }).click();
  await expect(evidence.getByText("Source: synthetic-direct")).toBeVisible();
});
}

test("typed episode is only a local suggestion until the reader accepts it", async ({ page }) => {
  const id = "10000000-0000-4000-8000-000000000001";
  const title = "Synthetic one-season title";
  const question = "قسمت ۲ فصل اول کی پخش شد؟";
  const posted: unknown[] = [];
  await page.route("**/api/v1**", async route => {
    const req = route.request();
    const path = new URL(req.url()).pathname.replace("/api/v1", "");
    const headers = {
      "Access-Control-Allow-Origin": "http://127.0.0.1:3000",
      "Access-Control-Allow-Headers": "Content-Type, Authorization",
      "Access-Control-Allow-Methods": "GET, POST, OPTIONS",
    };
    const reply = (json: unknown, status = 200) => route.fulfill({ status, headers, json });
    if (req.method() === "OPTIONS") return route.fulfill({ status: 204, headers });
    if (path === "") return reply({ authenticationRequired: false });
    if (path === "/anime") return reply({ items: [{ id, title }] });
    if (path === "/tracker") return reply({ items: [] });
    if (path === "/anime/" + id + "/details") return reply({
      anime: { id, title, episodeCountKnown: false }, genres: [], studios: [], tags: [], synonyms: [], relations: [], episodes: [],
    });
    if (path === "/analysis/catalog") {
      const body = req.postDataJSON();
      posted.push(body);
      return reply({ engine: "catalog-facts-v1", topicMatched: true, items: [{ animeId: id, title, evidence: [{
        field: "confirmedReleases", values: [],
        confirmedEpisodeDates: body.releaseScope?.episodeNumber === 2 && !body.releaseScope.track
          ? [{ number: 2, date: "2021-01-08", reference: "https://example.test/two" }] : [],
      }] }] });
    }
    return reply({ error: "not_found" }, 404);
  });
  await page.goto("/");
  await page.getByPlaceholder("Search starter catalog…").fill(title);
  await page.getByRole("button", { name: "View catalog details " + title, exact: true }).click();
  await page.getByText("Ask about catalog facts", { exact: true }).click();
  const input = page.getByLabel("Question about this title", { exact: true });
  const button = page.getByRole("button", { name: "Use episode 2 for release evidence", exact: true });
  await input.fill(question);
  await expect(button).toBeVisible();
  expect(posted).toHaveLength(0);
  await page.getByRole("button", { name: "Show evidence", exact: true }).click();
  const evidence = page.getByRole("region", { name: "Catalog evidence", exact: true });
  await expect(evidence.getByText("Unknown", { exact: true })).toBeVisible();
  await expect(evidence.getByText(/2021-01-08/)).toHaveCount(0);
  expect(posted).toEqual([{ question, animeIds: [id] }]);

  await page.getByText("Narrow to release evidence", { exact: true }).click();
  await page.getByRole("combobox", { name: "Release track", exact: true }).selectOption("DUB");
  await button.focus();
  await page.keyboard.press("Enter");
  const episode = page.getByLabel("Episode number", { exact: true });
  await expect(episode).toBeFocused();
  await expect(episode).toHaveValue("2");
  await expect(page.getByRole("combobox", { name: "Release track", exact: true })).toHaveValue("DUB");
  expect(posted).toHaveLength(1);
  await page.getByRole("button", { name: "Show evidence", exact: true }).click();
  await expect(evidence.getByText("Release evidence for episode 2 · DUB", { exact: true })).toBeVisible();
  expect(posted[1]).toEqual({ question, animeIds: [id], releaseScope: { episodeNumber: 2, track: "DUB" } });
  await expect(evidence.getByText(/2021-01-01/)).toHaveCount(0);

  await input.fill("When did episode 3 air?");
  await expect(episode).toHaveValue("2");
  await expect(page.getByRole("button", { name: "Use episode 3 for release evidence", exact: true })).toHaveCount(0);
  await episode.fill("");
  await expect(page.getByRole("button", { name: "Use episode 3 for release evidence", exact: true })).toBeVisible();
  await input.fill("When did episodes 3 and 4 air?");
  await expect(page.getByRole("button", { name: /Use episode.+for release evidence/ })).toHaveCount(0);

  const track = page.getByRole("combobox", { name: "Release track", exact: true });
  await track.selectOption("");
  await episode.fill("2");
  const dubbedQuestion = "قسمت ۲ دوبله کی منتشر شد؟";
  await input.fill(dubbedQuestion);
  const useDub = page.getByRole("button", { name: "Use DUB for release evidence", exact: true });
  await expect(useDub).toBeVisible();
  expect(posted).toHaveLength(2);
  await useDub.focus();
  await page.keyboard.press("Enter");
  await expect(track).toBeFocused();
  await expect(track).toHaveValue("DUB");
  await expect(episode).toHaveValue("2");
  expect(posted).toHaveLength(2);
  await expect(evidence).toHaveCount(0);
  await page.getByRole("button", { name: "Show evidence", exact: true }).click();
  await expect(evidence.getByText("Release evidence for episode 2 · DUB", { exact: true })).toBeVisible();
  await expect(evidence.getByText("Unknown", { exact: true })).toBeVisible();
  expect(posted[2]).toEqual({ question: dubbedQuestion, animeIds: [id], releaseScope: { episodeNumber: 2, track: "DUB" } });

  await input.fill("When did the subbed episode air?");
  await expect(track).toHaveValue("DUB");
  await expect(page.getByRole("button", { name: "Use SUB for release evidence", exact: true })).toHaveCount(0);
  await track.selectOption("");
  await expect(page.getByRole("button", { name: "Use SUB for release evidence", exact: true })).toBeVisible();
  await input.fill("When did the sub and dub air?");
  await expect(page.getByRole("button", { name: /Use (?:SUB|DUB) for release evidence/ })).toHaveCount(0);
});
