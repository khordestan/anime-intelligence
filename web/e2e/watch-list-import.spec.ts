import { expect, test } from "@playwright/test";

test("watch-list import uploads only after submit and shows added and skipped counts", async ({ page }) => {
  const data = { version: 1, entries: [{ animeId: "30000000-0000-4000-8000-000000000841", watchStatus: "WATCHING" }] };
  const uploads: unknown[] = [];
  let previews = 0;
  await page.route("http://localhost:8080/api/v1**", async route => {
    const request = route.request();
    const path = new URL(request.url()).pathname.replace("/api/v1", "");
    const headers = {
      "Access-Control-Allow-Origin": "http://127.0.0.1:3000",
      "Access-Control-Allow-Headers": "Authorization, Content-Type",
      "Access-Control-Allow-Methods": "GET, POST, OPTIONS",
    };
    const send = (json: unknown) => route.fulfill({ status: 200, headers, json });
    if (request.method() === "OPTIONS") return route.fulfill({ status: 204, headers });
    if (path === "") return send({ authenticationRequired: true });
    if (path === "/auth/login") return send({
      token: "synthetic-test-token",
      expiresAt: new Date(Date.now() + 60000).toISOString(),
      user: { id: "synthetic-owner", email: "import@example.test", emailVerified: true },
    });
    if (path === "/tracker/import/preview") {
      previews++;
      if (previews === 2) return route.fulfill({ status: 422, headers, json: {
        error: "watch_list_catalog_mismatch", entryNumber: 1, reason: "missing_catalog_title",
        message: "private details must stay hidden",
      } });
      return send({ added: 1, skipped: 0, redirected: 1 });
    }
    if (path === "/tracker/import") {
      expect(request.method()).toBe("POST");
      uploads.push(request.postDataJSON());
      return send({ added: 1, skipped: 0, redirected: 1 });
    }
    return send({ items: [] });
  });
  await page.goto("/");
  await page.getByLabel("Email", { exact: true }).fill("import@example.test");
  await page.getByLabel("Password", { exact: true }).fill("synthetic-password");
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await page.getByRole("button", { name: "Import watch list", exact: true }).click();
  await page.getByLabel("Anime Intelligence watch-list JSON").setInputFiles({
    name: "watch-list.json",
    mimeType: "application/json",
    buffer: Buffer.from(JSON.stringify(data)),
  });
  expect(uploads).toEqual([]);
  await page.getByRole("button", { name: "Preview import" }).click();
  await expect(page.getByText("Would add 1. Would skip 0 already in your library. Updated catalog IDs: 1.")).toBeVisible();
  await page.getByRole("button", { name: "Preview import" }).click();
  await expect(page.getByText("Entry 1 in your watch-list file references a title missing from this catalog. No titles were added.", { exact: true })).toBeVisible();
  await expect(page.getByText("Would add 1.", { exact: false })).toHaveCount(0);
  await expect(page.getByText("private details must stay hidden")).toHaveCount(0);

  expect(uploads).toEqual([]);
  await page.getByRole("button", { name: "Import new titles" }).click();
  await expect(page.getByText("Watch list imported. Added 1. Skipped 0 already in your library. Updated catalog IDs: 1.")).toBeVisible();
  expect(uploads).toEqual([data]);
});
