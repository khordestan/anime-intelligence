// Test-only: receive synthetic credentials over stdin, never args or logs.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { chromium, expect } from "@playwright/test";

const { APIAddress, Owners, RevisedReleaseAt, VerifyAccountLifecycle } = JSON.parse(readFileSync(0, "utf8"));
const dashboard = "http://127.0.0.1:3000";
assert.match(APIAddress, /^127\.0\.0\.1:[1-9][0-9]{0,4}$/);
assert.equal(Owners.length, 2);
const api = "http://" + APIAddress;
const browser = await chromium.launch({ executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH });
let phase = "sign-in";
try {
  for (const owner of Owners) {
    assert.match(owner.Email, /^stock-(one|two)@example\.test$/);
    const context = await browser.newContext({ serviceWorkers: "block" });
    try {
      await context.route("**/*", route => {
        const { origin } = new URL(route.request().url());
        return origin === dashboard || origin === api ? route.continue() : route.abort();
      });
      const page = await context.newPage();
      phase = "sign-in";
      await page.goto(dashboard);
      await expect(page.getByRole("complementary", { name: /Retained local rehearsal|Disposable local preview/ })).toHaveCount(0);
      await expect(page.getByRole("button", { name: "Create an account", exact: true })).toBeVisible();
      await page.getByLabel("Email", { exact: true }).fill(owner.Email);
      await page.getByLabel("Password", { exact: true }).fill(owner.Password);
      const signIn = page.waitForResponse(response => response.url() === api + "/api/v1/auth/login" && response.request().method() === "POST");
      const summaryCheck = page.waitForResponse(response => response.url() === api + "/api/v1/notifications/summary" && response.request().method() === "GET", { timeout: 10_000 });
      await page.getByRole("button", { name: "Sign in", exact: true }).click();
      assert.equal((await signIn).status(), 200);
      phase = "collapsed unread summary";
      const summary = await summaryCheck;
      assert.equal(summary.status(), 200);
      const expectedUnread = owner.ExpectsRelease && !RevisedReleaseAt ? 1 : 0;
      const body = await summary.json();
      assert.equal(body.unreadCount, expectedUnread);
      assert.ok(!("items" in body));
      const badge = page.getByRole("region", { name: "Release alerts", exact: true }).getByText("Unread alerts: 1", { exact: true });
      if (expectedUnread) await expect(badge).toBeVisible();
      else await expect(badge).toHaveCount(0);
      if (owner.ExpectsRelease && !RevisedReleaseAt) {
        phase = "reviewed DanMachi continuity";
        await verifyDanmachi(page);
        phase = "reviewed numbered seasons";
        await verifyNumberedSeasons(page);
        phase = "reviewed genre edition filtering";
        await verifyGenreEditionFiltering(page);
        phase = "reviewed fantasy series and distinct films";
        await verifyFantasyFranchises(page);
        phase = "reviewed Edgerunners batch dates";
        await verifyEdgerunnersBatchDates(page);
        phase = "reviewed Fire Force and Dr. Stone";
        await verifyRecentFranchises(page);
        phase = "year-only Dandadan plan";
        await verifyDandadanYearOnlyPlan(page);
        phase = "exact Jujutsu Kaisen season and film editions";
        await verifyJujutsuKaisenEditions(page);
        phase = "separate alternate adaptations";
        await verifyAlternateAdaptations(page);
        phase = "Sword Art Online season parts and separate films";
        await verifySwordArtOnline(page);
      }
      phase = "private library";
      const library = page.getByRole("region", { name: "My Library", exact: true });
      const entries = library.getByRole("article");
      await expect(entries).toHaveCount(2);
      await expect(entries.filter({ hasText: "Local Preview: Sample Season 1" })).toContainText("3/3 episodes watched");
      const entry = entries.filter({ hasText: "Dorohedoro Season 2" });
      await expect(entry).toHaveCount(1);
      await expect(entry).toContainText("Dorohedoro Season 2");
      await expect(entry).toContainText(owner.Episodes + "/11 episodes watched");
      await expect(entry.getByLabel("Rating Dorohedoro Season 2", { exact: true })).toHaveValue(String(owner.Rating));
      await expect(entry.getByLabel("Season rating Dorohedoro Season 2", { exact: true })).toHaveValue(String(owner.SeasonRating));

      if (!RevisedReleaseAt) {
        phase = "exact library release settings";
        const panel = page.getByRole("region", { name: "Release alerts", exact: true });
        const writes = [];
        const record = request => {
          const { origin, pathname } = new URL(request.url());
          if (origin === api && pathname.startsWith("/api/v1/follows/") && !["GET", "OPTIONS"].includes(request.method())) {
            writes.push(request.method());
          }
        };
        page.on("request", record);
        for (const [title, expectedScope, alreadyFollowing] of [
          ["Local Preview: Sample Season 1", owner.ExpectsRelease ? "FRANCHISE" : "ANIME", true],
          ["Dorohedoro Season 2", "ANIME", false],
        ]) {
          await library.getByRole("button", { name: "Open release settings for " + title, exact: true }).click();
          const scope = panel.getByLabel("Release scope " + title, { exact: true });
          await expect(panel.getByRole("listitem").filter({ has: page.getByLabel("Release scope " + title, { exact: true }) })).toBeFocused();
          await expect(scope).toHaveValue(expectedScope);
          await expect(panel.getByLabel("Release track " + title, { exact: true })).toHaveValue("SUB");
          await expect(panel.getByRole("button", {
            name: (alreadyFollowing ? "Save release settings " : "Follow releases ") + title, exact: true,
          })).toBeVisible();
        }
        await panel.getByRole("button", { name: "Hide release alerts", exact: true }).click();
        page.off("request", record);
        assert.deepEqual(writes, []);
      }

      phase = "cited catalog";
      const catalog = page.getByRole("region", { name: "Catalog", exact: true });
      const search = catalog.getByPlaceholder("Search starter catalog…");
      await search.fill("Dorohedoro Season 2");
      await expect(catalog.getByText("In My Library", { exact: true })).toBeVisible();
      await expect(catalog.getByRole("button", { name: "Add", exact: true })).toHaveCount(0);
      await catalog.getByRole("button", { name: "View catalog details Dorohedoro Season 2", exact: true }).click();
      const details = catalog.getByRole("region", { name: "Catalog details Dorohedoro Season 2", exact: true });
      const dates = details.getByRole("region", { name: "Confirmed episode dates", exact: true });
      const day = dates.getByText("2026-04-22", { exact: true });
      await expect(day).toBeVisible();
      const row = dates.getByRole("listitem").filter({ hasText: "2026-04-22" });
      await expect(row.getByRole("link", { name: "Release source", exact: true })).toHaveAttribute("href", "https://dorohedoro.net/news/news_20260428_01.html");
      await search.clear();
      await expect(details).toHaveCount(0);
      phase = "private alerts";
      const alerts = page.getByRole("region", { name: "Release alerts", exact: true });
      const opened = page.waitForResponse(response => {
        const { origin, pathname } = new URL(response.url());
        return origin === api && pathname === "/api/v1/notifications" && response.request().method() === "GET";
      });
      await alerts.getByRole("button", { name: "Manage release alerts", exact: true }).click();
      assert.equal((await opened).status(), 200);
      const inbox = alerts.getByRole("list", { name: "Release notifications", exact: true });
      const notices = inbox.getByRole("listitem");
      await expect(notices).toHaveCount(owner.ExpectsRelease ? 1 : 0);
      if (owner.ExpectsRelease) {
        await expect(notices).toContainText("New episode released");
        await expect(notices).toContainText("Local Preview: Sample Season 2 · Episode 1 (SUB)");
        const markRead = notices.getByRole("button", { name: "Mark as read", exact: true });
        if (RevisedReleaseAt) {
          phase = "reviewed correction";
          await expect(notices.getByText("Retracted", { exact: true })).toBeVisible();
          await expect(notices.getByText("This release notice was withdrawn after a catalog review.", { exact: true })).toBeVisible();
          phase = "reviewed correction timestamp";
          const time = notices.locator("time");
          await expect(time).toBeVisible();
          assert.equal(Date.parse(await time.getAttribute("datetime")), Date.parse(RevisedReleaseAt));
          phase = "reviewed correction read status";
          await expect(markRead).toHaveCount(0);
        } else {
          await expect(notices.getByText("Retracted", { exact: true })).toHaveCount(0);
          await expect(markRead).toBeVisible();
        }
      } else {
        await expect(alerts.getByText("No release notifications yet.", { exact: true })).toBeVisible();
      }
      if (VerifyAccountLifecycle) {
        const account = page.getByRole("region", { name: "Account data", exact: true });
        phase = "private account export";
        const pending = page.waitForEvent("download");
        await account.getByRole("button", { name: "Download account export", exact: true }).click();
        const download = await pending;
        try {
          assert.equal(download.suggestedFilename(), "anime-intelligence-account.json");
          const raw = readFileSync(await download.path(), "utf8");
          const data = JSON.parse(raw);
          assert.equal(data.schemaVersion, 1);
          assert.equal(data.user.email, owner.Email);
          assert.ok(!raw.includes(owner.Password));
          const other = Owners.find(candidate => candidate.Email !== owner.Email);
          assert.ok(other && !raw.includes(other.Email) && !raw.includes(other.Password));
          const note = data.data.tracker.find(row => row.notes === "Synthetic private stock-rehearsal note for " + owner.Email);
          assert.ok(note);
          assert.equal(note.user_id, data.user.id);
          const progress = data.data.progress.find(row => row.anime_id === note.anime_id);
          assert.deepEqual(progress.watched_episode_numbers, owner.Numbers);
          assert.equal(data.data.notifications.length, owner.ExpectsRelease ? 1 : 0);
        } finally {
          await download.delete();
        }
        if (owner.ExpectsRelease) {
          phase = "synthetic account deletion";
          await account.getByRole("button", { name: "Delete account", exact: true }).click();
          const erase = account.getByRole("button", { name: "Permanently delete my account", exact: true });
          await expect(erase).toBeDisabled();
          await account.getByLabel("Deletion password", { exact: true }).fill(owner.Password);
          await account.getByLabel("I understand that deleting my account is permanent.", { exact: true }).check();
          const response = page.waitForResponse(r => r.url() === api + "/api/v1/auth/account" && r.request().method() === "DELETE");
          await erase.click();
          assert.equal((await response).status(), 204);
          await expect(page.getByText("Account deleted. All sessions have been signed out.", { exact: true })).toBeVisible();
          await expect(page.getByRole("button", { name: "Sign in", exact: true })).toBeVisible();
          await expect(account).toHaveCount(0);
        }
      }
    } finally {
      await context.close();
    }
  }
  console.log("Stock beta browser verified");
} catch {
  console.log("Stock beta browser failed: " + phase);
  process.exitCode = 1;
} finally {
  await browser.close();
}


