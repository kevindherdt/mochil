// e2e/detail-pages.spec.ts — the detail pages' phone-width promise: no page scrolls sideways at 390px even with
// long titles, long metadata, long descriptions, a wide-thumbnail episode list and the version/audio/subtitle line.
// Hermetic like shell.spec.ts: every API the four screens read is fulfilled from inline fixtures.
import { expect, test, type Page } from "@playwright/test";

const longTitle = "The Extraordinarily Long Title That Keeps Going And Going Without Any Spaces ToBreakItAtAll";
const longDescription =
  "A translator returns to the island where she learned to speak, and finds that nobody there will say her name. " +
  "The harbour freezes, the phones go quiet, and every letter that arrives seems addressed to somebody else. " +
  "She keeps a ledger of the days, the tides and the words nobody will use.";

const movie = {
  id: "movie-1",
  title: longTitle,
  year: 2024,
  revision: "rev-movie",
  duration_seconds: 6000,
  hls_url: "/api/video-hls/films/movie-1/1/index.m3u8",
  artwork_url: "/api/video-artwork/films/movie-1",
  backdrop_url: "/api/video-artwork/films/movie-1?kind=backdrop",
  overview: longDescription,
  progress: { position_seconds: 1200, duration_seconds: 6000 },
  audio_streams: [
    { index: 1, language: "eng", title: "English 5.1", default: true },
    { index: 2, language: "jpn" },
  ],
  subtitle_streams: [
    { index: 3, language: "eng", text: true },
    { index: 4, language: "jpn", text: true },
  ],
  versions: [
    { id: "src-1", label: "1080p WEB-DL Example Release With A Long Name" },
    { id: "src-2", label: "720p HDTV" },
  ],
};

const show = {
  name: longTitle,
  source_name: "series-1",
  item_id: "series-1",
  count: 3,
  year: 2021,
  artwork_url: "/api/video-artwork/tv/series-1",
  backdrop_url: "/api/video-artwork/tv/series-1?kind=backdrop",
  overview: longDescription,
  seasons: [
    { number: 1, count: 2 },
    { number: 2, count: 1 },
  ],
};

const episodes = [
  {
    id: "ep-1",
    title: longTitle,
    episode: 1,
    season: 1,
    overview: longDescription,
    duration_seconds: 2400,
    artwork_url: "/api/video-artwork/tv/ep-1",
    progress: { position_seconds: 1200, duration_seconds: 2400 },
  },
  {
    id: "ep-2",
    title: "Second",
    episode: 2,
    season: 1,
    overview: "The second one.",
    duration_seconds: 2700,
    artwork_url: "/api/video-artwork/tv/ep-2",
    progress: { position_seconds: 2700, duration_seconds: 2700, finished: true },
  },
];

const book = {
  id: "book-0",
  title: longTitle,
  authors: ["Ada Ferreira", "Bartholomew Longname-Vandermeer"],
  series: "Harbour Saga",
  series_index: 2,
  library_id: "books",
  library_kind: "books",
  format: "epub",
  publisher: "A Publisher With A Long Name",
  published: "2020-01-01",
  description: longDescription,
  cover_url: "/covers/book-0",
  read_url: "/reader/books/book-0",
  reading_progress: { fraction: 0.25, updated_at: 1 },
};

const track = {
  id: "track-1",
  title: longTitle,
  artist: "Ada Ferreira",
  album: "An Album With A Very Long Name Indeed",
  container: "FLAC",
  artwork_url: "/api/audio-artwork/music/track-1",
  stream_url: "/stream/music/track-1",
  download_url: "/stream/music/track-1?download=1",
  duration_seconds: 3600,
  progress: { position_seconds: 900, duration_seconds: 3600 },
  description: longDescription,
};

async function mockDetailApis(page: Page): Promise<void> {
  const libraries = [
    { id: "books", name: "Books", kind: "books", count: 1 },
    { id: "films", name: "Films", kind: "movies", count: 1 },
    { id: "tv", name: "TV", kind: "tv", count: 1 },
    { id: "music", name: "Music", kind: "music", count: 1 },
  ];
  await page.route("**/api/libraries", (route) => route.fulfill({ json: libraries }));
  await page.route("**/api/modules", (route) => route.fulfill({ json: [] }));
  await page.route("**/api/version", (route) =>
    route.fulfill({ json: { product: "Mochil", version: "0.0.0", commit: "e2e", go: "1", started: "2026-01-01T00:00:00Z" } }),
  );
  await page.route("**/api/books/books/book-0", (route) => route.fulfill({ json: book }));
  await page.route("**/api/video-shows**", (route) => route.fulfill({ json: [show], headers: { "X-Total-Count": "1" } }));
  await page.route("**/api/videos**", (route) => {
    const url = new URL(route.request().url());
    if (url.searchParams.get("library") === "films") {
      return route.fulfill({ json: [movie], headers: { "X-Total-Count": "1" } });
    }
    return route.fulfill({ json: episodes, headers: { "X-Total-Count": String(episodes.length) } });
  });
  await page.route("**/api/audio**", (route) => route.fulfill({ json: [track], headers: { "X-Total-Count": "1" } }));
}

async function expectNoSidewaysScroll(page: Page, selector: string): Promise<void> {
  await expect(page.locator(selector)).toBeVisible();
  await page.waitForTimeout(150);
  const overflow = await page.evaluate(() => {
    const main = document.querySelector("main");
    return {
      document: document.documentElement.scrollWidth - window.innerWidth,
      main: main === null ? 0 : main.scrollWidth - main.clientWidth,
    };
  });
  expect(overflow.document).toBeLessThanOrEqual(1);
  expect(overflow.main).toBeLessThanOrEqual(1);
}

async function expectBackClearOfPoster(page: Page): Promise<void> {
  const back = page.locator("[data-detail-header]").getByRole("button", { name: "Back" });
  const poster = page.locator("[data-detail-poster]");
  await expect(back).toBeVisible();
  await expect(poster).toBeVisible();
  const boxes = await Promise.all([back.boundingBox(), poster.boundingBox()]);
  const backBox = boxes[0];
  const posterBox = boxes[1];
  if (backBox === null || posterBox === null) throw new Error("missing back or poster box");
  const intersects =
    backBox.x < posterBox.x + posterBox.width &&
    backBox.x + backBox.width > posterBox.x &&
    backBox.y < posterBox.y + posterBox.height &&
    backBox.y + backBox.height > posterBox.y;
  expect(intersects).toBe(false);
}

test.describe("detail pages at 390px", () => {
  test.beforeEach(async ({ page }) => {
    await mockDetailApis(page);
  });

  test("movie detail does not scroll sideways", async ({ page }) => {
    await page.goto("/library/video/films/movie-1");
    await expectNoSidewaysScroll(page, "[data-detail-header]");
    await expectBackClearOfPoster(page);
  });

  test("show detail does not scroll sideways", async ({ page }) => {
    await page.goto("/library/show/tv/series-1");
    await expectNoSidewaysScroll(page, "[data-detail-header]");
    await expect(page.getByText("Second", { exact: true })).toBeVisible();
    await expectBackClearOfPoster(page);
  });

  test("book detail does not scroll sideways", async ({ page }) => {
    await page.goto("/library/book/books/book-0");
    await expectNoSidewaysScroll(page, "[data-detail-header]");
    await expectBackClearOfPoster(page);
  });

  test("audio detail does not scroll sideways", async ({ page }) => {
    await page.goto("/library/audio/music/track-1");
    await expectNoSidewaysScroll(page, "[data-detail-header]");
    await expectBackClearOfPoster(page);
  });
});
