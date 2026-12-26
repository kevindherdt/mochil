// e2e/discover-rows.spec.ts — the shared row geometry: no edge fade, phone rows reach both screen edges,
// wider rows stop at the content edge, cards per row and the next-card peek stay put, artwork shadows have
// room inside the scroller, wide-card second lines ellipsis without shortening the time left, and a tap on a
// touch device never leaves a card enlarged. Hermetic: every Discover endpoint is fulfilled locally.
import { expect, test, type Page } from "@playwright/test";

const cover = `data:image/svg+xml;utf8,${encodeURIComponent(
  '<svg xmlns="http://www.w3.org/2000/svg" width="240" height="360"><rect width="240" height="360" fill="#43607a"/></svg>',
)}`;

function readingItems() {
  return Array.from({ length: 10 }, (_, index) => ({
    id: `book-${index}`,
    title: `Book ${index}`,
    authors: ["Author Name"],
    library_id: "books",
    library_kind: "books",
    cover_url: cover,
    fraction: 0.4,
    updated_at: 1,
  }));
}

function listeningItems() {
  return Array.from({ length: 8 }, (_, index) => ({
    id: `audio-${index}`,
    library_id: "podcasts",
    library_kind: "podcasts",
    title: `Listening ${index}`,
    artist:
      index === 0
        ? "An Extremely Long Author Name That Should End In An Ellipsis Before The Time Left"
        : "Short Author",
    artwork_url: cover,
    stream_url: `/stream/audio-${index}`,
    duration_seconds: 3600,
    progress: { position_seconds: 900, duration_seconds: 3600 },
  }));
}

function watchingItems() {
  return Array.from({ length: 8 }, (_, index) => ({
    id: `video-${index}`,
    library_id: "tv",
    title: `Watching ${index}`,
    show: `Show ${index}`,
    season: 1,
    episode: index + 1,
    episode_title: `Episode ${index}`,
    backdrop_url: cover,
    artwork_url: cover,
    duration_seconds: 3600,
    progress: { position_seconds: 900, duration_seconds: 3600 },
  }));
}

function recentlyAddedItems() {
  return Array.from({ length: 10 }, (_, index) => ({
    id: `recent-${index}`,
    library_id: "books",
    library_name: "Books",
    kind: "books",
    entry_kind: "book",
    title: `Recent ${index}`,
    subtitle: "Author Name",
    artwork_url: cover,
    added_at: 1798000000 - index,
    count: 1,
    item_id: `recent-${index}`,
  }));
}

async function mockDiscover(page: Page): Promise<void> {
  await page.route("**/api/reading**", (route) => route.fulfill({ json: readingItems() }));
  await page.route("**/api/audio-progress**", (route) => route.fulfill({ json: listeningItems() }));
  await page.route("**/api/video-progress**", (route) => route.fulfill({ json: watchingItems() }));
  await page.route("**/api/recently-added**", (route) => route.fulfill({ json: recentlyAddedItems() }));
  await page.route("**/api/libraries**", (route) => route.fulfill({ json: [] }));
  await page.route("**/api/modules**", (route) => route.fulfill({ json: [] }));
  await page.route("**/api/version**", (route) =>
    route.fulfill({ json: { product: "Mochil", version: "0.0.0", commit: "e2e", go: "1", started: "2026-01-01T00:00:00Z" } }),
  );
  await page.route("**/api/theme**", (route) => route.fulfill({ status: 404, body: "" }));
}

async function waitForRows(page: Page): Promise<void> {
  await expect(page.getByRole("heading", { name: "Continue reading" })).toBeVisible();
  await expect(page.getByRole("list", { name: "Continue reading" })).toBeVisible();
  await expect(page.getByRole("list", { name: "Continue listening" })).toBeVisible();
  await expect(page.locator('[role="list"][aria-label="Continue reading"] > *')).toHaveCount(10);
  await expect(page.locator('[role="list"][aria-label="Continue listening"] > *')).toHaveCount(8);
}