async function verifyDanmachi(page) {
  const title = "Is It Wrong to Try to Pick Up Girls in a Dungeon?";
  const season = number => title + " Season " + number;
  const search = page.getByPlaceholder("Search starter catalog…");
  const open = name => page.getByRole("button", { name: "View catalog details " + name, exact: true }).click();
  const panel = name => page.getByRole("region", { name: "Catalog details " + name, exact: true });
  const linkedButton = name => "View linked title: " + name;
  await search.fill("DanMachi");
  await expect(page.getByRole("button", { name: "View catalog details " + title, exact: true })).toBeVisible();
  await open(title);
  await expect(panel(title).getByText(/13 episodes$/)).toBeVisible();
  await panel(title).getByRole("button", { name: "Browse linked titles", exact: true }).click();
  const chain = panel(title).getByRole("region", { name: "Linked titles for " + title, exact: true });
  await expect(chain.getByRole("button", { name: /^View linked title: / })).toHaveCount(6);
  await expect(chain.getByRole("button", { name: /^View linked title: Sword Oratoria/ })).toHaveCount(0);
  const six = page.getByRole("button", { name: linkedButton(season(6)), exact: true });
  await expect(chain.getByRole("listitem").filter({ has: six })).toContainText("ANNOUNCED · Episode total unknown");
  await chain.getByRole("button", { name: linkedButton(season(4)), exact: true }).click();
  await expect(panel(season(4)).getByText("Season 4", { exact: true })).toBeVisible();
  await expect(panel(season(4)).getByText(/22 episodes$/)).toBeVisible();
  await expect(panel(season(4)).getByText("Genres: Adventure, Fantasy", { exact: true })).toBeVisible();
  await panel(season(4)).getByRole("button", { name: "Close catalog details", exact: true }).click();

  const side = "Sword Oratoria: " + title + " On the Side";
  await search.fill("Sword Oratoria");
  await open(side);
  await expect(panel(side).getByText(/12 episodes$/)).toBeVisible();
  await panel(side).getByRole("button", { name: /^View parent:/ }).click();
  await expect(panel(title).getByText(/13 episodes$/)).toBeVisible();
  await panel(title).getByRole("button", { name: "Close catalog details", exact: true }).click();
  await search.fill("");
}

