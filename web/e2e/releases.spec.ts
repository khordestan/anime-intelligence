import { test, expect, type Page } from "@playwright/test";

const anime = "10000000-0000-4000-8000-000000000001";
const correctedAnime = "10000000-0000-4000-8000-000000000002";
const film = "10000000-0000-4000-8000-000000000003";
const followCreatedAt = "2026-01-02T00:00:00Z";
async function mockReleases(page: Page, holdFirst = false, history = false, backlog = false, pagedFollows = false, typedNotices = false, destination: "unused" | "matching" | "differing" = "unused", catalogFilm = false) {
  let issued = 0;
  let release = () => {};
  let blocked = false;
  let historyFailed = false;
  let latestChecks = 0;
  let followPageFailed = false;
  let rejectCorrection = true;
  let rejectFilmLookup = catalogFilm;
  const calls: { path: string; query: string; method: string; token: string; body: unknown }[] = [];
  const follows = new Map<string, { animeId: string; title: string; track: string; scope?: string; scheduleNotices?: boolean; createdAt?: string }[]>();
  const emailConsent = new Map<string, string | null>();
  const notices = new Map<string, { id: string; title: string; body: string; createdAt: string; readAt?: string; retracted?: boolean; revisedReleaseAt?: string; provider?: string; animeId?: string; animeTitle?: string }[]>();
  await page.route("http://localhost:8080/api/v1**", async route => {
    const request = route.request();
    const url = new URL(request.url());
    const path = url.pathname.replace("/api/v1", "");
    const token = (request.headers().authorization ?? "").replace("Bearer ", "");
    const headers = {
      "Access-Control-Allow-Origin": "http://127.0.0.1:3000",
      "Access-Control-Allow-Headers": "Authorization, Content-Type",
      "Access-Control-Allow-Methods": "GET, POST, PATCH, PUT, DELETE, OPTIONS",
    };
    const respond = (body: unknown, status = 200) => route.fulfill({ status, headers, contentType: "application/json", body: JSON.stringify(body) });
    if (request.method() === "OPTIONS") return route.fulfill({ status: 204, headers });
    calls.push({ path, query: url.search, method: request.method(), token, body: request.postData() ? request.postDataJSON() : undefined });
    if (path === "") return respond({ authenticationRequired: true, identityDeliveryAvailable: false });
    if (path === "/anime") return respond({ items: url.searchParams.get("q") === "Synthetic Corrected"
      ? [{ id: correctedAnime, title: "Synthetic Corrected", mediaType: "TV", releaseYear: 2026 }]
      : [{ id: anime, title: "Synthetic Release Sky", mediaType: "TV" }] });
    if (path === "/auth/login") {
      const id = String(++issued);
      const token = id.padStart(43, "a");
      follows.set(token, pagedFollows && issued === 1 ? [{ animeId: anime, title: "Synthetic Release Sky", track: "DUB", scope: "FRANCHISE" }] : []);
      if (destination !== "unused" && issued === 1) follows.get(token)?.push({
        animeId: correctedAnime, title: "Synthetic Corrected", track: destination === "differing" ? "SUB" : "DUB", scope: destination === "differing" ? "ANIME" : "FRANCHISE",
        scheduleNotices: destination !== "differing", createdAt: "2025-12-01T00:00:00Z",
      });
      notices.set(token, issued === 1 ? [{ id: "notice-one", animeId: anime, animeTitle: "Synthetic Release Sky", title: "New episode released", body: "Private synthetic release for account one", retracted: typedNotices, revisedReleaseAt: typedNotices ? followCreatedAt : undefined, provider: typedNotices ? "synthetic-provider" : undefined, createdAt: new Date().toISOString() }] : []);
      if (typedNotices && issued === 1) notices.get(token)?.push({
        id: "notice-schedule", title: "Release delayed", body: "Synthetic reviewed delay", createdAt: new Date().toISOString(),
      });
      return respond({ token, user: { id, email: request.postDataJSON().email, displayName: "", emailVerified: true }, expiresAt: new Date(Date.now() + 86_400_000).toISOString() });
    }
    if (catalogFilm && ["/anime/" + anime + "/details", "/anime/" + film + "/details"].includes(path)) {
      const movie = path.includes(film);
      return respond({
        anime: { id: movie ? film : anime, title: movie ? "Synthetic Movie Sequel" : "Synthetic Release Sky", mediaType: movie ? "MOVIE" : "TV" },
        genres: [], studios: [], synonyms: [], tags: [], externalIds: [], episodes: [],
        relations: movie ? [] : [{ animeId: film, title: "Synthetic Movie Sequel", type: "SEQUEL", mediaType: "MOVIE", status: "ANNOUNCED" }],
      });
    }
    if (!follows.has(token)) return respond({ error: "unauthorized" }, 401);
    if (path === "/auth/logout") return route.fulfill({ status: 204, headers });
    if (path === "/anime/" + anime + "/details") return respond({
      anime: { id: anime, title: "Synthetic Release Sky", mediaType: "TV" },
      genres: [], studios: [], synonyms: [], tags: [], externalIds: [], relations: [], episodes: [],
    });
    if (path === "/tracker") return respond({ items: [{ id: "entry", animeId: anime, title: "Synthetic Release Sky", watchStatus: "WATCHING", episodesWatched: 1 }] });
    if (path === "/releases/email-consent") {
      if (request.method() === "PUT") {
        emailConsent.set(token, request.postDataJSON().enabled ? new Date().toISOString() : null);
      }
      return respond({ enabledSince: emailConsent.get(token) ?? null });
    }
    if (path === "/follows") {
      if (pagedFollows && token.endsWith("1")) {
        expect(url.searchParams.get("limit")).toBe("50");
        if (url.searchParams.get("cursor") === "older-follows") {
          if (!followPageFailed) {
            followPageFailed = true;
            return respond({ error: "synthetic_retry" }, 500);
          }
          return respond({ items: follows.get(token) });
        }
        return respond({
          items: [{ animeId: "other", title: "Newest synthetic follow", track: "SUB" }],
          nextCursor: "older-follows",
        });
      }
      return respond({ items: follows.get(token) });
    }
    if (path === "/follows/" + anime + "/relink") {
      if (rejectCorrection) {
        rejectCorrection = false;
        return respond({ error: "follow_relink_conflict" }, 409);
      }
      const current = follows.get(token)?.find(item => item.animeId === anime);
      if (!current) return respond({ error: "follow_relink_conflict" }, 409);
      const otherFollows = follows.get(token)?.filter(item => item.animeId !== anime) ?? [];
      if (destination === "unused") otherFollows.push({ ...current, animeId: correctedAnime, title: "Synthetic Corrected", createdAt: "2026-01-03T00:00:00Z" });
      follows.set(token, otherFollows);
      return route.fulfill({ status: 204, headers });
    }
    if (path === "/follows/" + correctedAnime && request.method() === "GET") {
      const destination = follows.get(token)?.find(item => item.animeId === correctedAnime);
      return destination ? respond(destination) : respond({ error: "follow_not_found" }, 404);
    }
    if (catalogFilm && path === "/follows/" + film) {
      if (request.method() === "GET") {
        if (rejectFilmLookup) {
          rejectFilmLookup = false;
          return respond({ error: "unavailable" }, 503);
        }
        const follow = follows.get(token)?.find(item => item.animeId === film);
        return follow ? respond(follow) : respond({ error: "follow_not_found" }, 404);
      }
      const other = follows.get(token)?.filter(item => item.animeId !== film) ?? [];
      if (request.method() === "PUT") other.push({ animeId: film, title: "Synthetic Movie Sequel", createdAt: followCreatedAt, ...request.postDataJSON() });
      follows.set(token, other);
      return route.fulfill({ status: 204, headers });
    }
    if (path === "/follows/" + anime) {
      if (request.method() === "GET") {
        const follow = follows.get(token)?.find(item => item.animeId === anime);
        return follow ? respond(follow) : respond({ error: "follow_not_found" }, 404);
      }
      const otherFollows = follows.get(token)?.filter(item => item.animeId !== anime) ?? [];
      if (request.method() !== "DELETE") otherFollows.push({ animeId: anime, title: "Synthetic Release Sky", createdAt: followCreatedAt, track: request.postDataJSON().track, scope: request.postDataJSON().scope, scheduleNotices: request.postDataJSON().scheduleNotices });
      follows.set(token, otherFollows);
      return route.fulfill({ status: 204, headers });
    }
    if (path === "/notifications/summary") {
      return respond({ unreadCount: (notices.get(token) ?? []).filter(notice => !notice.readAt).length });
    }
    if (path === "/notifications") {
      if (history && url.searchParams.has("cursor")) {
        if (!historyFailed) { historyFailed = true; return respond({ error: "synthetic_retry" }, 500); }
        return respond({ items: [{ id: "notice-old", title: "New episode released", body: "Older synthetic release", createdAt: "2026-01-01T00:00:00Z" }], nextCursor: "" });
      }
      const kind = url.searchParams.get("kind");
      const items = notices.get(token)?.filter(notice =>
        (url.searchParams.get("unreadOnly") !== "true" || !notice.readAt) &&
        (!kind || kind === (notice.id === "notice-schedule" ? "schedule" : "release")));
      if (holdFirst && token.endsWith("1")) {
        blocked = true;
        await new Promise<void>(resolve => { release = resolve; });
      }
      latestChecks++;
      try { return await respond({ items, unreadCount: (notices.get(token) ?? []).filter(notice => !notice.readAt).length, nextCursor: history ? "older-page" : "", materialization: { created: backlog && latestChecks === 1 ? 100 : 0, hasMore: backlog && latestChecks === 1, oldestPendingAt: backlog && latestChecks === 1 ? "2026-01-01T00:00:00Z" : undefined } }); } catch { return; }
    }
    if (path === "/notifications/read-all") {
      const unread = (notices.get(token) ?? []).filter(notice => !notice.readAt);
      for (const notice of unread) notice.readAt = new Date().toISOString();
      return respond({ updated: unread.length });
    }
    if (path === "/notifications/notice-one/read") {
      for (const notice of notices.get(token) ?? []) notice.readAt = new Date().toISOString();
      return route.fulfill({ status: 204, headers });
    }
    return respond({ error: "not_found" }, 404);
  });
  return { calls, release: () => release(), blocked: () => blocked };
}
async function login(page: Page, email: string) {
  await page.getByLabel("Email", { exact: true }).fill(email);
  await page.getByLabel("Password", { exact: true }).fill("synthetic-release-password");
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(page.getByText(email, { exact: true })).toBeVisible();
}
test("release subscriptions, tracks, read state and account reset", async ({ page }) => {
  const api = await mockReleases(page);
  await page.goto("/");
  await login(page, "release-one@example.test");
  const panel = page.getByRole("region", { name: "Release alerts", exact: true });
  await panel.getByRole("button", { name: "Manage release alerts", exact: true }).click();
  await expect(panel.getByText("Private synthetic release for account one")).toBeVisible();
  await panel.getByRole("button", { name: "View catalog details Synthetic Release Sky" }).click();
  const catalog = panel.getByRole("region", { name: "Catalog details Synthetic Release Sky" });
  await expect(catalog.getByRole("heading", { name: "Synthetic Release Sky", exact: true })).toBeVisible();
  expect(api.calls.some(call => call.path === "/anime/" + anime + "/details")).toBe(true);
  await catalog.getByRole("button", { name: "Close catalog details" }).click();
  await panel.getByLabel("Release track Synthetic Release Sky", { exact: true }).selectOption("DUB");
  await panel.getByLabel("Release scope Synthetic Release Sky", { exact: true }).selectOption("FRANCHISE");
  await panel.getByRole("checkbox", { name: "Schedule changes and cancellations Synthetic Release Sky", exact: true }).check();
  await panel.getByRole("button", { name: "Follow releases Synthetic Release Sky", exact: true }).click();
  await expect(panel.getByRole("button", { name: "Stop alerts Synthetic Release Sky", exact: true })).toBeVisible();
  expect(api.calls.some(call => call.path === "/follows/" + anime && call.method === "PUT" && (call.body as { track: string; scope: string }).track === "DUB" && (call.body as { scope: string }).scope === "FRANCHISE")).toBe(true);
  expect(api.calls.some(call => call.path === "/follows/" + anime && call.method === "PUT" && (call.body as { scheduleNotices: boolean }).scheduleNotices)).toBe(true);
  await panel.getByRole("button", { name: "Mark as read", exact: true }).click();
  await expect(panel.getByText("Unread", { exact: true })).toHaveCount(0);
  await panel.getByRole("button", { name: "Stop alerts Synthetic Release Sky", exact: true }).click();
  await expect(panel.getByRole("button", { name: "Follow releases Synthetic Release Sky", exact: true })).toBeVisible();
  await expect(panel.getByLabel("Release track Synthetic Release Sky", { exact: true })).toHaveValue("SUB");
  await expect(panel.getByLabel("Release scope Synthetic Release Sky", { exact: true })).toHaveValue("ANIME");
  await expect(panel.getByRole("checkbox", { name: "Schedule changes and cancellations Synthetic Release Sky", exact: true })).not.toBeChecked();
  await page.screenshot({ path: "test-results/release-alerts.png", fullPage: true });
  await page.getByRole("button", { name: "Sign out", exact: true }).click();
  await expect(panel).toHaveCount(0);
  await login(page, "release-two@example.test");
  await panel.getByRole("button", { name: "Manage release alerts", exact: true }).click();
  await expect(panel.getByText("No release notifications yet.", { exact: true })).toBeVisible();
  await expect(page.getByText("Private synthetic release for account one")).toHaveCount(0);
  expect(await page.evaluate(() => ({ local: Object.keys(localStorage), session: Object.keys(sessionStorage) }))).toEqual({ local: [], session: [] });
});
test("late notification results do not cross accounts", async ({ page }) => {
  const api = await mockReleases(page, true);
  await page.goto("/");
  await login(page, "release-late-one@example.test");
  await page.getByRole("button", { name: "Manage release alerts", exact: true }).click();
  await expect.poll(api.blocked).toBe(true);
  await page.getByRole("button", { name: "Sign out", exact: true }).click();
  await login(page, "release-late-two@example.test");
  api.release();
  await page.getByRole("button", { name: "Manage release alerts", exact: true }).click();
  await expect(page.getByText("No release notifications yet.", { exact: true })).toBeVisible();
  await expect(page.getByText("Private synthetic release for account one")).toHaveCount(0);
});