interface RowGeometry {
  heading: { left: number; right: number };
  rail: { left: number; right: number; top: number; bottom: number };
  cards: Array<{ left: number; right: number; top: number; bottom: number }>;
  styles: {
    maskImage: string;
    webkitMaskImage: string;
    backgroundImage: string;
    paddingTop: number;
    paddingBottom: number;
    paddingLeft: number;
  };
  art: { shadow: string; left: number; top: number };
  docOverflow: number;
  mainOverflow: number;
}

async function measureReadingRow(page: Page): Promise<RowGeometry> {
  return page.evaluate(() => {
    const heading = [...document.querySelectorAll("h2")].find((node) => node.textContent === "Continue reading");
    const rail = document.querySelector('[role="list"][aria-label="Continue reading"]');
    if (heading === undefined || rail === null) throw new Error("Continue reading row missing");
    const headingRect = heading.getBoundingClientRect();
    const railRect = rail.getBoundingClientRect();
    const cards = [...rail.children].map((child) => {
      const rect = child.getBoundingClientRect();
      return { left: rect.left, right: rect.right, top: rect.top, bottom: rect.bottom };
    });
    const style = getComputedStyle(rail);
    const firstCard = rail.children[0];
    if (firstCard === undefined) throw new Error("Continue reading row is empty");
    const art = firstCard.querySelector('[data-artwork-ratio]')?.parentElement ?? firstCard;
    const artRect = art.getBoundingClientRect();
    const artStyle = getComputedStyle(art);
    const main = document.querySelector("main");
    return {
      heading: { left: headingRect.left, right: headingRect.right },
      rail: { left: railRect.left, right: railRect.right, top: railRect.top, bottom: railRect.bottom },
      cards,
      styles: {
        maskImage: style.maskImage,
        webkitMaskImage: (style as CSSStyleDeclaration & { webkitMaskImage: string }).webkitMaskImage,
        backgroundImage: style.backgroundImage,
        paddingTop: Number.parseFloat(style.paddingTop),
        paddingBottom: Number.parseFloat(style.paddingBottom),
        paddingLeft: Number.parseFloat(style.paddingLeft),
      },
      art: { shadow: artStyle.boxShadow, left: artRect.left, top: artRect.top },
      docOverflow: document.documentElement.scrollWidth - window.innerWidth,
      mainOverflow: main === null ? 0 : main.scrollWidth - main.clientWidth,
    };
  });
}

