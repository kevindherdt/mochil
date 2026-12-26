// The full-screen player is the bare shell, which (unlike the docked shell) does not inset itself for the iPhone
// home indicator or notch: the controls drawn over the picture take the safe-area insets themselves. The picture
// stays full bleed.
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";

const css = readFileSync(join(process.cwd(), "src/ui/VideoPlayerSurface.module.css"), "utf8");

function block(selector: string): string {
  const escaped = selector.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  return new RegExp(`${escaped}\\s*\\{([^}]*)\\}`).exec(css)?.[1] ?? "";
}

describe("VideoPlayerSurface safe areas", () => {
  it("pads the top controls by the top, left and right safe-area insets", () => {
    const topBar = block(".topBar");
    expect(topBar).toContain("env(safe-area-inset-top");
    expect(topBar).toContain("env(safe-area-inset-left");
    expect(topBar).toContain("env(safe-area-inset-right");
  });

  it("pads the bottom controls by the bottom, left and right safe-area insets", () => {
    const bottomBar = block(".bottomBar");
    expect(bottomBar).toContain("env(safe-area-inset-bottom");
    expect(bottomBar).toContain("env(safe-area-inset-left");
    expect(bottomBar).toContain("env(safe-area-inset-right");
  });

  it("does not pad the picture or the player box itself", () => {
    expect(block(".player")).not.toMatch(/\bpadding/);
    expect(block(".video")).not.toMatch(/\bpadding/);
  });
});