test("older release history retries and returns to latest alerts", async ({ page }) => {
  await mockReleases(page, false, true);
  await page.goto("/");
  await login(page, "history-browser@example.test");
  const panel = page.getByRole("region", { name: "Release alerts", exact: true });
  await panel.getByRole("button", { name: "Manage release alerts", exact: true }).click();
  await expect(panel.getByText("Private synthetic release for account one")).toBeVisible();
  await panel.getByRole("button", { name: "Older notifications", exact: true }).click();
  await expect(panel.getByText("Could not refresh release alerts. Try again.", { exact: true })).toBeVisible();
  await expect(panel.getByText("Private synthetic release for account one")).toBeVisible();
  await panel.getByRole("button", { name: "Older notifications", exact: true }).click();
  await expect(panel.getByText("Older synthetic release", { exact: true })).toBeVisible();
  await expect(panel.getByText(/Automatic refresh is paused/)).toBeVisible();
  await expect(panel.getByRole("button", { name: "Older notifications", exact: true })).toHaveCount(0);
  await panel.getByRole("button", { name: "Back to latest alerts", exact: true }).click();
  await expect(panel.getByText("Private synthetic release for account one")).toBeVisible();
  await expect(panel.getByText("Older synthetic release", { exact: true })).toHaveCount(0);
  await page.getByRole("button", { name: "Sign out", exact: true }).click();
  await expect(panel).toHaveCount(0);
  expect(await page.evaluate(() => ({ local: Object.keys(localStorage), session: Object.keys(sessionStorage) }))).toEqual({ local: [], session: [] });
});