test.describe("Discover rows", () => {
  test("run to the screen edge on phones, stop at the content edge on wider screens, and keep the card ladder", async ({
    page,
  }) => {
    await mockDiscover(page);

    const expectations: Array<{ width: number; cards: number; phone: boolean }> = [
      { width: 390, cards: 3, phone: true },
      { width: 768, cards: 4, phone: false },
      { width: 1440, cards: 6, phone: false },
    ];

    for (const expectation of expectations) {
      // Set the viewport before navigation so each shell variant mounts at its own width (WebKit does not
      // re-run ShellVariant's resize listener for a programmatic viewport change in this test).
      await page.setViewportSize({ width: expectation.width, height: 844 });
      await page.goto("/discover");
      await waitForRows(page);
      const geometry = await measureReadingRow(page);

      // No mask or gradient remains on the rail, in any theme.
      expect(geometry.styles.maskImage).toBe("none");
      expect(geometry.styles.webkitMaskImage).toBe("none");
      expect(geometry.styles.backgroundImage).toBe("none");

      // First card lines up with its heading at rest.
      expect(Math.abs((geometry.cards[0]?.left ?? 0) - geometry.heading.left)).toBeLessThanOrEqual(1);

      // Cards per row are unchanged at 390 / 768 / 1440, and the next card still peeks by 16px.
      const fullCards = geometry.cards.filter(
        (card) => card.left >= geometry.heading.left - 1 && card.right <= geometry.heading.right + 1,
      );
      expect(fullCards, `width ${expectation.width}`).toHaveLength(expectation.cards);
      const next = geometry.cards[expectation.cards];
      expect(next, `next card at ${expectation.width}`).toBeDefined();
      expect(Math.abs(geometry.rail.right - (next?.left ?? 0) - 16)).toBeLessThanOrEqual(1);

      if (expectation.phone) {
        // Phone: the scroller runs to both screen edges.
        expect(geometry.rail.left).toBeLessThanOrEqual(0.5);
        expect(Math.abs(expectation.width - geometry.rail.right)).toBeLessThanOrEqual(0.5);
      } else {
        // Wider: the row stops cleanly at the content edge and never runs under the sidebar.
        expect(Math.abs(geometry.rail.right - geometry.heading.right)).toBeLessThanOrEqual(1);
        if (expectation.width >= 1100) {
          const sidebar = await page.getByRole("navigation", { name: "Primary" }).boundingBox();
          expect(sidebar).not.toBeNull();
          expect(geometry.rail.left).toBeGreaterThanOrEqual((sidebar?.x ?? 0) + (sidebar?.width ?? 0) - 1);
        }
      }

      // The artwork's soft shadow has room inside the scroller at the top, bottom and left.
      expect(geometry.styles.paddingTop).toBeGreaterThanOrEqual(16);
      expect(geometry.styles.paddingBottom).toBeGreaterThanOrEqual(32);
      expect(geometry.styles.paddingLeft).toBeGreaterThanOrEqual(16);
      expect(geometry.art.shadow).not.toBe("none");
      expect(geometry.art.left - geometry.rail.left).toBeGreaterThanOrEqual(15);

      // The page itself never scrolls sideways.
      expect(geometry.docOverflow, `document overflow at ${expectation.width}`).toBeLessThanOrEqual(1);
      expect(geometry.mainOverflow, `main overflow at ${expectation.width}`).toBeLessThanOrEqual(1);
    }
  });

  test("the second line of the wide card ellipsises the left text and keeps the time left intact", async ({ page }) => {
    await mockDiscover(page);
    await page.goto("/discover");
    await waitForRows(page);

    const result = await page.evaluate(() => {
      const rail = document.querySelector('[role="list"][aria-label="Continue listening"]');
      const card = rail?.children[0];
      if (rail === null || card === undefined) throw new Error("Continue listening card missing");
      const detail = card.querySelector('[class*="_detail_"]');
      const time = card.querySelector('[class*="_time_"]');
      if (!(detail instanceof HTMLElement) || !(time instanceof HTMLElement)) {
        throw new Error("wide card second-line parts missing");
      }
      const detailStyle = getComputedStyle(detail);
      const timeStyle = getComputedStyle(time);
      const cardRect = card.getBoundingClientRect();
      const timeRect = time.getBoundingClientRect();
      return {
        detailClient: detail.clientWidth,
        detailScroll: detail.scrollWidth,
        detailOverflow: detailStyle.overflow,
        detailTextOverflow: detailStyle.textOverflow,
        detailWhiteSpace: detailStyle.whiteSpace,
        timeClient: time.clientWidth,
        timeScroll: time.scrollWidth,
        timeWhiteSpace: timeStyle.whiteSpace,
        timeText: time.textContent,
        timeInside: timeRect.left >= cardRect.left - 1 && timeRect.right <= cardRect.right + 1,
        timeWidth: timeRect.width,
      };
    });

    expect(result.detailScroll).toBeGreaterThan(result.detailClient + 1);
    expect(result.detailOverflow).toBe("hidden");
    expect(result.detailTextOverflow).toBe("ellipsis");
    expect(result.detailWhiteSpace).toBe("nowrap");
    expect(result.timeScroll).toBeLessThanOrEqual(result.timeClient + 1);
    expect(result.timeWhiteSpace).toBe("nowrap");
    expect(result.timeText).toMatch(/left$/);
    expect(result.timeInside).toBe(true);
    expect(result.timeWidth).toBeGreaterThan(20);
  });

  test("the shared pill row has no fade and still shows a clipped next pill", async ({ page }) => {
    await page.goto("/__gallery");
    await expect(page.locator('[data-gallery-section="pillrow"]')).toBeVisible();
    const data = await page.evaluate(() => {
      const tablist = document.querySelector('[data-gallery-section="pillrow"] [role="tablist"]');
      if (tablist === null) throw new Error("PillRow tablist missing");
      const style = getComputedStyle(tablist);
      const rect = tablist.getBoundingClientRect();
      const tabs = [...tablist.querySelectorAll('[role="tab"]')].map((tab) => tab.getBoundingClientRect());
      return {
        maskImage: style.maskImage,
        webkitMaskImage: (style as CSSStyleDeclaration & { webkitMaskImage: string }).webkitMaskImage,
        backgroundImage: style.backgroundImage,
        scrollWidth: tablist.scrollWidth,
        clientWidth: tablist.clientWidth,
        clippedPills: tabs.filter((tab) => tab.left < rect.right - 1 && tab.right > rect.right + 1).length,
      };
    });
    expect(data.maskImage).toBe("none");
    expect(data.webkitMaskImage).toBe("none");
    expect(data.backgroundImage).toBe("none");
    expect(data.scrollWidth).toBeGreaterThan(data.clientWidth + 2);
    expect(data.clippedPills).toBeGreaterThan(0);
  });
});

