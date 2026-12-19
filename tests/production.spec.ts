import { expect, test, type Page } from "@playwright/test";

const studies = ["finsight", "redbrick", "teach", "schneider-electric"];
const paths = ["/", "/about", "/observatory", ...studies.map((slug) => `/projects/${slug}`)];
const configured = process.env.SITE_ORIGIN;
const publicOrigin = configured && (!process.env.VERCEL_ENV || process.env.VERCEL_ENV === "production")
  ? new URL(configured).origin
  : null;
const noIndex = "noindex, nofollow";
const pdfPolicy = "base-uri 'none'; frame-ancestors 'none'; form-action 'self'";
const security = {
  "x-content-type-options": "nosniff",
  "referrer-policy": "strict-origin-when-cross-origin",
  "permissions-policy": "camera=(), microphone=(), geolocation=()",
  "content-security-policy": `${pdfPolicy}; object-src 'none'`,
  "x-frame-options": "DENY",
};

const errors: string[] = [];
const externalRequests: string[] = [];

test.beforeEach(async ({ baseURL, context, page }) => {
  errors.length = 0;
  externalRequests.length = 0;
  await context.route("**/*", (route) => {
    const url = route.request().url();
    if (new URL(url).origin === baseURL) return route.continue();
    externalRequests.push(url);
    return route.abort();
  });
  page.on("pageerror", (error) => errors.push(error.message));
});

test.afterEach(() => {
  expect(externalRequests).toEqual([]);
  expect(errors).toEqual([]);
});

async function expectNoOverflow(page: Page) {
  // Firefox cannot resolve page promises with scripting disabled.
  await expect.poll(() => page.evaluate(() => document.fonts.status)).toBe("loaded");
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true);
}

async function expectAnchor(page: Page, href: string) {
  await expect(page).toHaveURL((url) => url.hash === href);
  await expect(page.locator(`${href}:target`)).toBeVisible();
}