test("release catch-up is separate from history and clears after the next checked batch", async ({ page }) => {
  await mockReleases(page, false, true, true);
  await page.goto("/");
  await login(page, "backlog-browser@example.test");
  const panel = page.getByRole("region", { name: "Release alerts", exact: true });
  const pending = panel.getByText(/More release alerts are waiting\. The oldest pending release is from .+\. Refresh alerts to check the next batch\./);
  await panel.getByRole("button", { name: "Manage release alerts", exact: true }).click();
  await expect(pending).toBeVisible();
  await panel.getByRole("button", { name: "Older notifications", exact: true }).click();
  await expect(panel.getByText("Could not refresh release alerts. Try again.", { exact: true })).toBeVisible();
  await expect(pending).toBeVisible();
  await panel.getByRole("button", { name: "Older notifications", exact: true }).click();
  await expect(panel.getByText("Older synthetic release", { exact: true })).toBeVisible();
  await expect(pending).toHaveCount(0);
  await panel.getByRole("button", { name: "Back to latest alerts", exact: true }).click();
  await expect(panel.getByText("Private synthetic release for account one", { exact: true })).toBeVisible();
  await expect(pending).toHaveCount(0);
  await page.getByRole("button", { name: "Sign out", exact: true }).click();
  await login(page, "backlog-other@example.test");
  await panel.getByRole("button", { name: "Manage release alerts", exact: true }).click();
  await expect(panel.getByText("No release notifications yet.", { exact: true })).toBeVisible();
  await expect(pending).toHaveCount(0);
});

