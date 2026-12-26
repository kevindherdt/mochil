// e2e/video-player.spec.ts — a menu drawn inside the player's fading chrome must stay on screen while it is open,
// in every engine (the bug was measured in Chromium and touch WebKit). The APIs are local fixtures and the HLS
// client is a tiny fake script so no stream or media decoder is involved: playback state is simulated on the
// media element, enough for the controls' own idle timer to run as it does during real playback.
import { expect, test, type Page } from "@playwright/test";

const movie = {
  id: "movie-1",
  title: "A Film With Subtitles",
  revision: "rev-movie",
  duration_seconds: 6000,
  hls_url: "/api/video-hls/films/movie-1/1/index.m3u8",
  audio_streams: [{ index: 1, language: "eng", default: true }],
  subtitle_streams: [
    { index: 3, title: "English", text: true },
    { index: 4, title: "Spanish", text: true },
  ],
  progress: { position_seconds: 1200, duration_seconds: 6000 },
};

const fakeHlsScript = `window.Hls = class FakeHls {
  static isSupported() { return true; }
  static Events = {
    MEDIA_ATTACHED: "mediaAttached",
    MANIFEST_PARSED: "manifestParsed",
    FRAG_LOADED: "fragLoaded",
    ERROR: "error",
  };
  constructor() { this.handlers = {}; this.attached = false; }
  attachMedia() { this.attached = true; }
  loadSource(url) {
    this.url = url;
    setTimeout(() => this.emit("manifestParsed"), 0);
  }
  on(event, listener) {
    (this.handlers[event] = this.handlers[event] || []).push(listener);
    if (event === "mediaAttached" && this.attached) listener(event, {});
  }
  emit(event, data) {
    for (const listener of this.handlers[event] || []) listener(event, data || {});
  }
  destroy() {}
};`;

async function mockPlayer(page: Page): Promise<void> {
  await page.addInitScript(() => {
    Object.defineProperty(HTMLMediaElement.prototype, "paused", {
      configurable: true,
      get(this: HTMLMediaElement & { __fakePaused?: boolean }) {
        return this.__fakePaused !== false;
      },
    });
    Object.defineProperty(HTMLMediaElement.prototype, "currentTime", {
      configurable: true,
      get(this: HTMLMediaElement & { __fakeTime?: number }) {
        return this.__fakeTime ?? 0;
      },
      set(this: HTMLMediaElement & { __fakeTime?: number }, value: number) {
        this.__fakeTime = Number(value) || 0;
      },
    });
    HTMLMediaElement.prototype.play = function play(this: HTMLMediaElement & { __fakePaused?: boolean }) {
      this.__fakePaused = false;
      this.dispatchEvent(new Event("play"));
      this.dispatchEvent(new Event("playing"));
      return Promise.resolve();
    };
    HTMLMediaElement.prototype.pause = function pause(this: HTMLMediaElement & { __fakePaused?: boolean }) {
      if (this.__fakePaused === false) {
        this.__fakePaused = true;
        this.dispatchEvent(new Event("pause"));
      }
    };
  });
  await page.route("**/api/libraries", (route) =>
    route.fulfill({ json: [{ id: "films", name: "Films", kind: "movies", count: 1 }] }),
  );
  await page.route("**/api/modules", (route) => route.fulfill({ json: [] }));
  await page.route("**/api/version", (route) =>
    route.fulfill({ json: { product: "Mochil", version: "0.0.0", commit: "e2e", go: "1", started: "2026-01-01T00:00:00Z" } }),
  );
  await page.route("**/api/videos**", (route) =>
    route.fulfill({ json: [movie], headers: { "X-Total-Count": "1" } }),
  );
  await page.route("**/api/video-progress/**", (route) =>
    route.fulfill({ json: { position_seconds: 1200, duration_seconds: 6000, revision: 0 } }),
  );
  await page.route("**/api/video-subtitles/**", (route) =>
    route.fulfill({
      status: 200,
      contentType: "text/vtt",
      body: "WEBVTT\n\n00:00:00.000 --> 00:00:05.000\nHello\n",
    }),
  );
  await page.route("**/assets/vendor/hls.js/**", (route) =>
    route.fulfill({ status: 200, contentType: "application/javascript", body: fakeHlsScript }),
  );
}

/** True when the panel or an ancestor faded it to nothing or made it untappable (the reported opacity 0 bug). */
function visuallyHidden(locator: ReturnType<Page["getByRole"]>): Promise<boolean> {
  return locator.evaluate((element) => {
    let node: Element | null = element;
    while (node !== null) {
      const style = getComputedStyle(node);
      if (style.opacity === "0" || style.pointerEvents === "none" || style.visibility === "hidden") return true;
      node = node.parentElement;
    }
    return false;
  });
}

test.describe("video player chrome", () => {
  test("an open subtitle menu stays visible and usable after five seconds of playback", async ({ page }) => {
    await mockPlayer(page);
    await page.goto("/play/films/movie-1");
    await expect(page.getByRole("button", { name: "Pause" })).toBeVisible();

    await page.getByRole("button", { name: "Subtitles" }).click();
    const menu = page.getByRole("menu");
    await expect(menu).toBeVisible();

    await page.waitForTimeout(5000);
    expect(await visuallyHidden(menu)).toBe(false);
    await page.getByRole("menuitemradio", { name: "English" }).click();

    await expect(page.getByRole("menu")).toHaveCount(0);
    // The router encodes a string search value as JSON (`subtitle="3"`), so accept either spelling.
    await expect(page).toHaveURL(/[?&]subtitle=(?:3|%223%22)(?:&|$)/);
  });
});