async function verifyNumberedSeasons(page) {
  const search = page.getByPlaceholder("Search starter catalog…");
  const open = name => page.getByRole("button", { name: "View catalog details " + name, exact: true }).click();
  const panel = name => page.getByRole("region", { name: "Catalog details " + name, exact: true });
  const sequel = (from, to) => panel(from).getByRole("button", { name: "View sequel: " + to, exact: false }).click();
  const close = name => panel(name).getByRole("button", { name: "Close catalog details", exact: true }).click();
  const dates = name => panel(name).getByRole("region", { name: "Confirmed episode dates", exact: true });
  const wistoria = "Wistoria: Wand and Sword";
  await search.fill("Wistoria");
  await open(wistoria);
  await expect(panel(wistoria).getByText(/2024 · 12 episodes/)).toBeVisible();
  await sequel(wistoria, wistoria + " Season 2");
  const w2 = wistoria + " Season 2";
  await expect(panel(w2).getByText(/2026 · 12 episodes/)).toBeVisible();
  await expect(panel(w2).getByText("Genres: Action, Fantasy", { exact: true })).toBeVisible();
  await expect(dates(w2).getByText("2026-06-28", { exact: true })).toBeVisible();
  await expect(dates(w2).getByRole("listitem").filter({ hasText: /^Episode 12 ·/ })).toBeVisible();
  await expect(dates(w2).getByRole("listitem").filter({ hasText: /^Episode 24 ·/ })).toHaveCount(0);
  await expect(dates(w2).getByRole("link", { name: "Release source", exact: true }))
    .toHaveAttribute("href", "https://www.wistoria-anime.com/news-archive/610/");
  const w3 = wistoria + " Season 3";
  await sequel(w2, w3);
  await expect(panel(w3).getByText(/Episode total unknown/)).toBeVisible();
  await expect(panel(w3).getByRole("link", { name: "Premiere announcement source", exact: true })).toHaveCount(0);
  await close(w3);

  const m2 = "Mashle: Magic and Muscles Season 2";
  const m3 = "Mashle: Magic and Muscles Season 3";
  await search.fill("Mashle");
  await open(m2);
  await expect(panel(m2).getByText(/2024 · 12 episodes/)).toBeVisible();
  await expect(panel(m2).getByText("Genres: Action, Comedy, Fantasy", { exact: true })).toBeVisible();
  await sequel(m2, m3);
  await expect(panel(m3).getByText("2027-01", { exact: true })).toBeVisible();
  await expect(panel(m3).getByText("Genres: Not available", { exact: true })).toBeVisible();
  await expect(panel(m3).getByText("No episode schedule is available.", { exact: true })).toBeVisible();
  await expect(dates(m3)).toHaveCount(0);
  await close(m3);

  const log = "Log Horizon";
  const log2 = "Log Horizon Season 2";
  const log3 = "Log Horizon: Destruction of the Round Table";
  await search.fill(log);
  await open(log);
  await expect(panel(log).getByText(/2013 · 25 episodes/)).toBeVisible();
  await sequel(log, log2);
  await expect(panel(log2).getByText(/2014 · 25 episodes/)).toBeVisible();
  await sequel(log2, log3);
  await expect(panel(log3).getByText(/2021 · 12 episodes/)).toBeVisible();
  await close(log3);
  await search.fill("");
}

