// themeColor.ts — keeps the browser's <meta name="theme-color"> in step with the active palette and mode. The
// background maps are generated from design/tokens.json into tokenMeta.ts (mirrored by the Go server's
// appconfig.ThemeBackground / ThemeBackgroundLight), so the status bar never hand-copies a hex from a palette.
import { themeBackground, themeBackgroundLight, type CanonicalTheme, type ThemeMode } from "./tokenMeta";

export function themeColor(palette: CanonicalTheme, mode: ThemeMode): string {
  const dark = themeBackground[palette];
  const light = themeBackgroundLight[palette];
  return mode === "light" ? light : dark;
}

export function applyThemeColor(palette: CanonicalTheme, mode: ThemeMode): void {
  const tag = document.querySelector('meta[name="theme-color"]');
  if (tag) tag.setAttribute("content", themeColor(palette, mode));
}
