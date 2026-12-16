import { afterEach, describe, expect, it } from "vitest";
import { loadHls } from "../../src/lib/hls";

const HLS_SCRIPTS = 'script[src*="hls.light.min.js"]';

afterEach(() => {
  delete (window as { Hls?: unknown }).Hls;
  document.head.querySelectorAll(HLS_SCRIPTS).forEach((script) => script.remove());
});

describe("loadHls", () => {
  it("removes a failed script before the next attempt so tags do not accumulate", async () => {
    for (let attempt = 0; attempt < 2; attempt += 1) {
      const loading = loadHls();
      const scripts = document.head.querySelectorAll(HLS_SCRIPTS);
      expect(scripts).toHaveLength(1);
      scripts[0]!.dispatchEvent(new Event("error"));
      await expect(loading).rejects.toThrow("The HLS client could not be loaded.");
      expect(document.head.querySelectorAll(HLS_SCRIPTS)).toHaveLength(0);
      await Promise.resolve();
    }
  });
});