async function verifyGenreEditionFiltering(page) {
  const tv = "Demon Slayer: Kimetsu no Yaiba Mugen Train Arc";
  const film = "Demon Slayer: Kimetsu no Yaiba - The Movie: Mugen Train";
  const details = title => page.getByRole("button", { name: "View catalog details " + title, exact: true });
  const search = page.getByPlaceholder("Search starter catalog…");
  await search.fill("Mugen Train");
  await page.getByRole("button", { name: "Catalog filters", exact: true }).click();
  const filters = page.getByRole("form", { name: "Catalog metadata filters", exact: true });
  const genre = filters.getByLabel("Source genre", { exact: true });
  const format = filters.getByLabel("Catalog format", { exact: true });
  const apply = filters.getByRole("button", { name: "Apply catalog filters", exact: true });
  await genre.fill("Action");
  for (const [mode, title, other, count] of [
    ["MOVIE", film, tv, /No episode total is recorded for this film/],
    ["TV", tv, film, /7 episodes/],
  ]) {
    await format.selectOption(mode);
    await apply.click();
    await expect(details(title)).toBeVisible();
    await expect(details(other)).toHaveCount(0);
    await details(title).click();
    const d = page.getByRole("region", { name: "Catalog details " + title, exact: true });
    await expect(d.getByText("Genres: Action, Fantasy", { exact: true })).toBeVisible();
    await expect(d.getByText(count)).toBeVisible();
    await d.getByText("Ask about catalog facts", { exact: true }).click();
    await d.getByLabel("Question about this title", { exact: true }).fill("سال انتشار فیلم قطار موگن چیه؟");
    await d.getByRole("button", { name: "Show evidence", exact: true }).click();
    const evidence = d.getByRole("region", { name: "Catalog evidence", exact: true });
    const releaseYear = editionEvidenceRow(page, evidence, "Release year");
    await expect(releaseYear).toBeVisible();
    if (mode === "MOVIE") {
      await expect(releaseYear.getByText("2020", { exact: true })).toBeVisible();
    } else {
      await expect(releaseYear.getByText("Unknown for this selection. Choose the exact edition.", { exact: true })).toBeVisible();
      await expect(releaseYear.getByText("2021", { exact: true })).toHaveCount(0);
    }
    await d.getByRole("button", { name: "Close catalog details", exact: true }).click();
  }
  await genre.fill("");
  await format.selectOption("");
  await apply.click();
  await search.fill("");
}