test.describe("without JavaScript at 320 CSS pixels", () => {
  test.use({ javaScriptEnabled: false, viewport: { width: 320, height: 800 } });

  for (const path of paths) {
    test(`${path} is readable and has the right metadata and headers`, async ({ page }) => {
      const response = await page.goto(path);
      expect(response?.status()).toBe(200);
      expect(response?.headers()).toMatchObject(security);
      await expect(page.getByRole("heading", { level: 1 })).toHaveCount(1);
      await expectNoOverflow(page);
      if (path === "/") await expect(page).toHaveTitle("Dean DiCarlo · Engineering Portfolio");
      if (publicOrigin) {
        const url = path === "/" ? publicOrigin : new URL(path, publicOrigin).href;
        await expect(page.locator('link[rel="canonical"]')).toHaveAttribute("href", url);
        await expect(page.locator('meta[property="og:url"]')).toHaveAttribute("content", url);
        await expect(page.locator('meta[property="og:image"]')).toHaveAttribute("content", `${publicOrigin}/notebook.png`);
        await expect(page.locator('meta[name="twitter:card"]')).toHaveAttribute("content", "summary_large_image");
        await expect(page.locator('meta[name="twitter:image"]')).toHaveAttribute("content", `${publicOrigin}/notebook.png`);
        await expect(page.locator('meta[name="robots"][content*="noindex"]')).toHaveCount(0);
        expect(response?.headers()["x-robots-tag"]).toBeUndefined();
      } else {
        await expect(page.locator('link[rel="canonical"], meta[property="og:url"], meta[name="twitter:card"]')).toHaveCount(0);
        await expect(page.locator('meta[name="robots"]')).toHaveAttribute("content", noIndex);
        expect(response?.headers()["x-robots-tag"]).toBe(noIndex);
      }
    });
  }

  test("evidence, section indexes and matching Observatory rows work", async ({ page }) => {
    for (const [slug, anchor] of [["finsight", "#results"], ["redbrick", "#evidence"], ["teach", "#walkthrough"]]) {
      await page.goto("/");
      await page.locator(`.study-proof[href="/projects/${slug}${anchor}"]`).click();
      await expectAnchor(page, anchor);
    }
    await page.getByRole("link", { name: "See the illustrative source record" }).click();
    await expectAnchor(page, "#synthetic-schedule");
    for (const slug of studies) {
      const path = `/projects/${slug}`;
      await page.goto(path);
      const links = await page.getByRole("navigation", { name: "In this study" }).getByRole("link").all();
      expect(links.length).toBeGreaterThanOrEqual(4);
      for (const link of links) {
        const href = await link.getAttribute("href");
        expect(href ?? "").toMatch(/^#[a-z-]+$/);
        await link.click();
        await expectAnchor(page, href ?? "");
      }
      await page.getByRole("link", { name: "View in Observatory" }).click();
      await expectAnchor(page, `#scope-${slug}`);
      const row = page.locator(`#scope-${slug}`);
      await row.locator("summary").click();
      await expect(row.locator(`a[href="${path}"]`)).toBeVisible();
    }
  });

  test("missing and archive routes return real 404s with recovery links", async ({ page }) => {
    for (const path of ["/projects/halocline", "/projects/muto", "/projects/portfolio", "/projects/unknown", "/unrelated"]) {
      expect((await page.goto(path))?.status()).toBe(404);
      await expect(page.getByRole("heading", { level: 1, name: "Page not found." })).toBeVisible();
      await expect(page).toHaveTitle(/Not found/);
      await expect(page.locator('meta[name="robots"]').first()).toHaveAttribute("content", /noindex/);
      await expect(page.locator('link[rel="canonical"]')).toHaveCount(0);
      await expect(page.getByRole("link", { name: "Selected work" })).toHaveAttribute("href", "/#work");
      await expect(page.getByRole("link", { name: "Project Observatory" })).toHaveAttribute("href", "/observatory");
      await expectNoOverflow(page);
    }
  });
});

test("discovery files, local assets and disabled history have the right responses", async ({ request }) => {
  const robots = await request.get("/robots.txt");
  expect(robots.status()).toBe(200);
  const rules = (await robots.text()).split(/\r?\n/).filter(Boolean);
  expect(rules).toEqual(["User-Agent: *", "Allow: /", ...(publicOrigin ? [`Sitemap: ${publicOrigin}/sitemap.xml`] : [])]);
  const sitemap = await request.get("/sitemap.xml");
  expect(sitemap.status()).toBe(200);
  const urls = [...(await sitemap.text()).matchAll(/<loc>([^<]+)<\/loc>/g)].map((match) => match[1]);
  expect(urls.sort()).toEqual(publicOrigin ? paths.map((path) => new URL(path, publicOrigin).href).sort() : []);

  const pdf = await request.get("/dean-dicarlo-general.pdf");
  expect(pdf.status()).toBe(200);
  expect(pdf.headers()["content-type"]).toMatch(/^application\/pdf/);
  expect(pdf.headers()["x-robots-tag"]).toBe(noIndex);
  expect(pdf.headers()["content-security-policy"]).toBe(pdfPolicy);
  const icon = await request.get("/icon.svg");
  expect(icon.status()).toBe(200);
  expect(icon.headers()["content-type"]).toMatch(/^image\/svg\+xml/);
  const card = await request.get("/notebook.png");
  expect(card.status()).toBe(200);
  expect(card.headers()["content-type"]).toMatch(/^image\/png/);
  const png = await card.body();
  expect([png.readUInt32BE(16), png.readUInt32BE(20)]).toEqual([1200, 630]);

  const known = await request.get("/api/observatory/finsight/history");
  expect(known.status()).toBe(200);
  expect(known.headers()).toMatchObject({ "cache-control": "no-store", "x-robots-tag": noIndex });
  expect(await known.json()).toEqual({ slug: "finsight", status: "unavailable", history: null });
  const unknown = await request.get("/api/observatory/unknown/history");
  expect(unknown.status()).toBe(404);
  expect(unknown.headers()).toMatchObject({ "cache-control": "no-store", "x-robots-tag": noIndex });
});

test("desktop navigation and milestone disclosure work with JavaScript and no history fetch", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  const historyRequests: string[] = [];
  const consoleErrors: string[] = [];
  page.on("request", (request) => {
    if (new URL(request.url()).pathname.startsWith("/api/observatory/")) historyRequests.push(request.url());
  });
  page.on("console", (message) => {
    if (message.type() === "error") consoleErrors.push(message.text());
  });
  expect((await page.goto("/"))?.status()).toBe(200);
  await expectNoOverflow(page);
  await page.keyboard.press("Tab");
  await expect(page.getByRole("link", { name: "Skip to content" })).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(page.locator("main")).toBeFocused();
  await page.getByRole("navigation", { name: "Main" }).getByRole("link", { name: "Observatory" }).click();
  await expect(page).toHaveURL(/\/observatory$/);
  await expectNoOverflow(page);
  await expect(page.getByText("Import history", { exact: true })).toHaveCount(0);
  await page.keyboard.press("Tab");
  const finsight = page.locator("#scope-finsight");
  const summary = finsight.locator("summary");
  await summary.focus();
  await expect(summary).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(finsight.getByText("Milestone evidence", { exact: true })).toBeVisible();
  await expect(finsight.getByText("Evaluate and document the study", { exact: true })).toBeVisible();
  expect(historyRequests).toEqual([]);
  expect(consoleErrors).toEqual([]);
});