test("returning from release history checks one batch before the next poll", async ({ page }) => {
  const api = await mockReleases(page, false, true);
  await page.clock.install();
  await page.addInitScript(() => {
    Object.defineProperty(document, "visibilityState", {
      configurable: true, get: () => document.documentElement?.dataset.visibility ?? "visible",
    });
  });
  await page.goto("/");
  await login(page, "release-history-return@example.test");
  const panel = page.getByRole("region", { name: "Release alerts", exact: true });
  const latestCalls = () => api.calls.filter(call => call.path === "/notifications" && !call.query.includes("cursor=")).length;
  const refresh = panel.getByRole("button", { name: "Refresh alerts", exact: true });
  await panel.getByRole("button", { name: "Manage release alerts", exact: true }).click();
  await expect(panel.getByText("Private synthetic release for account one")).toBeVisible();
  expect(latestCalls()).toBe(1);

  const older = panel.getByRole("button", { name: "Older notifications", exact: true });
  await older.click();
  await expect(panel.getByText("Could not refresh release alerts. Try again.", { exact: true })).toBeVisible();
  await older.click();
  await expect(panel.getByText("Older synthetic release", { exact: true })).toBeVisible();
  await page.clock.runFor(61_000);
  expect(latestCalls()).toBe(1);

  await panel.getByRole("button", { name: "Back to latest alerts", exact: true }).click();
  await expect(panel.getByText("Private synthetic release for account one")).toBeVisible();
  await expect(refresh).toBeEnabled();
  await page.clock.runFor(1_000);
  expect(latestCalls()).toBe(2);

  await page.clock.fastForward(61_000);
  await expect.poll(latestCalls).toBe(3);
  await expect(refresh).toBeEnabled();

  await page.evaluate(() => { document.documentElement.dataset.visibility = "hidden"; });
  await page.clock.fastForward(61_000);
  expect(latestCalls()).toBe(3);
  await page.evaluate(() => { document.documentElement.dataset.visibility = "visible"; });
  await page.clock.fastForward(61_000);
  await expect.poll(latestCalls).toBe(4);

  await panel.getByRole("button", { name: "Hide release alerts", exact: true }).click();
  await panel.getByRole("button", { name: "Manage release alerts", exact: true }).click();
  await expect.poll(latestCalls).toBe(5);
});

test("marking all release alerts read refreshes the current list", async ({ page }) => {
  const api = await mockReleases(page);
  await page.goto("/");
  await login(page, "release-bulk-read@example.test");
  const panel = page.getByRole("region", { name: "Release alerts", exact: true });
  await panel.getByRole("button", { name: "Manage release alerts", exact: true }).click();
  await expect(panel.getByText("Unread", { exact: true })).toHaveCount(1);
  await expect(panel.getByText("Unread alerts: 1", { exact: true })).toBeVisible();
  await panel.getByRole("button", { name: "Mark all alerts as read", exact: true }).click();
  await expect(panel.getByText("Unread", { exact: true })).toHaveCount(0);
  await expect(panel.getByText("Unread alerts: 0", { exact: true })).toBeVisible();
  expect(api.calls.filter(call => call.path === "/notifications/read-all").map(call => call.method)).toEqual(["PATCH"]);
});

test("the unread alerts filter hides read notices and restores them when cleared", async ({ page }) => {
  await mockReleases(page);
  await page.goto("/");
  await login(page, "release-unread@example.test");
  const panel = page.getByRole("region", { name: "Release alerts", exact: true });
  await panel.getByRole("button", { name: "Manage release alerts", exact: true }).click();
  const onlyUnread = panel.getByRole("checkbox", { name: "Show unread alerts only" });
  await onlyUnread.click();
  await expect(onlyUnread).toBeChecked();
  await panel.getByRole("button", { name: "Mark as read", exact: true }).click();
  await expect(panel.getByText("No unread release alerts.")).toBeVisible();
  await onlyUnread.click();
  await expect(panel.getByText("Private synthetic release for account one")).toBeVisible();
  await expect(panel.getByText("Unread", { exact: true })).toHaveCount(0);
});

test("visible dashboard checks unread release alerts on sign-in and while collapsed", async ({ page }) => {
  const api = await mockReleases(page);
  await page.clock.install();
  await page.goto("/");
  await login(page, "release-collapsed@example.test");
  const panel = page.getByRole("region", { name: "Release alerts", exact: true });
  const summaryCalls = () => api.calls.filter(call => call.path === "/notifications/summary");
  await expect(panel.getByText("Unread alerts: 1", { exact: true })).toBeVisible({ timeout: 5000 });
  expect(summaryCalls().map(call => call.method)).toEqual(["GET"]);
  await page.clock.fastForward(61_000);
  await expect.poll(() => summaryCalls().map(call => call.method)).toEqual(["GET", "GET"]);
  expect(api.calls.some(call => call.path === "/notifications")).toBe(false);
  expect(api.calls.some(call => call.path === "/follows")).toBe(false);
});

