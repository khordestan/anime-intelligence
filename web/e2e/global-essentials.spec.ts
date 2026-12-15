import { expect, test } from "@playwright/test";

test("Global Essentials stays hidden when the public API omits the capability", async ({ page }) => {
  let requests = 0;
  await page.route("**/api/v1", route => route.fulfill({ json: { authenticationRequired: true } }));
  await page.route("**/api/v1/anime**", route => route.fulfill({ json: { items: [] } }));
  await page.route("**/api/v1/recommendations/essentials", route => { requests++; return route.abort(); });
  await page.goto("/");
  await expect(page.getByRole("button", { name: "Sign in", exact: true }).first()).toBeVisible();
  await expect(page.getByRole("region", { name: "Global Essentials" })).toHaveCount(0);
  expect(requests).toBe(0);
});

test("signed-out Essentials opens exact catalog details and retains sibling evidence", async ({ page }) => {
  const items = [
    { animeId: "first", title: "Example", evidence: [{ kind: "JURIED_AWARD_WIN", publisherId: "Test Academy", sourceUrl: "https://award.example/first" }] },
    { animeId: "second", title: "Example II", evidence: [{ kind: "INSTITUTIONAL_SELECTION", publisherId: "Test Registry", sourceUrl: "https://registry.example/second" }] },
  ];
  await page.route("**/api/v1", route => route.fulfill({ json: { authenticationRequired: true, globalEssentialsAvailable: true } }));
  await page.route("**/api/v1/anime**", route => route.fulfill({ json: { items: [] } }));
  await page.route("**/api/v1/anime/second/details", route => {
    expect(route.request().headers().authorization).toBeUndefined();
    return route.fulfill({ json: { anime: { id: "second", title: "Second catalog record", episodeCountKnown: false },
      genres: [], tags: [], studios: [], synonyms: [], relations: [], episodes: [] } });
  });
  await page.route("**/api/v1/recommendations/essentials", route => {
    expect(route.request().headers().authorization).toBeUndefined();
    return route.fulfill({ json: { algorithmVersion: "global-essentials-v1", items } });
  });
  await page.goto("/");
  const lane = page.getByRole("region", { name: "Global Essentials" });
  await expect(lane.getByText(/Global Essentials hasn’t been checked against independent judgments yet/)).toBeVisible();
  await lane.getByRole("button", { name: "Browse Global Essentials" }).click();
  await expect(lane.getByText(/Ties use catalog ID/)).toBeVisible();
  const trigger = lane.getByRole("button", { name: "View catalog details Example II", exact: true });
  await trigger.focus();
  await trigger.press("Enter");
  const details = lane.getByRole("region", { name: "Catalog details Second catalog record", exact: true });
  await expect(details.getByRole("heading", { name: "Second catalog record", exact: true })).toBeVisible();
  await expect(lane.getByRole("region", { name: "Catalog details Example II", exact: true })).toHaveCount(0);
  const close = details.getByRole("button", { name: "Close catalog details" });
  await expect(close).toBeFocused();
  await expect(lane.getByRole("link", { name: "Juried award win · Test Academy" })).toHaveAttribute("href", items[0].evidence[0].sourceUrl);
  await close.press("Space");
  await expect(trigger).toBeFocused();
  await expect(details).toHaveCount(0);
});
