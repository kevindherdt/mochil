#!/usr/bin/env node
// Checks every theme in design/tokens.json against WCAG 2.1 AA contrast minimums (plan docs/rewrite-plan.md §4.1,
// law L6: "themes are tokens only; contrast is checked"). A theme is free to pick any colours it likes, but it must
// clear these ratios, so a new or retuned theme can't quietly ship text nobody can read.
//
// Thresholds used (WCAG 2.1 §1.4.3 / §1.4.11):
//   4.5:1  — normal text pairs: text/bg, text/surface, mutedText/bg, mutedText/surface, accentInk/accent (a button's
//            label), error/bg (error text is still text, read at body size).
//   3.0:1  — non-text UI components and graphical objects: accent/bg (borders, icons, focus rings, the accent used
//            as a stroke rather than as a text colour).
//
// No dependencies beyond Node's stdlib, matching scripts/gen-tokens.mjs.

import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import path from "node:path";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const tokens = JSON.parse(readFileSync(path.join(root, "design/tokens.json"), "utf8"));

function hexToRgb(hex) {
  const value = hex.replace("#", "");
  return [value.slice(0, 2), value.slice(2, 4), value.slice(4, 6)].map((pair) => parseInt(pair, 16));
}

function channelLuminance(channel) {
  const c = channel / 255;
  return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
}

function relativeLuminance(color) {
  const rgb = typeof color === "string" ? hexToRgb(color) : color;
  const [r, g, b] = rgb.map(channelLuminance);
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

function contrastRatio(colorA, colorB) {
  const [lighter, darker] = [relativeLuminance(colorA), relativeLuminance(colorB)].sort((a, b) => b - a);
  return (lighter + 0.05) / (darker + 0.05);
}

// CSS `color-mix(in srgb, a, b p%)` — linear interpolation of the sRGB channels, rounded to 8-bit like the browser.
function mixSrgb(a, b, amountOfA) {
  const ca = hexToRgb(a);
  const cb = hexToRgb(b);
  return ca.map((channel, index) => Math.round(channel * amountOfA + cb[index] * (1 - amountOfA)));
}

// An opaque foreground painted at `alpha` over an opaque backing colour — compositing a translucent surface over
// the content that may sit behind it.
function over(foreground, alpha, backing) {
  const cf = hexToRgb(foreground);
  const cb = hexToRgb(backing);
  return cf.map((channel, index) => Math.round(channel * alpha + cb[index] * (1 - alpha)));
}

// Each check: a human label, which two roles to compare, and the WCAG minimum that pair must clear.
const CHECKS = [
  { label: "text on bg (body text)", a: "text", b: "bg", min: 4.5 },
  { label: "text on surface (body text)", a: "text", b: "surface", min: 4.5 },
  { label: "muted on bg (secondary text)", a: "muted", b: "bg", min: 4.5 },
  { label: "muted on surface (secondary text)", a: "muted", b: "surface", min: 4.5 },
  { label: "accentInk on accent (button label)", a: "accentInk", b: "accent", min: 4.5 },
  { label: "error on bg (error text)", a: "error", b: "bg", min: 4.5 },
  { label: "success on bg (success icon / badge fill)", a: "success", b: "bg", min: 3.0 },
  // Muted text is not only drawn on `surface`. The composer (Composer.module.css `.row`) puts `--color-muted` on
  // `--color-raised`, and that pair was 3.61–4.12:1 in seven of eight themes — under the 4.5:1 minimum for body text,
  // in the house palettes as well as Catppuccin. Checking `muted/surface` alone missed it because `raised` is the
  // lightest (dark themes) or darkest (light themes) of the three fills.
  { label: "muted on raised (composer placeholder)", a: "muted", b: "raised", min: 4.5 },
  { label: "accent on bg (focus ring / icon stroke)", a: "accent", b: "bg", min: 3.0 },
  // A card is separated from the page by its border, and that border sits against `bg`, not against the card's own
  // fill — so `line/bg` is the pair that decides whether the card edge is visible at all. This was missing while
  // every light theme sat at ~2.15:1 here: the cards were only 1.06–1.11:1 from the page in fill, the border was the
  // whole boundary, and it was under the 3:1 non-text minimum. `line/surface` (checked implicitly by the other
  // rules) is not a substitute: it measures a boundary the user never sees an edge of.
  { label: "line on bg (card / input boundary against the page)", a: "line", b: "bg", min: 3.0 },
  // Navigation surfaces: muted is the inactive nav label and section heading on the sidebar/dock; accent is the
  // active item and its indicator bar.
  { label: "muted on nav (secondary navigation text)", a: "muted", b: "nav", min: 4.5 },
  { label: "accent on nav (active nav item / indicator)", a: "accent", b: "nav", min: 3.0 },
];

let failures = [];
let checked = 0;
let modeCount = 0;

for (const themeId of tokens.canonicalThemes) {
  const theme = tokens.themes[themeId];
  // Iterate the modes the palette actually defines. A theme that only ships one mode (Catppuccin's flavours are one
  // light and three dark) is checked on that mode alone — checking a mode that does not exist would crash on
  // `undefined`, and skipping the theme entirely would let it ship unchecked.
  const modes = theme.modes ?? ["dark", "light"];
  for (const mode of modes) {
    modeCount += 1;
    const colors = { ...theme[mode] };
    // A theme with no explicit `nav` role gets the generator's derived fallback (a bg/surface mix). E-ink is the
    // only such palette today, and its bg and surface are identical, so bg is that fallback exactly.
    if (!colors.nav) colors.nav = colors.bg;
    for (const check of CHECKS) {
      checked += 1;
      const ratio = contrastRatio(colors[check.a], colors[check.b]);
      if (ratio < check.min) {
        failures.push(
          `${theme.label} (${themeId}) ${mode}: ${check.label} is ${ratio.toFixed(2)}:1, needs ${check.min}:1 ` +
          `(${check.a}=${colors[check.a]} vs ${check.b}=${colors[check.b]})`
        );
      }
    }
    // The phone dock labels are a 65% text / 35% muted mix painted on the nav surface at 90% opacity. Since that
    // surface is translucent, check the worst cases behind it: pure white (a bright page) and pure black (video).
    const dockLabel = mixSrgb(colors.text, colors.muted, 0.65);
    for (const [backingName, backing] of [["pure white", "#ffffff"], ["pure black", "#000000"]]) {
      checked += 1;
      const ratio = contrastRatio(dockLabel, over(colors.nav, 0.9, backing));
      if (ratio < 4.5) {
        failures.push(
          `${theme.label} (${themeId}) ${mode}: dock label mix (65% text, 35% muted) on nav at 90% opacity over ` +
          `${backingName} is ${ratio.toFixed(2)}:1, needs 4.5:1 ` +
          `(text=${colors.text}, muted=${colors.muted}, nav=${colors.nav})`
        );
      }
    }
  }
}

console.log(
  `Checked ${checked} contrast pairs across ${tokens.canonicalThemes.length} themes ` +
  `(${modeCount} theme/mode combinations — single-mode flavours count once).`
);
if (failures.length > 0) {
  console.error(`\n${failures.length} contrast failure(s):\n`);
  failures.forEach((f) => console.error(`  FAIL ${f}`));
  process.exit(1);
}
console.log("All pairs clear WCAG 2.1 AA.");