test("collapsing an older alerts page resumes summary checks but preserves history", async ({ page }) => {
  const api = await mockReleases(page, false, true);
  await page.clock.install();
  await page.goto("/");
  await login(page, "release-history-collapsed@example.test");
  const panel = page.getByRole("region", { name: "Release alerts", exact: true });
  await panel.getByRole("button", { name: "Manage release alerts", exact: true }).click();
  await expect(panel.getByText("Private synthetic release for account one")).toBeVisible();
  const older = panel.getByRole("button", { name: "Older notifications", exact: true });
  await older.click();
  await expect(panel.getByText("Could not refresh release alerts. Try again.", { exact: true })).toBeVisible();
  await older.click();
  await expect(panel.getByText("Older synthetic release", { exact: true })).toBeVisible();
  const historyCalls = () => api.calls.filter(call => call.path === "/notifications" || call.path === "/follows").length;
  const summaryCalls = () => api.calls.filter(call => call.path === "/notifications/summary").length;
  const previous = historyCalls();
  await panel.getByRole("button", { name: "Hide release alerts", exact: true }).click();
  const summaryAfterClose = summaryCalls();
  await page.clock.fastForward(61_000);
  await expect.poll(summaryCalls, { timeout: 5000 }).toBeGreaterThan(summaryAfterClose);
  expect(historyCalls()).toBe(previous);
  await panel.getByRole("button", { name: "Manage release alerts", exact: true }).click();
  await expect(panel.getByText("Older synthetic release", { exact: true })).toBeVisible();
  expect(historyCalls()).toBe(previous);
});

test("a visible summary cannot block or overwrite the open alerts panel", async ({ page }) => {
  await mockReleases(page);
  await page.addInitScript(() => {
    Object.defineProperty(document, "visibilityState", {
      configurable: true, get: () => document.documentElement?.dataset.visibility ?? "hidden",
    });
  });
  let started = 0;
  let finish = () => {};
  const wait = new Promise<void>(resolve => { finish = resolve; });
  await page.route("http://localhost:8080/api/v1/notifications/summary", async route => {
    if (route.request().method() === "OPTIONS") return route.fallback();
    started++;
    await wait;
    return route.fulfill({ json: { unreadCount: 99 }, headers: {
      "Access-Control-Allow-Origin": "http://127.0.0.1:3000",
      "Access-Control-Allow-Headers": "Authorization, Content-Type",
    } });
  });
  await page.clock.install();
  await page.goto("/");
  await login(page, "release-summary-race@example.test");
  const panel = page.getByRole("region", { name: "Release alerts", exact: true });
  await expect(panel.getByRole("button", { name: "Manage release alerts", exact: true })).toBeVisible();
  await page.clock.fastForward(61_000);
  expect(started).toBe(0);
  await page.evaluate(() => {
    document.documentElement.dataset.visibility = "visible";
    document.dispatchEvent(new Event("visibilitychange"));
  });
  try {
    await expect.poll(() => started).toBe(1);
    await panel.getByRole("button", { name: "Manage release alerts", exact: true }).click();
    await expect(panel.getByText("Private synthetic release for account one")).toBeVisible();
    await expect(panel.getByText("Unread alerts: 1", { exact: true })).toBeVisible();
    const response = page.waitForResponse(r => r.url().endsWith("/notifications/summary") && r.request().method() === "GET");
    finish();
    expect((await response).status()).toBe(200);
    await panel.getByRole("button", { name: "Hide release alerts", exact: true }).click();
    await expect(panel.getByText("Unread alerts: 1", { exact: true })).toBeVisible();
    await expect(panel.getByText("Unread alerts: 99", { exact: true })).toHaveCount(0);
  } finally {
    finish();
  }
});

test("follow failure leaves the inbox usable and retry does not check another batch", async ({ page }) => {
  const api = await mockReleases(page);
  let followsUnavailable = true;
  await page.route("**/api/v1/follows?limit=50", route => {
    if (!followsUnavailable || route.request().method() !== "GET") return route.fallback();
    return route.fulfill({ status: 500, headers: { "Access-Control-Allow-Origin": "http://127.0.0.1:3000" }, json: { error: "synthetic_follow_failure" } });
  });
  await page.goto("/");
  await login(page, "follow-failure@example.test");
  const panel = page.getByRole("region", { name: "Release alerts", exact: true });
  await panel.getByRole("button", { name: "Manage release alerts", exact: true }).click();
  await expect(panel.getByText("Private synthetic release for account one")).toBeVisible();
  await expect(panel.getByRole("button", { name: "Follow releases Synthetic Release Sky", exact: true })).not.toBeVisible();
  await panel.getByRole("button", { name: "Mark as read", exact: true }).click();
  await expect(panel.getByText("Unread", { exact: true })).toHaveCount(0);
  const checks = () => api.calls.filter(call => call.path === "/notifications" && call.method === "GET").length;
  expect(checks()).toBe(2);

  followsUnavailable = false;
  await panel.getByRole("button", { name: "Retry release subscriptions", exact: true }).click();
  await expect(panel.getByRole("button", { name: "Follow releases Synthetic Release Sky", exact: true })).toBeEnabled();
  expect(checks()).toBe(2);
  expect(api.calls.filter(call => call.path.startsWith("/follows") && call.method !== "GET")).toHaveLength(0);
});

test("inbox failure leaves follow settings usable and does not report an empty inbox", async ({ page }) => {
  const api = await mockReleases(page);
  let inboxUnavailable = true;
  let inboxAttempts = 0;
  await page.route("**/api/v1/notifications", route => {
    if (route.request().method() !== "GET") return route.fallback();
    inboxAttempts++;
    if (!inboxUnavailable) return route.fallback();
    return route.fulfill({ status: 500, headers: { "Access-Control-Allow-Origin": "http://127.0.0.1:3000" }, json: { error: "synthetic_inbox_failure" } });
  });
  await page.goto("/");
  await login(page, "inbox-failure@example.test");
  const panel = page.getByRole("region", { name: "Release alerts", exact: true });
  await panel.getByRole("button", { name: "Manage release alerts", exact: true }).click();
  await expect(panel.getByText("Could not refresh release alerts. Try again.", { exact: true })).toBeVisible();
  await expect(panel.getByText("No release notifications yet.", { exact: true })).toHaveCount(0);
  await panel.getByLabel("Release track Synthetic Release Sky", { exact: true }).selectOption("DUB");
  await panel.getByRole("button", { name: "Follow releases Synthetic Release Sky", exact: true }).click();
  await expect(panel.getByRole("button", { name: "Stop alerts Synthetic Release Sky", exact: true })).toBeEnabled();
  expect(inboxAttempts).toBe(1);
  expect(api.calls.filter(call => call.method === "PUT" && call.path === "/follows/" + anime)).toHaveLength(1);

  inboxUnavailable = false;
  await panel.getByRole("button", { name: "Refresh alerts", exact: true }).click();
  await expect(panel.getByText("Private synthetic release for account one")).toBeVisible();
  await expect(panel.getByLabel("Release track Synthetic Release Sky", { exact: true })).toHaveValue("DUB");
});

