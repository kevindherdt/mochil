// previewColors — the four token colours each appearance preview draws (page, navigation, artwork, accent).
//
// The generated tokenMeta.ts only carries theme ids, labels, modes and page backgrounds. Rendering a preview for
// every theme on one screen needs the other three colours for each palette/mode, and the web project cannot
// import design/tokens.json across its Vite root. These small tuples mirror design/tokens.json's themes[].nav /
// raised / accent fields; tests/theme/appearance-preview.test.tsx reads tokens.json and fails the moment any
// value drifts, so tokens.json stays the one source.
import {
  themeBackground,
  themeBackgroundLight,
  type CanonicalTheme,
  type ThemeMode,
} from "../lib/tokenMeta";
import { resolveMode } from "../lib/useTheme";

type PreviewTriple = readonly [nav: string, artwork: string, accent: string];

export interface ThemePreviewColors {
  page: string;
  nav: string;
  artwork: string;
  accent: string;
}

const NAV_ARTWORK_ACCENT: Record<CanonicalTheme, Partial<Record<ThemeMode, PreviewTriple>>> = {
  mochil: {
    dark: ["#331107", "#5b3427", "#ff9a5c"],
    light: ["#faeacf", "#f7e6ca", "#b8420a"],
  },
  kiln: {
    dark: ["#022729", "#034f53", "#3fe0c8"],
    light: ["#d8f2f1", "#d4efee", "#0a7278"],
  },
  "magenta-cream": {
    dark: ["#3e011b", "#6c233d", "#ff6fa3"],
    light: ["#ffe4e7", "#fee0e3", "#c81a5e"],
  },
  dusk: {
    dark: ["#2d0e3d", "#533167", "#ffb385"],
    light: ["#f2e6fd", "#efe3fb", "#a82f58"],
  },
  mocha: {
    dark: ["#191c32", "#3b3f59", "#cba6f7"],
  },
  latte: {
    light: ["#e7ecf6", "#e3e9f4", "#8839ef"],
  },
  eink: {
    dark: ["#000000", "#171717", "#ffffff"],
    light: ["#ffffff", "#eeeeee", "#111111"],
  },
};

/** The preview colours a theme actually shows when picked in `mode` (a single-mode flavour resolves first). */
export function previewColors(palette: CanonicalTheme, mode: ThemeMode): ThemePreviewColors {
  const resolved = resolveMode(palette, mode);
  const triple = NAV_ARTWORK_ACCENT[palette][resolved];
  if (triple === undefined) {
    return {
      page: resolved === "light" ? themeBackgroundLight[palette] : themeBackground[palette],
      nav: "var(--color-nav)",
      artwork: "var(--color-raised)",
      accent: "var(--color-accent)",
    };
  }
  return {
    page: resolved === "light" ? themeBackgroundLight[palette] : themeBackground[palette],
    nav: triple[0],
    artwork: triple[1],
    accent: triple[2],
  };
}