test.describe("hover-capable devices", () => {
  test("hover still scales the card artwork", async ({ page }) => {
    await page.goto("/__gallery");
    const section = page.locator('[data-gallery-section="media-grid-books"]');
    await expect(section).toBeVisible();
    const card = section.locator('[role="button"]').first();
    await expect(card).toBeVisible();
    expect(await card.getAttribute("class")).toContain("hoverable");
    const art = card.locator(":scope > *").first();
    await card.hover();
    await expect
      .poll(() => art.evaluate((node) => getComputedStyle(node).transform))
      .not.toBe("none");
  });
});

test.describe("touch devices", () => {
  test.use({ hasTouch: true });

  test("a tap leaves no card enlarged", async ({ page }) => {
    await page.goto("/__gallery");
    const section = page.locator('[data-gallery-section="media-grid-books"]');
    await expect(section).toBeVisible();
    const card = section.locator('[role="button"]').first();
    await expect(card).toBeVisible();
    const media = await page.evaluate(() => matchMedia("(hover: hover) and (pointer: fine)").matches);
    expect(media).toBe(false);
    expect(await card.getAttribute("class")).not.toContain("hoverable");
    const art = card.locator(":scope > *").first();
    const before = await art.evaluate((node) => getComputedStyle(node).transform);
    await card.tap();
    await page.waitForTimeout(50);
    const after = await art.evaluate((node) => getComputedStyle(node).transform);
    expect(after).toBe(before);
    expect(after === "none" || after === "matrix(1, 0, 0, 1, 0, 0)").toBe(true);
    expect(await card.getAttribute("class")).not.toContain("hoverable");
  });
});

for (const mode of ["light", "dark"] as const) {
  test(`WebKit ${mode} theme: no row fade and the wide card still ellipsises`, async ({ page, browserName }) => {
    test.skip(browserName !== "webkit", "theme check is WebKit-specific");
    await page.addInitScript((themeMode) => {
      window.localStorage.setItem("mochil:theme", JSON.stringify({ palette: "mochil", mode: themeMode, account: "" }));
    }, mode);
    await mockDiscover(page);
    await page.goto("/discover");
    await waitForRows(page);
    expect(await page.evaluate(() => document.documentElement.dataset.palette)).toBe("mochil");
    expect(await page.evaluate(() => document.documentElement.dataset.theme)).toBe(mode);
    const geometry = await measureReadingRow(page);
    expect(geometry.styles.maskImage).toBe("none");
    expect(geometry.styles.webkitMaskImage).toBe("none");
    expect(geometry.docOverflow).toBeLessThanOrEqual(1);
    const detail = page.locator('[role="list"][aria-label="Continue listening"] > *').first().locator('[class*="_detail_"]');
    await expect(detail).toHaveCSS("text-overflow", "ellipsis");
    expect(await detail.evaluate((node) => node.scrollWidth > node.clientWidth + 1)).toBe(true);
    const background = await page.evaluate(() => getComputedStyle(document.body).backgroundColor);
    expect(background).not.toBe("rgba(0, 0, 0, 0)");
  });
}