async function verifyFantasyFranchises(page) {
  const catalog = page.getByRole("region", { name: "Catalog", exact: true });
  const search = catalog.getByPlaceholder("Search starter catalog…");
  const open = name => catalog.getByRole("button", { name: "View catalog details " + name, exact: true }).click();
  const panel = name => catalog.getByRole("region", { name: "Catalog details " + name, exact: true });
  const close = name => panel(name).getByRole("button", { name: "Close catalog details", exact: true }).click();
  const sequel = (from, to) => panel(from).getByRole("button", { name: "View sequel: " + to }).click();
  const tv = [
    ["Overlord", 2015, "https://overlord-anime.com/_season1/story.html"],
    ["Overlord II", 2018, "https://overlord-anime.com/_season2/news/7.html"],
    ["Overlord III", 2018, "https://overlord-anime.com/_season2/story/"],
    ["Overlord IV", 2022, "https://overlord-anime.com/_season4/products/"],
  ];
  await search.fill("Overlord");
  await open(tv[0][0]);
  for (const [index, [name, year, source]] of tv.entries()) {
    await expect(panel(name).getByText(new RegExp(year + " · 13 episodes"))).toBeVisible();
    await verifyEpisodeTotalSource(panel(name), source);
    if (tv[index + 1]) await sequel(name, tv[index + 1][0]);
  }
  await close(tv.at(-1)[0]);
  for (const [title, year] of [
    ["Overlord: The Undead King", 2017], ["Overlord: The Dark Hero", 2017],
    ["Overlord: The Sacred Kingdom", 2024],
  ]) {
    await open(title);
    await expect(panel(title).getByText(new RegExp("MOVIE.*" + year))).toBeVisible();
    await expect(panel(title).getByText(/No episode total is recorded for this film/)).toBeVisible();
    if (year === 2024) {
      await expect(panel(title).getByText("Genres: Action, Fantasy", { exact: true })).toBeVisible();
    }
    await verifyEpisodeTotalSource(panel(title));
    await close(title);
  }
  const first = "The Eminence in Shadow";
  const second = first + " Season 2";
  const film = first + ": Lost Echoes";
  await search.fill(first);
  await open(first);
  await expect(panel(first).getByText(/2022 · 20 episodes/)).toBeVisible();
  await verifyEpisodeTotalSource(panel(first), "https://shadow-garden.jp/1st/story/");
  await sequel(first, second);
  await expect(panel(second).getByText(/2023 · 12 episodes/)).toBeVisible();
  await verifyEpisodeTotalSource(panel(second), "https://shadow-garden.jp/2nd/story/");
  await expect(panel(second).getByRole("button", { name: "View sequel: " + film + " · MOVIE · ANNOUNCED", exact: true })).toBeVisible();
  await sequel(second, film);
  const details = panel(film);
  await expect(details.getByText(/MOVIE.*2027/)).toBeVisible();
  await expect(details.getByText(/Month only · Unconfirmed, not an episode schedule/)).toBeVisible();
  await expect(details.locator('time[datetime="2027-05"]')).toHaveCount(1);
  await expect(details.locator('time[datetime^="2027-05-"]')).toHaveCount(0);
  await expect(details.getByRole("link", { name: "Premiere announcement source", exact: true })).toHaveAttribute("href",
    "https://store.kadokawa.co.jp/shop/g/g7015027051402/");
  await expect(details.getByText("No episode schedule is available.", { exact: true })).toBeVisible();
  await verifyEpisodeTotalSource(details);
  await close(film);
  await search.fill("");
}

async function verifyEdgerunnersBatchDates(page) {
  const catalog = page.getByRole("region", { name: "Catalog", exact: true });
  const search = catalog.getByPlaceholder("Search starter catalog…");
  const original = "Cyberpunk: Edgerunners";
  const followup = "Cyberpunk: Edgerunners 2";
  await search.fill("Cyberpunk: Edgerunners");
  await catalog.getByRole("button", { name: "View catalog details " + original, exact: true }).click();
  for (const [title, day, reference] of [
    [original, "2022-09-13", "https://www.cdprojekt.com/en/wp-content/uploads-en/2023/03/management-board-report-on-cd-projekt-group-activities-in-2022-1.pdf#page=30"],
    [followup, "2026-10-20", "https://press.cdprojektred.com/en/news/1876/edgerunners-2-update-announced-for-cyberpunk-2077"],
  ]) {
    const details = catalog.getByRole("region", { name: "Catalog details " + title, exact: true });
    await expect(details.getByText(/ONA.*10 episodes/)).toBeVisible();
    await expect(details.getByText("Genres: Action, Sci-Fi", { exact: true })).toBeVisible();
    await details.getByText("Ask about catalog facts", { exact: true }).click();
    await details.getByLabel("Question about this title", { exact: true }).fill("سال انتشار Cyberpunk: Edgerunners ۲ چیه؟");
    await details.getByRole("button", { name: "Show evidence", exact: true }).click();
    const evidence = details.getByRole("region", { name: "Catalog evidence", exact: true });
    const releaseYear = editionEvidenceRow(page, evidence, "Release year");
    await expect(releaseYear).toBeVisible();
    if (title === original) {
      await expect(releaseYear.getByText("Unknown for this selection. Choose the exact edition.", { exact: true })).toBeVisible();
      await expect(releaseYear.getByText("2022", { exact: true })).toHaveCount(0);
    } else {
      await expect(releaseYear.getByText("2026", { exact: true })).toBeVisible();
    }
    const dates = details.getByRole("region", { name: "Confirmed episode dates", exact: true });
    await expect(dates.getByRole("listitem")).toHaveCount(10);
    for (const episode of [1, 10]) {
      const row = dates.getByRole("listitem").filter({ hasText: new RegExp(`^Episode ${episode} ·`) });
      await expect(row.getByText(day, { exact: true })).toBeVisible();
      await expect(row).toContainText("Time and track unknown");
      await expect(row.getByRole("link", { name: "Release source", exact: true })).toHaveAttribute("href", reference);
    }
    await expect(details.getByText("No episode schedule is available.", { exact: true })).toBeVisible();
    if (title === original) {
      await details.getByRole("button", { name: /^View sequel: Cyberpunk: Edgerunners 2/ }).click();
    } else {
      await details.getByRole("button", { name: "Close catalog details", exact: true }).click();
    }
  }
  await search.fill("");
}

