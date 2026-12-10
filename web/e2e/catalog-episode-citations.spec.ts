import { expect, test } from "@playwright/test";

const id = "2fdc68ab-4f6e-8c6c-9a5b-bef94aba16db";
const staleId = "2fdc68ab-4f6e-8c6c-9a5b-bef94aba16da";
const title = "Jujutsu Kaisen Season 3";
const provider = "offline-preview-reviewed-jujutsu-kaisen";
const url = "https://jujutsukaisen.jp/news/20260319_04.php";
const facts = {
  anime: { id, title, mediaType: "TV", status: "FINISHED", releaseYear: 2026, episodeCountKnown: true, episodeCount: 12 },
  provider, seasonNumber: 3,
  externalIds: [{ provider, externalId: "season-3" }],
  genres: [], studios: [], tags: [], synonyms: [], relations: [], episodes: [],
};

for (const variant of ["exact", "corrected total", "selected other field source", "lookalike ID", "redirect", "pending total"] as const) {
  test("publisher episode total citation: " + variant, async ({ page }) => {
    const requested = variant === "lookalike ID" || variant === "redirect" ? staleId : id;
    const metadata = structuredClone(facts);
    if (variant === "corrected total") metadata.anime.episodeCount = 13;
    if (variant === "lookalike ID") metadata.anime.id = staleId;
    if (variant === "pending total") metadata.anime.episodeCountKnown = false;
    const details = {
      ...metadata,
      ...(variant === "selected other field source" ? { fieldSources: [{ field: "episodeCount", mode: "SELECT", revision: 1, provider: "unreviewed-for-this-link" }] } : {}),
      policy_url: "https://example.test/not-a-catalog-citation",
    };
    let publisherRequests = 0;
    await page.route("https://jujutsukaisen.jp/**", route => {
      publisherRequests++;
      return route.abort();
    });
    const headers = {
      "Access-Control-Allow-Origin": "http://127.0.0.1:3000",
      "Access-Control-Allow-Headers": "Authorization, Content-Type",
      "Access-Control-Allow-Methods": "GET, OPTIONS",
    };
    await page.route("http://localhost:8080/api/v1**", async route => {
      const path = new URL(route.request().url()).pathname.replace("/api/v1", "");
      const send = (body: unknown) => route.fulfill({ status: 200, headers, contentType: "application/json", body: JSON.stringify(body) });
      if (route.request().method() === "OPTIONS") return route.fulfill({ status: 204, headers });
      if (path === "") return send({ authenticationRequired: false });
      if (path === "/anime") return send({ items: [] });
      if (path === "/tracker") return send({ items: [{ id: "entry", animeId: requested, title, watchStatus: "WATCHING", episodesWatched: 0 }] });
      if (path === "/anime/" + requested + "/details") return send(details);
      return route.fulfill({ status: 404, headers, contentType: "application/json", body: "{}" });
    });
    await page.goto("/");
    await page.getByRole("button", { name: "View catalog details " + title, exact: true }).click();
    const panel = page.getByRole("region", { name: "Catalog details " + title, exact: true });
    await expect(panel.getByRole("heading", { name: title, exact: true })).toBeVisible();
    const link = panel.getByRole("link", { name: /^Episode total source:/ });
    if (variant === "exact") {
      await expect(link).toHaveAttribute("href", url);
      await expect(link).toHaveAttribute("rel", "noopener noreferrer");
    } else {
      await expect(link).toHaveCount(0);
    }
    await expect(panel.locator('a[href="https://example.test/not-a-catalog-citation"]')).toHaveCount(0);
    expect(publisherRequests).toBe(0);
  });
}
