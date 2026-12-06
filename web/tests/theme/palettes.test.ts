// The theme rule that keeps a single-mode flavour honest, and the Dusk palette the user asked for.
//
// Both are pure data/vocabulary checks rather than render tests: the failure they guard against is a value being
// added to tokens.json and left out of a hand-kept list somewhere else, which no screenshot would catch.
import { describe, expect, it } from "vitest";
import { resolveMode } from "../../src/lib/useTheme";
import { canonicalThemes, themeLabels, themeModes, defaultTheme } from "../../src/lib/tokenMeta";

describe("resolveMode", () => {
  it("keeps the requested mode when the flavour has it", () => {
    expect(resolveMode("dusk", "light")).toBe("light");
    expect(resolveMode("dusk", "dark")).toBe("dark");
  });

  it("falls back to a mode the flavour actually defines instead of rendering one it lacks", () => {
    // Catppuccin Latte ships light only, Mocha dark only. Asking for the other must not leave the page rendering
    // a palette that has no colours for it.
    expect(themeModes["catppuccin-latte"]).toEqual(["light"]);
    expect(resolveMode("catppuccin-latte", "dark")).toBe("light");
    expect(resolveMode("catppuccin-mocha", "light")).toBe("dark");
  });
});

describe("palette vocabulary", () => {
  it("gives every canonical theme a label and a mode list", () => {
    for (const theme of canonicalThemes) {
      expect(themeLabels[theme], `label for ${theme}`).toBeTruthy();
      expect(themeModes[theme]?.length, `modes for ${theme}`).toBeGreaterThan(0);
    }
  });

  it("ships Dusk, the palette derived from the user's picture", () => {
    expect(canonicalThemes).toContain("dusk");
    expect(themeLabels.dusk).toBe("Dusk");
    expect(themeModes.dusk).toEqual(["dark", "light"]);
  });

  it("opens in a theme that exists", () => {
    expect(canonicalThemes).toContain(defaultTheme);
  });
});
