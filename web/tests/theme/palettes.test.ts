// The theme rule that keeps a single-mode flavour honest, and the Dusk palette the user asked for.
//
// Both are pure data/vocabulary checks rather than render tests: the failure they guard against is a value being
// added to tokens.json and left out of a hand-kept list somewhere else, which no screenshot would catch.
import { describe, expect, it } from "vitest";
import { resolveMode } from "../../src/lib/useTheme";
import { canonicalThemes, themeLabels, themeModes, defaultTheme, paletteAliases } from "../../src/lib/tokenMeta";
import { resolvePalette } from "../../src/features/theme/resolvePalette";

describe("resolveMode", () => {
  it("keeps the requested mode when the flavour has it", () => {
    expect(resolveMode("dusk", "light")).toBe("light");
    expect(resolveMode("dusk", "dark")).toBe("dark");
  });

  it("falls back to a mode the flavour actually defines instead of rendering one it lacks", () => {
    // Latte ships light only, Mocha dark only. Asking for the other must not leave the page rendering a palette
    // that has no colours for it.
    expect(themeModes.latte).toEqual(["light"]);
    expect(resolveMode("latte", "dark")).toBe("light");
    expect(resolveMode("mocha", "light")).toBe("dark");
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

  it("keeps Catppuccin to two plainly named flavours", () => {
    // The four-flavour family read as clutter in the switcher; Mocha and Latte are the two worth keeping, and the
    // "Catppuccin" prefix only made them longer than every other name in the list.
    expect(canonicalThemes.filter((t) => t.includes("catppuccin"))).toEqual([]);
    expect(themeLabels.mocha).toBe("Mocha");
    expect(themeLabels.latte).toBe("Latte");
  });

  it("resolves a palette saved before a rename to the theme that replaced it", () => {
    // Without this, a stored "catppuccin-mocha" becomes an unrecognised [data-palette], every var() falls back and
    // the app renders colourless — a silent, total failure rather than a wrong theme.
    expect(resolvePalette("catppuccin-mocha")).toBe("mocha");
    expect(resolvePalette("catppuccin-latte")).toBe("latte");
    expect(resolvePalette("mocha")).toBe("mocha");
    expect(resolvePalette(undefined)).toBeUndefined();
    expect(resolvePalette("not-a-theme")).toBeUndefined();
    for (const [from, to] of Object.entries(paletteAliases)) {
      expect(canonicalThemes, `${from} resolves to a shipped theme`).toContain(to);
    }
  });

  it("never aliases a theme that still ships", () => {
    // legacyPaletteMap carries "dusk": "kiln" from the days when Dusk was a legacy name. Dusk became a first-class
    // palette, and leaving the alias live would silently repaint a Dusk pick as kiln.
    for (const theme of canonicalThemes) {
      expect(paletteAliases[theme], `${theme} must not be aliased`).toBeUndefined();
    }
  });
});