function editionEvidenceRow(page, evidence, label) {
  // A scoped question can withhold several fields with identical copy.
  // Assert only the row for the fact being checked.
  return evidence.locator("dl > div").filter({ has: page.getByText(label, { exact: true }) });
}

async function verifyRecentFranchises(page) {
  const catalog = page.getByRole("region", { name: "Catalog", exact: true });
  const search = catalog.getByPlaceholder("Search starter catalog…");
  const open = name => catalog.getByRole("button", { name: "View catalog details " + name, exact: true }).click();
  const panel = name => catalog.getByRole("region", { name: "Catalog details " + name, exact: true });
  const sequel = (from, to) => panel(from).getByRole("button", { name: "View sequel: " + to }).click();
  const close = name => panel(name).getByRole("button", { name: "Close catalog details", exact: true }).click();

  async function askForCount(name, question, expected) {
    const details = panel(name);
    if (!await details.getByLabel("Question about this title", { exact: true }).isVisible()) {
      await details.getByText("Ask about catalog facts", { exact: true }).click();
    }
    await details.getByLabel("Question about this title", { exact: true }).fill(question);
    await details.getByRole("button", { name: "Show evidence", exact: true }).click();
    const evidence = details.getByRole("region", { name: "Catalog evidence", exact: true });
    const episodeCount = editionEvidenceRow(page, evidence, "Episode count");
    await expect(episodeCount).toBeVisible();
    if (expected !== null) {
      await expect(episodeCount.getByText(String(expected), { exact: true })).toBeVisible();
    } else {
      await expect(episodeCount.getByText("Unknown for this selection. Choose the exact edition.", { exact: true })).toBeVisible();
      await expect(episodeCount.getByText(/^(24|25)$/)).toHaveCount(0);
    }
  }

  await search.fill("Fire Force");
  await open("Fire Force");
  await expect(panel("Fire Force").getByText(/2019 · 24 episodes/)).toBeVisible();
  await askForCount("Fire Force", "فصل سوم چند قسمته؟", null);
  await sequel("Fire Force", "Fire Force Season 2");
  await expect(panel("Fire Force Season 2").getByText(/2020 · 24 episodes/)).toBeVisible();
  await sequel("Fire Force Season 2", "Fire Force Season 3");
  await expect(panel("Fire Force Season 3").getByText(/2025 · 25 episodes/)).toBeVisible();
  await askForCount("Fire Force Season 3", "فصل سوم چند قسمته؟", 25);
  await askForCount("Fire Force Season 3", "How many episodes are in season 3 part 2?", null);
  await expect(panel("Fire Force Season 3").getByText("No episode schedule is available.", { exact: true })).toBeVisible();
  await close("Fire Force Season 3");

  const seasons = ["Dr. Stone: Stone Wars", "Dr. Stone: Ryusui", "Dr. Stone: New World", "Dr. Stone: Science Future", "Dr. Stone: Terraforming"];
  await search.fill("Dr. Stone Season 2");
  await open(seasons[0]);
  await expect(panel(seasons[0]).getByText(/2021 · 11 episodes/)).toBeVisible();
  await sequel(seasons[0], seasons[1]);
  await expect(panel(seasons[1]).getByText(/SPECIAL.*2022 · 1 episodes/)).toBeVisible();
  await sequel(seasons[1], seasons[2]);
  await expect(panel(seasons[2]).getByText(/2023 · 22 episodes/)).toBeVisible();
  await sequel(seasons[2], seasons[3]);
  await expect(panel(seasons[3]).getByText(/2025 · 37 episodes/)).toBeVisible();
  const date = panel(seasons[3]).getByRole("region", { name: "Confirmed episode dates", exact: true })
    .getByRole("listitem").filter({ hasText: /^Episode 37 ·/ });
  await expect(date.getByText("2026-06-25", { exact: true })).toBeVisible();
  await expect(date.getByRole("link", { name: "Release source", exact: true })).toHaveAttribute("href", "https://dr-stone.jp/news/6340/");
  await expect(panel(seasons[3]).getByRole("button", { name: /View sequel: Dr\. Stone: Terraforming.*ANNOUNCED/ })).toBeVisible();
  await sequel(seasons[3], seasons[4]);
  await expect(panel(seasons[4]).getByText(/Episode total unknown/)).toBeVisible();
  await expect(panel(seasons[4]).getByText("No episode schedule is available.", { exact: true })).toBeVisible();
  await expect(panel(seasons[4]).getByRole("link", { name: "Premiere announcement source", exact: true })).toHaveCount(0);
  await close(seasons[4]);
  await search.fill("");
}

async function verifyEpisodeTotalSource(panel, href) {
  const link = panel.getByRole("link", { name: /^Episode total source:/ });
  if (href) {
    await expect(link).toHaveAttribute("href", href);
    await expect(link).toHaveAttribute("rel", "noopener noreferrer");
  } else {
    await expect(link).toHaveCount(0);
  }
}