test("paged follows retain the current page on error and resolve off-page library settings", async ({ page }) => {
  const api = await mockReleases(page, false, false, false, true);
  await page.goto("/");
  await login(page, "paged-follows@example.test");
  const panel = page.getByRole("region", { name: "Release alerts", exact: true });
  await panel.getByRole("button", { name: "Manage release alerts", exact: true }).click();
  await expect(panel.getByText("Newest synthetic follow")).toBeVisible();
  await expect(panel.getByRole("button", { name: "Follow releases Synthetic Release Sky", exact: true })).toHaveCount(0);
  const older = panel.getByRole("button", { name: "Older follows", exact: true });
  await older.click();
  await expect(panel.getByText("Could not load release subscriptions. Try again.")).toBeVisible();
  await expect(panel.getByText("Newest synthetic follow")).toBeVisible();
  await older.click();
  await expect(panel.getByRole("button", { name: "Stop alerts Synthetic Release Sky", exact: true })).toBeVisible();
  await panel.getByRole("button", { name: "Newest follows", exact: true }).click();
  await expect(panel.getByText("Newest synthetic follow")).toBeVisible();
  await panel.getByLabel("Release settings for a title").selectOption(anime);
  await expect(panel.getByLabel("Release track Synthetic Release Sky", { exact: true })).toHaveValue("DUB");
  await expect(panel.getByLabel("Release scope Synthetic Release Sky", { exact: true })).toHaveValue("FRANCHISE");
  expect(api.calls.filter(call => call.path === "/notifications")).toHaveLength(1);
});

test("release email consent can be enabled and withdrawn", async ({ page }) => {
  await mockReleases(page);
  await page.goto("/");
  await login(page, "release-email@example.test");
  const panel = page.getByRole("region", { name: "Release alerts", exact: true });
  await panel.getByRole("button", { name: "Manage release alerts", exact: true }).click();
  await panel.getByRole("button", { name: "Release email settings", exact: true }).click();
  await expect(panel.getByText("Release email preference is off.")).toBeVisible();
  await panel.getByRole("button", { name: "Turn on release email", exact: true }).click();
  await expect(panel.getByText("Release email preference is on.")).toBeVisible();
  await panel.getByRole("button", { name: "Turn off release email", exact: true }).click();
  await expect(panel.getByText("Release email preference is off.")).toBeVisible();
});

test("notification kind combines with unread filtering and keeps the account-wide count", async ({ page }) => {
  const api = await mockReleases(page, false, false, false, false, true);
  await page.goto("/");
  await login(page, "release-notice-kind@example.test");
  const panel = page.getByRole("region", { name: "Release alerts", exact: true });
  await panel.getByRole("button", { name: "Manage release alerts", exact: true }).click();
  const kind = panel.getByLabel("Notification type");
  await expect(panel.getByText("Private synthetic release for account one")).toBeVisible();
  await expect(panel.getByText("Retracted", { exact: true })).toBeVisible();
  await expect(panel.locator(`time[datetime="${followCreatedAt}"]`)).toBeVisible();
  await expect(panel.getByText("Source: synthetic-provider")).toBeVisible();
  await expect(panel.getByText("This release notice was withdrawn after a catalog review.")).toBeVisible();
  await expect(panel.getByText("Synthetic reviewed delay")).toBeVisible();
  await kind.selectOption("schedule");
  await expect(panel.getByText("Private synthetic release for account one")).toHaveCount(0);
  await expect(panel.getByText("Unread alerts: 2", { exact: true })).toBeVisible();
  const onlyUnread = panel.getByRole("checkbox", { name: "Show unread alerts only" });
  await onlyUnread.click();
  await expect(onlyUnread).toBeChecked();
  await expect(panel.getByText("Synthetic reviewed delay")).toBeVisible();
  const request = api.calls.filter(call => call.path === "/notifications").at(-1);
  expect(new URLSearchParams(request?.query).get("kind")).toBe("schedule");
  expect(new URLSearchParams(request?.query).get("unreadOnly")).toBe("true");
  await kind.selectOption("release");
  await expect(panel.getByText("Synthetic reviewed delay")).toHaveCount(0);
  await expect(panel.getByText("Private synthetic release for account one")).toBeVisible();
});

