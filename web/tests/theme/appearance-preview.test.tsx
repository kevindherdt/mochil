// The appearance previews are drawn from design/tokens.json's own colours, and each theme tile is a real pressed
// button with its label as the accessible name. The test reads the source tokens so a palette tweak cannot leave
// the previews painting last week's colours.
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { AppearanceScreen } from "../../src/features/theme/screens/AppearanceScreen";
import { ThemeProvider } from "../../src/features/theme/ThemeContext";
import { previewColors } from "../../src/ui/previewColors";
import { canonicalThemes, themeModes, type CanonicalTheme, type ThemeMode } from "../../src/lib/tokenMeta";

interface RawThemeMode {
  bg: string;
  nav: string;
  raised: string;
  accent: string;
}
interface RawTokens {
  themes: Record<CanonicalTheme, Partial<Record<ThemeMode, RawThemeMode>>>;
}
const tokens = JSON.parse(readFileSync(resolve(process.cwd(), "../design/tokens.json"), "utf8")) as RawTokens;

beforeEach(() => {
  window.localStorage.clear();
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("theme preview colours", () => {
  it("match every palette and mode in design/tokens.json", () => {
    for (const theme of canonicalThemes) {
      for (const mode of themeModes[theme]) {
        const source = tokens.themes[theme][mode];
        expect(source, `${theme}/${mode} exists in tokens.json`).toBeDefined();
        expect(previewColors(theme, mode), `${theme}/${mode}`).toEqual({
          page: source?.bg,
          // E-ink has no explicit nav colour in tokens.json; the generated stylesheet's color-mix resolves to its page.
          nav: source?.nav ?? source?.bg,
          artwork: source?.raised,
          accent: source?.accent,
        });
      }
    }
  });

  it("resolves a single-mode flavour to the only mode it defines", () => {
    expect(previewColors("latte", "dark").page).toBe(tokens.themes.latte.light?.bg);
    expect(previewColors("mocha", "light").page).toBe(tokens.themes.mocha.dark?.bg);
  });
});

describe("AppearanceScreen", () => {
  it("shows a preview button per theme and selects one with aria-pressed", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response(JSON.stringify({ palette: "dusk", mode: "dark", account: "" }), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      })),
    );
    render(
      <ThemeProvider>
        <AppearanceScreen />
      </ThemeProvider>,
    );

    expect(screen.getByRole("heading", { level: 1, name: "Appearance" })).toBeTruthy();
    const dusk = await screen.findByRole("button", { name: "Dusk" });
    await waitFor(() => expect(dusk.getAttribute("aria-pressed")).toBe("true"));
    expect(screen.getByRole("button", { name: "Latte" }).getAttribute("aria-pressed")).toBe("false");

    fireEvent.click(screen.getByRole("button", { name: "Latte" }));
    await waitFor(() => expect(screen.getByRole("button", { name: "Latte" }).getAttribute("aria-pressed")).toBe("true"));
    expect(screen.getByRole("tab", { name: "Light" }).getAttribute("aria-selected")).toBe("true");
    expect(screen.queryByRole("tab", { name: "Dark" })).toBeNull();
    expect(screen.getByText(/is a light-only flavour/)).toBeTruthy();
  });
});