async function verifySwordArtOnline(page) {
  const catalog = page.getByRole("region", { name: "Catalog", exact: true });
  const search = catalog.getByPlaceholder("Search starter catalog…");
  const open = name => catalog.getByRole("button", { name: "View catalog details " + name, exact: true }).click();
  const panel = name => catalog.getByRole("region", { name: "Catalog details " + name, exact: true });
  const close = name => panel(name).getByRole("button", { name: "Close catalog details", exact: true }).click();
  const tv = [
    ["Sword Art Online", "2012 · 25 episodes", "Season 1", "https://www.swordart-online.net/package/box.html"],
    ["Sword Art Online II", "2014 · 24 episodes", "Season 2", "https://www.swordart-online.net/mothers/story/"],
    ["Sword Art Online: Alicization", "2018 · 24 episodes", "Season 3 · Part 1", "https://sao-alicization.net/1st/bddvd/08.html"],
    ["Sword Art Online: Alicization - War of Underworld", "2019 · 23 episodes", "Season 3 · Part 2", "https://sao-alicization.net/bddvd/08.html"],
  ];
  const aria = "Sword Art Online the Movie: Progressive - Aria of a Starless Night";
  const scherzo = "Sword Art Online the Movie: Progressive - Scherzo of Deep Night";
  const relation = (from, type, to, format) =>
    panel(from).getByRole("button", { name: "View " + type + ": " + to + " · " + format + " · FINISHED", exact: true });
  const exactSearch = page.waitForResponse(response => {
    const url = new URL(response.url());
    return url.pathname === "/api/v1/anime" && url.searchParams.get("q") === "Sword Art Online";
  });
  await search.fill("Sword Art Online");
  assert.equal((await (await exactSearch).json()).items.length, 9);
  const original = catalog.getByRole("button", { name: "View catalog details " + tv[0][0], exact: true });
  const more = catalog.getByRole("button", { name: "Show more catalog matches", exact: true });
  await expect.poll(async () => await original.isVisible() || await more.isVisible()).toBe(true);
  if (!await original.isVisible()) await more.click();
  await open(tv[0][0]);
  for (const [index, [name, facts, scope, source]] of tv.entries()) {
    await expect(panel(name).getByText(facts)).toBeVisible();
    await expect(panel(name).getByText(scope, { exact: true })).toBeVisible();
    await verifyEpisodeTotalSource(panel(name), source);
    await expect(panel(name).getByText("No episode schedule is available.", { exact: true })).toBeVisible();
    if (tv[index + 1]) await relation(name, "sequel", tv[index + 1][0], "TV").click();
  }
  await panel(tv.at(-1)[0]).getByRole("button", { name: "Back to " + tv[0][0], exact: true }).click();
  await expect(relation(tv[0][0], "sequel", aria, "MOVIE")).toHaveCount(0);
  await relation(tv[0][0], "alternative", aria, "MOVIE").click();
  await verifyEpisodeTotalSource(panel(aria));
  await relation(aria, "sequel", scherzo, "MOVIE").click();
  await expect(panel(scherzo).getByText(/2022 · No episode total is recorded for this film/)).toBeVisible();
  await verifyEpisodeTotalSource(panel(scherzo));
  await close(scherzo);
  await search.fill("");
}

async function verifyAlternateAdaptations(page) {
  const catalog = page.getByRole("region", { name: "Catalog", exact: true });
  const search = catalog.getByPlaceholder("Search starter catalog…");
  const open = name => catalog.getByRole("button", { name: "View catalog details " + name, exact: true }).click();
  const panel = name => catalog.getByRole("region", { name: "Catalog details " + name, exact: true });
  for (const [query, first, second, firstFacts, secondFacts, firstSource, secondSource] of [
    ["Hunter x Hunter", "Hunter × Hunter (1999)", "Hunter x Hunter (2011)", /1999 · 62 episodes/, /2011 · 148 episodes/,
      "https://www.nippon-animation.co.jp/work/1803/", "https://www.ntv.co.jp/english/pc/2011/08/hunter-x-hunter.html"],
    ["Fullmetal Alchemist", "Fullmetal Alchemist (2003)", "Fullmetal Alchemist: Brotherhood", /2003 · 51 episodes/, /2009 · 64 episodes/,
      "https://online.aniplex.co.jp/itemTqLEXigu.html", "https://www.aniplex.co.jp/lineup/hagarenfa/products/detail/?id=2238"],
  ]) {
    await search.fill(query);
    await open(first);
    await expect(panel(first).getByText(firstFacts)).toBeVisible();
    await verifyEpisodeTotalSource(panel(first), firstSource);
    await expect(panel(first).getByRole("button", { name: /View sequel:/ })).toHaveCount(0);
    await panel(first).getByRole("button", { name: "View alternative: " + second + " · TV · FINISHED", exact: true }).click();
    await expect(panel(second).getByText(secondFacts)).toBeVisible();
    await verifyEpisodeTotalSource(panel(second), secondSource);
    await expect(panel(second).getByRole("button", { name: /View prequel:/ })).toHaveCount(0);
    await panel(second).getByRole("button", { name: "Close catalog details", exact: true }).click();
  }
  await search.fill("");
}