for (const destination of ["unused", "matching", "differing"] as const) test(`owner reviews a destination with ${destination} follow settings before correction`, async ({ page }) => {
  const api = await mockReleases(page, false, false, false, false, false, destination);
  const confirmName = destination !== "unused" ? "Keep destination follow" : "Move follow";
  await page.goto("/");
  await login(page, "follow-correction@example.test");
  const panel = page.getByRole("region", { name: "Release alerts", exact: true });
  await panel.getByRole("button", { name: "Manage release alerts", exact: true }).click();
  await panel.getByLabel("Release track Synthetic Release Sky", { exact: true }).selectOption("DUB");
  await panel.getByLabel("Release scope Synthetic Release Sky", { exact: true }).selectOption("FRANCHISE");
  await panel.getByRole("checkbox", { name: "Schedule changes and cancellations Synthetic Release Sky", exact: true }).check();
  await panel.getByRole("button", { name: "Follow releases Synthetic Release Sky", exact: true }).click();

  const search = async () => {
    await panel.getByRole("button", { name: "Correct release follow for Synthetic Release Sky", exact: true }).click();
    const review = panel.getByRole("region", { name: "Correct release follow for Synthetic Release Sky" });
    await review.getByRole("textbox", { name: "Search for the correct title" }).fill("Synthetic Corrected");
    await review.getByRole("button", { name: "Search catalog" }).click();
    await review.getByRole("button", { name: "Synthetic Corrected (2026) · TV" }).click();
    await expect(review.getByText(destination !== "unused"
      ? "Keep the existing follow for Synthetic Corrected and remove the follow for Synthetic Release Sky."
      : "Move the follow from Synthetic Release Sky to Synthetic Corrected.")).toBeVisible();
    await expect(review.getByText(destination === "differing" ? /Keep this season, SUB, and schedule notices off/ : /Keep all linked seasons, DUB, and schedule notices on/)).toBeVisible();
    return review;
  };

  let review = await search();
  const relinks = () => api.calls.filter(call => call.method === "POST" && call.path === "/follows/" + anime + "/relink");
  expect(relinks()).toHaveLength(0);
  await review.getByRole("button", { name: confirmName, exact: true }).click();
  await expect(panel.getByText("The follow or destination changed. Refresh alerts and review the move again.")).toBeVisible();
  await expect(panel.getByRole("button", { name: "Stop alerts Synthetic Release Sky" })).toBeVisible();
  await review.getByRole("button", { name: "Cancel correction" }).click();
  await panel.getByRole("button", { name: "Refresh alerts", exact: true }).click();

  review = await search();
  await review.getByRole("button", { name: confirmName, exact: true }).click();
  await expect(panel.getByText("Release follow moved.")).toBeVisible();
  await expect(panel.getByRole("button", { name: "Stop alerts Synthetic Corrected" })).toBeVisible();
  await expect(panel.getByRole("button", { name: "Stop alerts Synthetic Release Sky" })).toHaveCount(0);
  await expect(panel.getByText("Private synthetic release for account one")).toBeVisible();
  expect(relinks()).toHaveLength(2);
  expect(relinks()[1].body).toEqual({
    targetAnimeId: correctedAnime, expectedCreatedAt: followCreatedAt, track: "DUB", scope: "FRANCHISE", scheduleNotices: true, reviewSelectedScopes: true,
    ...(destination !== "unused" ? { keepDestination: {
      createdAt: "2025-12-01T00:00:00Z", track: destination === "differing" ? "SUB" : "DUB",
      scope: destination === "differing" ? "ANIME" : "FRANCHISE", scheduleNotices: destination !== "differing",
    } } : {}),
  });
});

test("library title shortcut opens exact existing settings outside the first page without opting in", async ({ page }) => {
  const api = await mockReleases(page, true, false, false, true);
  await page.goto("/");
  await login(page, "release-shortcut-one@example.test");

  const panel = page.getByRole("region", { name: "Release alerts", exact: true });
  const library = page.getByRole("region", { name: "My Library", exact: true });
  const shortcut = library.getByRole("button", { name: "Open release settings for Synthetic Release Sky", exact: true });
  const track = panel.getByLabel("Release track Synthetic Release Sky", { exact: true });
  const scope = panel.getByLabel("Release scope Synthetic Release Sky", { exact: true });
  const row = panel.getByRole("listitem").filter({ has: page.getByLabel("Release track Synthetic Release Sky", { exact: true }) });
  await expect(shortcut).toBeVisible();
  await panel.getByRole("button", { name: "Manage release alerts", exact: true }).click();
  await expect.poll(api.blocked).toBe(true);
  await shortcut.focus();
  await page.keyboard.press("Enter");
  await api.release();
  await expect(row).toBeFocused();
  await expect(track).toHaveValue("DUB");
  await expect(scope).toHaveValue("FRANCHISE");
  expect(api.calls.filter(call => call.path === "/follows/" + anime).map(call => call.method)).toEqual(["GET"]);
  expect(api.calls.filter(call => call.path.startsWith("/follows") && call.method !== "GET")).toEqual([]);

  // No selected title or follow state may carry to a different owner.
  await page.getByRole("button", { name: "Sign out", exact: true }).click();
  await expect(shortcut).toHaveCount(0);
  await login(page, "release-shortcut-two@example.test");
  await shortcut.click();
  await expect(row).toBeFocused();
  await expect(track).toHaveValue("SUB");
  await expect(scope).toHaveValue("ANIME");
  await expect(panel.getByRole("button", { name: "Follow releases Synthetic Release Sky", exact: true })).toBeVisible();
  expect(api.calls.filter(call => call.path.startsWith("/follows") && call.method !== "GET")).toEqual([]);
});