async function verifyJujutsuKaisenEditions(page) {
  const catalog = page.getByRole("region", { name: "Catalog", exact: true });
  const search = catalog.getByPlaceholder("Search starter catalog…");
  const title = "Jujutsu Kaisen";
  const film = title + " 0";
  const season = n => title + " Season " + n;
  const panel = name => catalog.getByRole("region", { name: "Catalog details " + name, exact: true });
  const open = name => catalog.getByRole("button", { name: "View catalog details " + name, exact: true }).click();
  const close = name => panel(name).getByRole("button", { name: "Close catalog details", exact: true }).click();
  const sequel = (from, to) => panel(from).getByRole("button", { name: "View sequel: " + to }).click();
  await search.fill(title);
  await open(title);
  await expect(panel(title).getByText(/2020 · 24 episodes/)).toBeVisible();
  await verifyEpisodeTotalSource(panel(title), "https://jujutsukaisen.jp/episodes/index_1st.php");
  await panel(title).getByRole("button", { name: "View side story: " + film + " · MOVIE · FINISHED", exact: true }).click();
  await expect(panel(film).getByText(/MOVIE.*2021/)).toBeVisible();
  await expect(panel(film).getByText(/No episode total is recorded for this film/)).toBeVisible();
  await verifyEpisodeTotalSource(panel(film));
  await close(film);
  await open(title);
  await sequel(title, season(2));
  await expect(panel(season(2)).getByText(/2023 · 23 episodes/)).toBeVisible();
  await verifyEpisodeTotalSource(panel(season(2)), "https://jujutsukaisen.jp/episodes/index_2nd.php");
  await sequel(season(2), season(3));
  await expect(panel(season(3)).getByText(/2026 · 12 episodes/)).toBeVisible();
  await verifyEpisodeTotalSource(panel(season(3)), "https://jujutsukaisen.jp/news/20260319_04.php");
  await expect(panel(season(3)).getByRole("button", { name: /View sequel: Jujutsu Kaisen Season 4.*ANNOUNCED/ })).toBeVisible();
  await sequel(season(3), season(4));
  const announced = panel(season(4));
  await expect(announced.getByText("Season 4", { exact: true })).toBeVisible();
  await expect(announced.getByText(/TV.*Episode total unknown/).first()).toBeVisible();
  await verifyEpisodeTotalSource(announced);
  await expect(announced.getByText("No episode schedule is available.", { exact: true })).toBeVisible();
  await expect(announced.getByRole("link", { name: "Premiere announcement source", exact: true })).toHaveCount(0);
  await close(season(4));
  await search.fill("");
}

async function verifyDandadanYearOnlyPlan(page) {
  const catalog = page.getByRole("region", { name: "Catalog", exact: true });
  const search = catalog.getByPlaceholder("Search starter catalog…");
  const panel = name => catalog.getByRole("region", { name: "Catalog details " + name, exact: true });
  const sequel = (from, to) => panel(from).getByRole("button", { name: "View sequel: " + to }).click();
  const first = "Dandadan";
  const second = "Dandadan Season 2";
  const third = "Dandadan Season 3";
  await search.fill(first);
  await catalog.getByRole("button", { name: "View catalog details " + first, exact: true }).click();
  await expect(panel(first).getByText(/2024 · 12 episodes/)).toBeVisible();
  await verifyEpisodeTotalSource(panel(first), "https://www.aniplex.co.jp/dandadan/1st.html");
  await sequel(first, second);
  await expect(panel(second).getByText(/2025 · 12 episodes/)).toBeVisible();
  await verifyEpisodeTotalSource(panel(second), "https://www.aniplex.co.jp/dandadan/2nd.html");
  await sequel(second, third);
  const details = panel(third);
  const verifyPlan = async container => {
    const source = container.getByRole("link", { name: "Premiere announcement source", exact: true });
    await expect(source).toHaveAttribute("href", "https://anime-dandadan.com/news/2673/");
    await expect(container.getByText("2027", { exact: true })).toBeVisible();
    await expect(container.getByText(/Year only · Unconfirmed, not an episode schedule/)).toBeVisible();
    await expect(container.locator("time[datetime^='2027']")).toHaveCount(0);
  };
  await verifyPlan(details);
  await expect(details.getByText(/Episode total unknown/)).toBeVisible();
  await verifyEpisodeTotalSource(details);
  await expect(details.getByText("No episode schedule is available.", { exact: true })).toBeVisible();
  await details.getByText("Ask about catalog facts", { exact: true }).click();
  await details.getByLabel("Question about this title", { exact: true }).fill("فصل سوم داندادان کی پخش می‌شه؟");
  await details.getByRole("button", { name: "Show evidence", exact: true }).click();
  const evidence = details.getByRole("region", { name: "Catalog evidence", exact: true });
  await expect(evidence.getByText("Upcoming schedule (unconfirmed)", { exact: true })).toBeVisible();
  if (new Date().getUTCFullYear() <= 2027) await verifyPlan(evidence);
  else await expect(evidence.getByText("Unknown", { exact: true })).toBeVisible();
  await details.getByRole("button", { name: "Close catalog details", exact: true }).click();
  await search.fill("");
}