test("catalog sequel can be followed without adding it to the library", async ({ page }) => {
  const api = await mockReleases(page, false, false, false, true, false, "unused", true);
  await page.goto("/");
  await expect(page.getByRole("button", { name: "Create an account", exact: true })).toBeVisible();
  const catalog = page.getByRole("region", { name: "Catalog", exact: true });
  const panel = page.getByRole("region", { name: "Release alerts", exact: true });
  const library = page.getByRole("region", { name: "My Library", exact: true });
  const filmDetails = catalog.getByRole("region", { name: "Catalog details Synthetic Movie Sequel", exact: true });
  const shortcut = filmDetails.getByRole("button", { name: "Open catalog release settings for Synthetic Movie Sequel", exact: true });
  const openFilm = async () => {
    await catalog.getByPlaceholder("Search starter catalog…").fill("Synthetic Release Sky");
    const root = catalog.getByRole("button", { name: "View catalog details Synthetic Release Sky", exact: true });
    await expect(root).toBeVisible();
    await root.click();
    await catalog.getByRole("button", { name: /^View sequel: Synthetic Movie Sequel/ }).click();
    await expect(filmDetails.getByRole("heading", { name: "Synthetic Movie Sequel" })).toBeVisible();
  };
  await openFilm();
  await expect(shortcut).toHaveCount(0);
  expect(api.calls.filter(call => call.path.startsWith("/follows"))).toEqual([]);

  await login(page, "catalog-follow-one@example.test");
  await openFilm();
  const followFilm = panel.getByRole("button", { name: "Follow releases Synthetic Movie Sequel", exact: true });
  await expect(shortcut).toBeVisible();
  await shortcut.click();
  await expect(panel.getByText("Could not load release subscriptions. Try again.", { exact: true })).toBeVisible();
  await expect(followFilm).toHaveCount(0);
  await shortcut.click();
  const track = panel.getByLabel("Release track Synthetic Movie Sequel", { exact: true });
  const row = panel.getByRole("listitem").filter({ has: page.getByLabel("Release track Synthetic Movie Sequel", { exact: true }) });
  await expect(row).toBeFocused();
  await expect(followFilm).toBeVisible();
  expect(api.calls.filter(call => call.path === "/follows/" + film).map(call => call.method)).toEqual(["GET", "GET"]);
  expect(api.calls.filter(call => call.path.startsWith("/follows") && call.method !== "GET")).toEqual([]);

  await panel.getByLabel("Release scope Synthetic Movie Sequel", { exact: true }).selectOption({ label: "Only this title" });
  await track.selectOption("DUB");
  await followFilm.click();
  await expect(panel.getByRole("button", { name: "Stop alerts Synthetic Movie Sequel", exact: true })).toBeVisible();
  const writes = api.calls.filter(call => call.path.startsWith("/follows") && call.method !== "GET");
  expect(writes.map(({path, method, body}) => ({path, method, body}))).toEqual([
    { path: "/follows/" + film, method: "PUT", body: { track: "DUB", scope: "ANIME", scheduleNotices: false } },
  ]);
  expect(api.calls.filter(call => call.path.startsWith("/tracker") && call.method !== "GET")).toEqual([]);
  await expect(library.getByRole("heading", { name: "Synthetic Movie Sequel", exact: true })).toHaveCount(0);

  await page.getByRole("button", { name: "Sign out", exact: true }).click();
  await expect(panel).toHaveCount(0);
  await login(page, "catalog-follow-two@example.test");
  await openFilm();
  await shortcut.click();
  await expect(followFilm).toBeVisible();
  await expect(track).toHaveValue("SUB");
  await expect(panel.getByRole("button", { name: "Stop alerts Synthetic Movie Sequel", exact: true })).toHaveCount(0);
  expect(api.calls.filter(call => call.path.startsWith("/follows") && call.method !== "GET")).toHaveLength(1);
});

test("returning to a visible latest alerts page checks one due filtered batch", async ({ page }) => {
  const api = await mockReleases(page, false, true, false, false, true);
  await page.clock.install();
  await page.addInitScript(() => {
    Object.defineProperty(document, "visibilityState", {
      configurable: true, get: () => document.documentElement?.dataset.visibility ?? "visible",
    });
  });
  const visibility = (next: "visible" | "hidden") => page.evaluate(state => {
    document.documentElement.dataset.visibility = state;
    document.dispatchEvent(new Event("visibilitychange"));
  }, next);
  await page.goto("/");
  await login(page, "release-foreground@example.test");
  const panel = page.getByRole("region", { name: "Release alerts", exact: true });
  await panel.getByRole("button", { name: "Manage release alerts", exact: true }).click();
  const refresh = panel.getByRole("button", { name: "Refresh alerts", exact: true });
  await expect(refresh).toBeEnabled();
  await panel.getByLabel("Notification type").selectOption("release");
  const onlyUnread = panel.getByRole("checkbox", { name: "Show unread alerts only" });
  await onlyUnread.click();
  await expect(onlyUnread).toBeChecked();
  await expect(refresh).toBeEnabled();
  const requests = () => api.calls.filter(call => call.path === "/notifications" && !call.query.includes("cursor="));
  const before = requests().length;

  await visibility("hidden");
  await page.clock.runFor(95_000);
  expect(requests()).toHaveLength(before);
  await visibility("visible");
  await expect.poll(() => requests().length).toBe(before + 1);
  const query = new URLSearchParams(requests().at(-1)?.query);
  expect(Object.fromEntries(query)).toEqual({ unreadOnly: "true", kind: "release" });
  await expect(refresh).toBeEnabled();
  await visibility("hidden");
  await visibility("visible");
  // The regularly scheduled tick must not make a second request within
  // a minute of the due visibility refresh.
  await page.clock.runFor(30_000);
  expect(requests()).toHaveLength(before + 1);
  await expect(onlyUnread).toBeChecked();
  await expect(panel.getByText("Private synthetic release for account one")).toBeVisible();

  const history = panel.getByRole("button", { name: "Older notifications", exact: true });
  await history.click();
  await expect(panel.getByText("Could not refresh release alerts. Try again.", { exact: true })).toBeVisible();
  await history.click();
  await expect(panel.getByText("Older synthetic release", { exact: true })).toBeVisible();
  const allPages = api.calls.filter(call => call.path === "/notifications").length;
  await visibility("hidden");
  await page.clock.runFor(95_000);
  await visibility("visible");
  await page.clock.runFor(1000);
  expect(api.calls.filter(call => call.path === "/notifications")).toHaveLength(allPages);
  await expect(panel.getByText("Older synthetic release", { exact: true })).toBeVisible();
});
