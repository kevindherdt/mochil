#!/usr/bin/env node
// Generates every derived artefact from design/tokens.json: the ONE source for colour, type, space, radius, shadow
// and chrome sizing (plan docs/rewrite-plan.md §4.1). Never hand-edit the files this writes — edit tokens.json and
// run `node scripts/gen-tokens.mjs`. `--check` regenerates into memory and fails if any output file would change,
// which is the CI gate that keeps the generated files from drifting out of sync with the source (plan §9, "tokens
// diff").
//
// What this writes:
//   internal/web/static/design-tokens.css        the scale (radius/type/space/shadow/motion) — legacy UI reads it
//   android/.../ui/theme/GeneratedDimens.kt       space / radius / font size / chrome as Dp and Sp
//   android/.../ui/theme/GeneratedTokens.kt       colour ints per theme × mode, for Compose to read instead of
//                                                 hand-mirroring hex (this is what fixes the Tide colour drift)
//   docs/design-tokens.md                         a human-readable summary of the current values
//   internal/web/static/manifest.webmanifest      the installed home-screen manifest, with the default ground colour
//
// No dependencies beyond Node's stdlib on purpose: this must run in CI and in a plain `node` invocation alike.

import { readFileSync, writeFileSync, existsSync } from "node:fs";
import { execFileSync } from "node:child_process";
import { fileURLToPath } from "node:url";
import path from "node:path";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const tokensPath = path.join(root, "design/tokens.json");
const tokens = JSON.parse(readFileSync(tokensPath, "utf8"));

const CHECK = process.argv.includes("--check");

// ---------------------------------------------------------------------------------------------------------------
// internal/web/static/design-tokens.css — the scale only. Colours stay in the theme and palette blocks of app.css
// (theme-tokens.css was retired with the legacy shell; its surviving palette blocks moved into app.css).
// until Phase 1 builds the full theme generator for the new app; regenerating the scale now is low-risk and proves
// the pipeline end to end before touching the more complex palette selectors.
// ---------------------------------------------------------------------------------------------------------------
// Every palette's colour roles as `:root[data-palette="<id>"]` custom properties. Shared by both generated
// stylesheets: the new app and the server-rendered pages (login, setup, pairing, 404, reader) all read `--color-*`,
// so emitting from here means a palette is defined once and the two surfaces cannot drift. Derived surfaces are
// computed from each palette's own roles rather than hand-picked greys, so a new palette needs no extra colours.
const kebabRole = (k) => k.replace(/[A-Z]/g, (ch) => "-" + ch.toLowerCase());
const MIX_LIFT = "8%", MIX_UNDER = "14%";

function derivedVars(theme, mode) {
  const c = theme[mode];
  const vars = [];
  if (c.surface) vars.push(`--color-surface-lift:color-mix(in oklab, ${c.surface}, #fff ${MIX_LIFT})`);
  if (c.bg) vars.push(`--color-underlay:color-mix(in oklab, ${c.bg}, #000 ${MIX_UNDER})`);
  // Hover borders warm toward the accent rather than just brightening, so a hovered card reads as "selected by
  // the same mint that marks the active nav item" instead of as a generic grey outline.
  if (c.line && c.accent) vars.push(`--color-line-strong:color-mix(in oklab, ${c.line}, ${c.accent} 45%)`);
  // Two web-only roles (never exported to Android): a quiet decorative divider — a faint mix of text into the
  // ground, for section rules where the strong `line` token would read as a control edge — and the navigation
  // surface the sidebar and dock sit on. A theme may give `nav` explicitly (the approved palettes do, so the hue is
  // chosen rather than blended); the derived mix stays as the fallback for palettes that do not define one.
  if (c.bg && c.text) vars.push(`--color-divider:color-mix(in oklab, ${c.bg}, ${c.text} 12%)`);
  if (c.nav) vars.push(`--color-nav:${c.nav}`);
  else if (c.bg && c.surface) vars.push(`--color-nav:color-mix(in oklab, ${c.bg}, ${c.surface} 55%)`);
  return vars.join(";");
}

// A palette declares which modes it actually defines (`modes`, from tokens.json). Catppuccin is one light and three
// dark flavours, so "every theme has a dark and a light" is no longer true and must not be assumed: a single-mode
// theme emits its one block for *both* [data-theme] states, so a stale attribute can never leave the page with no
// colour vars at all (the failure mode would be an entirely unstyled app, not a wrong-looking one).
function paletteBlocksCSS() {
  return tokens.canonicalThemes.map((id) => {
    const theme = tokens.themes[id];
    const modes = theme.modes ?? ["dark", "light"];
    const colorVars = (mode) => roleOrder.map((role) => `--color-${kebabRole(role)}:${theme[mode][role]}`).join(";");
    const block = (mode) => `${colorVars(mode)};${derivedVars(theme, mode)}`;
    // Dark is the default mode for a palette (matches the legacy default); [data-theme=light] overrides it.
    const darkMode = modes.includes("dark") ? "dark" : modes[0];
    const lightMode = modes.includes("light") ? "light" : modes[0];
    // color-scheme tells the browser which set of native controls to draw (scrollbars, form widgets, caret, the
    // autofill wash, and in Safari the overscroll gutters). Left to the OS it followed the SYSTEM setting, so a
    // reader on a light desktop got white scrollbars and white select popups on a dusk ground. It has to be one of
    // the modes the palette actually paints: Latte has no dark block, so claiming dark there would hand the browser
    // a light page and dark widgets.
    const scheme = (mode) => (mode === "light" ? "light" : "dark");
    return `:root[data-palette="${id}"]{color-scheme:${scheme(darkMode)};${block(darkMode)}}\n:root[data-palette="${id}"][data-theme="light"]{color-scheme:${scheme(lightMode)};${block(lightMode)}}`;
  }).join("\n");
}

function designTokensCSS() {
  const r = tokens.radius, f = tokens.fontSize, s = tokens.space, m = tokens.motion, e = tokens.elevation;
  const radius = Object.entries(r).map(([k, v]) => `--r-${k}:${v === 999 ? "999px" : v + "px"}`).join(";");
  const fontSize = Object.entries(f).map(([k, v]) => `--fs-${k}:${v}px`).join(";");
  const space = Object.entries(s).map(([k, v]) => `--sp-${k}:${v}px`).join(";");
  const shadows = Object.entries(e.steps)
    .map(([step, alpha]) => `  --shadow-${step}:0 ${{ "1": "2px 8px", "2": "9px 22px", "3": "14px 36px", "4": "20px 60px" }[step]} rgb(var(--elev-rgb)/calc(${alpha}*var(--elev-a)));`)
    .join("\n");
  return `/* GENERATED by scripts/gen-tokens.mjs from design/tokens.json. Do not hand-edit — edit tokens.json instead.
   One scale for radius, type, spacing, elevation and motion. Styles use these instead of one-off numbers, so a
   change here reaches every screen. Colours are the palette blocks below, so a server-rendered page\n   (login, setup, pairing) wears a theme by carrying data-palette on <html> — no app.css needed. */
:root{
  ${radius};
  ${fontSize};
  ${space};
  --ease:${m.ease};--dur-fast:${m.durationFast};--dur:${m.duration};
  --elev-rgb:${e.dark.rgb};--elev-a:${e.dark.alpha};
${shadows}
}
:root[data-theme=light]{--elev-rgb:${e.light.rgb};--elev-a:${e.light.alpha}}
${paletteBlocksCSS()}
:root[data-palette=eink]{--shadow-1:none;--shadow-2:none;--shadow-3:none;--shadow-4:none}
@media (prefers-reduced-motion:reduce){:root{--dur-fast:0s;--dur:0s}}
`;
}

// ---------------------------------------------------------------------------------------------------------------
// web/src/styles/tokens.css — the full set for the new app: scale + chrome sizes + every theme's colours as CSS
// custom properties, selected by `[data-palette]`/`[data-theme]` attributes on the root element (same attribute
// names the legacy app already uses, so the theme switcher doesn't need new plumbing). Unlike the legacy
// `design-tokens.css` (scale only, colours stay hand-written in `app.css`), this file is the single
// source end to end — Phase 1 has no legacy palette CSS to keep in sync with.
// ---------------------------------------------------------------------------------------------------------------
function webTokensCSS() {
  const r = tokens.radius, f = tokens.fontSize, s = tokens.space, m = tokens.motion, c = tokens.chrome, e = tokens.elevation;
  const radius = Object.entries(r).map(([k, v]) => `--radius-${k}:${v === 999 ? "999px" : v + "px"}`).join(";");
  const fontSize = Object.entries(f).map(([k, v]) => `--font-size-${k}:${v}px`).join(";");
  const space = Object.entries(s).map(([k, v]) => `--space-${k}:${v}px`).join(";");
  const kebab = (k) => k.replace(/[A-Z]/g, (ch) => "-" + ch.toLowerCase());
  const chrome = Object.entries(c)
    .filter(([k, v]) => k !== "note" && typeof v === "number")
    .map(([k, v]) => `--chrome-${kebab(k)}:${v}px`)
    .join(";");
  const shadowOffsets = { "1": "2px 8px", "2": "9px 22px", "3": "14px 36px", "4": "20px 60px" };
  const shadows = Object.entries(e.steps)
    .map(([step, alpha]) => `  --shadow-${step}:0 ${shadowOffsets[step]} rgb(var(--elev-rgb)/calc(${alpha}*var(--elev-a)));`)
    .join("\n");

  const paletteBlocks = paletteBlocksCSS();

  return `/* GENERATED by scripts/gen-tokens.mjs from design/tokens.json. Do not hand-edit — edit tokens.json instead.
   This is the ONE stylesheet with raw numbers or hex in the whole web/ app (plan docs/rewrite-plan.md §4.1, L3):
   every module elsewhere reads a var() from here. Palette selection mirrors the legacy app's own
   [data-palette]/[data-theme] attributes so the existing theme switcher UX needs no new plumbing. */
:root{
  ${radius};
  ${fontSize};
  ${space};
  ${chrome};
  --font-ui:${tokens.typeFamily.ui};--font-display:${tokens.typeFamily.display};
  --ease:${m.ease};--duration-fast:${m.durationFast};--duration:${m.duration};--duration-shimmer:${m.durationShimmer};
  --elev-rgb:${e.dark.rgb};--elev-a:${e.dark.alpha};
  --hover-scale:1.025;
${shadows}
}
:root[data-theme="light"]{--elev-rgb:${e.light.rgb};--elev-a:${e.light.alpha}}
${paletteBlocks}
/* E-ink stays flat: no shadow, no transitions and no hover scale. */
:root[data-palette="eink"]{--shadow-1:none;--shadow-2:none;--shadow-3:none;--shadow-4:none;--duration-fast:0s;--duration:0s;--duration-shimmer:0s;--hover-scale:1}
@media (prefers-reduced-motion:reduce){:root{--duration-fast:0s;--duration:0s;--duration-shimmer:0s;--hover-scale:1}}
`;
}

// ---------------------------------------------------------------------------------------------------------------
// android/.../ui/theme/GeneratedTokens.kt — one Kotlin object per theme, exposing a Color per mode per role. The
// existing Theme.kt calls these instead of literal hex, which is what stops phone/TV drifting from the web palette
// (the Tide colour drift found 21 Nov 2026: Compose Tide was #45DCD4/#334246, the web's is #38e0c6/#0b2b2c — two
// different colours under the same name, because nothing enforced they match).
// ---------------------------------------------------------------------------------------------------------------
const kotlinIdentifier = (id) => id.replace(/(^|-)([a-z])/g, (_, __, c) => c.toUpperCase());
// `warning` sits between error and success because that is what it is for: the middle of a scale — a match that is
// half right, a value that is not wrong but not settled. On e-ink it is the text colour like the other two, since a
// monochrome screen has no third hue to spend.
const roleOrder = ["bg", "surface", "raised", "line", "text", "muted", "accent", "accentInk", "wash", "error", "success", "warning", "accentVideo", "accentMusic", "accentPodcast", "accentComics"];

function generatedTokensKt() {
  const themeObjects = tokens.canonicalThemes.map((id) => {
    const name = kotlinIdentifier(id);
    const theme = tokens.themes[id];
    const modes = theme.modes ?? ["dark", "light"];
    const modeBlock = (mode) => {
      const colors = theme[mode];
      const lines = roleOrder.map((role) => `            override val ${role}: Long = 0xFF${colors[role].replace("#", "").toUpperCase()}`).join("\n");
      return `        object ${mode === "dark" ? "Dark" : "Light"} : Mode {\n${lines}\n        }`;
    };
    // Only emit the modes a flavour actually defines — Catppuccin gives one light and three dark, and inventing the
    // missing one would ship a colour scheme nobody designed. Theme.kt falls back to the mode that does exist.
    const blocks = modes.map(modeBlock).join("\n\n");
    return `    /** ${theme.label} — ${theme.description} */\n    object ${name} {\n${blocks}\n    }`;
  }).join("\n\n");

  const roleDecls = roleOrder.map((role) => `        val ${role}: Long`).join("\n");

  // The palette table: id, label and the modes each theme actually defines. The app reads THIS instead of a
  // hand-written `when`, so adding a palette on the web cannot leave the phone with a stale set of four, and a
  // single-mode palette (Mocha, Latte) is described by the same data that generates its colours.
  const paletteRows = tokens.canonicalThemes.map((id) => {
    const theme = tokens.themes[id];
    const modes = theme.modes ?? ["dark", "light"];
    const name = kotlinIdentifier(id);
    const dark = modes.includes("dark") ? `${name}.Dark` : "null";
    const light = modes.includes("light") ? `${name}.Light` : "null";
    return `        Palette(${JSON.stringify(id)}, ${JSON.stringify(theme.label)}, ${dark}, ${light}),`;
  }).join("\n");
  // Old saved ids, and the web's retired palette names, resolve to the theme that replaced them rather than resetting
  // someone to the default. Only entries whose target is canonical and whose key is not itself an id.
  const legacyRows = Object.entries(tokens.legacyPaletteMap)
    .filter(([old]) => old !== "note" && tokens.canonicalThemes.includes(tokens.legacyPaletteMap[old]) && !tokens.canonicalThemes.includes(old))
    .map(([old, canonical]) => `        ${JSON.stringify(old)} to ${JSON.stringify(canonical)},`)
    .join("\n");

  return `// GENERATED by scripts/gen-tokens.mjs from design/tokens.json. Do not hand-edit — edit tokens.json instead.
//
// One colour value per theme per mode per role, read by Theme.kt instead of literal hex, so the phone and TV themes
// cannot silently drift from the web palette the way Tide once did (Compose had #45DCD4/#334246 while the web's
// Tide/kiln was #38e0c6/#0b2b2c — found and fixed 21 Nov 2026).
package net.kdhmedia.mochil.ui.theme

object GeneratedTokens {
    /** One mode (Dark or Light) of one theme, so Theme.kt can read either without knowing which theme it came from. */
    interface Mode {
${roleDecls}
    }

    /**
     * One canonical theme: the id the web, the server and the app all use, its label, and the modes it defines — a
     * palette may define one (Mocha is dark only, Latte is light only). [mode] answers the question the phone
     * actually asks ("give me this palette, dark if you can") so a single-mode palette never has to be faked.
     */
    data class Palette(val id: String, val label: String, val dark: Mode?, val light: Mode?) {
        val definesDark: Boolean get() = dark != null
        val definesLight: Boolean get() = light != null
        fun mode(wantDark: Boolean): Mode = (if (wantDark) dark else light) ?: (dark ?: light)!!
        fun swatch(wantDark: Boolean): Long = mode(wantDark).accent
        fun backdrop(wantDark: Boolean): Long = mode(wantDark).bg
    }

${themeObjects}

    /** Every canonical theme, in the order a switcher lists them. */
    val palettes: List<Palette> = listOf(
${paletteRows}
    )

    fun palette(id: String): Palette? = palettes.firstOrNull { it.id == id }

    /** Ids stored by older builds, and the web's retired palette names, mapped to the theme that replaced them. */
    val legacyIds: Map<String, String> = mapOf(
${legacyRows}
    )

    /** The theme a client with no pick of its own starts on (tokens.json meta.reference_theme). */
    const val defaultId: String = ${JSON.stringify(tokens.meta.reference_theme)}
}
`;
}

// ---------------------------------------------------------------------------------------------------------------
// android/.../ui/theme/GeneratedDimens.kt — the sizes, not the colours: spacing, radius, type size and chrome height as
// Compose Dp/Sp, so a phone screen reads `MochilSpace.s16` instead of a literal `16.dp` and cannot drift from the web
// the way a hand-copied number does. Keys that are plain numbers become `s<N>` (space, font size) or `r<N>` (radius).
// ---------------------------------------------------------------------------------------------------------------
// The canonical palette ids as Go, so the server can validate `appearance.theme` and the sign-in page can honour it
// without a second hand-kept list. Generated from the same array the web switcher reads, so adding a palette cannot
// leave the config accepting an id no stylesheet defines (which would render a page with no colour variables).
function themesGo() {
  const ids = tokens.canonicalThemes.map((id) => `\t"${id}",`).join("\n");
  // Keys are always JSON-quoted: a bare `dusk:` would be parsed by Go as a constant reference, not a string.
  // Left unaligned and handed to gofmt below — reproducing gofmt's map-literal alignment by hand makes `--check`
  // and `gofmt -l` disagree about the same file.
  const labels = tokens.canonicalThemes
    .map((id) => `\t${JSON.stringify(id)}: ${JSON.stringify(tokens.themes[id].label ?? id)},`)
    .join("\n");
  const modes = tokens.canonicalThemes
    .map((id) => {
      const list = (tokens.themes[id].modes ?? ["dark", "light"]).map((m) => JSON.stringify(m)).join(", ");
      return `\t${JSON.stringify(id)}: {${list}},`;
    })
    .join("\n");
  const backgrounds = tokens.canonicalThemes
    .map((id) => {
      const theme = tokens.themes[id];
      const bg = (theme.dark ?? theme.light ?? {}).bg;
      return `\t${JSON.stringify(id)}: ${JSON.stringify(bg ?? "#000000")},`;
    })
    .join("\n");
  const lightBackgrounds = tokens.canonicalThemes
    .map((id) => {
      const theme = tokens.themes[id];
      const bg = (theme.light ?? theme.dark ?? {}).bg;
      return `\t${JSON.stringify(id)}: ${JSON.stringify(bg ?? "#ffffff")},`;
    })
    .join("\n");
  const aliases = Object.entries(tokens.legacyPaletteMap)
    .filter(([old]) => old !== "note" && tokens.canonicalThemes.includes(tokens.legacyPaletteMap[old]) && !tokens.canonicalThemes.includes(old))
    .map(([old, canonical]) => `\t${JSON.stringify(old)}: ${JSON.stringify(canonical)},`)
    .join("\n");
  return `// GENERATED by scripts/gen-tokens.mjs from design/tokens.json. Do not hand-edit — edit tokens.json instead.
//
// The palette ids and their human labels. The server needs these to reject a misspelled appearance.theme at config
// load (a page carrying an unknown data-palette has no colour variables at all, so the failure would be a blank
// theme rather than an error) and to render the sign-in page in the configured theme.
package appconfig

import "strings"

// DefaultTheme is the palette a client with no pick of its own starts on.
const DefaultTheme = ${JSON.stringify(tokens.meta.reference_theme)}

// Themes lists every palette id a config may name, in switcher order.
var Themes = []string{
${ids}
}

// ThemeLabels names each palette the way the switcher does.
var ThemeLabels = map[string]string{
${labels}
}

// ThemeModes lists the modes a palette actually defines, in preference order. A single-mode palette (Latte is
// light-only, Mocha dark-only) must not be asked for the mode it lacks: the server picks the first one it has
// rather than assuming every palette is dark+light.
var ThemeModes = map[string][]string{
${modes}
}

// ThemeBackground is each palette's dark background, for the theme-color meta tag. A phone paints its status bar with
// it before any CSS runs, so it has to match the page's own --color-bg: a hardcoded value is wrong for every palette
// but the one it was copied from.
var ThemeBackground = map[string]string{
${backgrounds}
}

// ThemeBackgroundLight is the same for light mode; a light page under a dark status bar looks like a bug.
var ThemeBackgroundLight = map[string]string{
${lightBackgrounds}
}

// ThemeAliases maps retired palette ids to the one that replaced them, so a config or stored pick that still uses an
// old name keeps working instead of failing startup or painting no colours.
var ThemeAliases = map[string]string{
${aliases}
}

// CanonicalTheme normalises a palette name (case, whitespace, retired aliases). Unknown names pass through unchanged
// so Validate can reject them with the list of valid ids.
func CanonicalTheme(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	if canonical, ok := ThemeAliases[name]; ok {
		return canonical
	}
	return name
}
`;
}

function generatedDimensKt() {
  const num = (n) => `${n}`;
  const scale = (name, doc, entries, prefix, unit) => {
    const lines = Object.entries(entries).map(([key, value]) => {
      const id = /^\d+$/.test(key) ? `${prefix}${key}` : key;
      return `    val ${id}: ${unit === "sp" ? "TextUnit" : "Dp"} = ${num(value)}.${unit}`;
    });
    return `/** ${doc} */\nobject ${name} {\n${lines.join("\n")}\n}`;
  };
  const chromeEntries = Object.entries(tokens.chrome).filter(([, value]) => typeof value === "number");
  const chrome = chromeEntries.map(([key, value]) => `    val ${key}: Dp = ${num(value)}.dp`).join("\n");
  return `// GENERATED by scripts/gen-tokens.mjs from design/tokens.json. Do not hand-edit — edit tokens.json instead.
//
// The web's spacing, radius, type-size and chrome tokens as Compose units. A screen reads MochilSpace.s16 rather than a
// literal 16.dp, so the phone and the web move together when a token changes.
package net.kdhmedia.mochil.ui.theme

import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.TextUnit
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

${scale("MochilSpace", "tokens.space — 4/8/12/16/24/32/48.", tokens.space, "s", "dp")}

${scale("MochilRadius", "tokens.radius — \`pill\` is the fully rounded end.", tokens.radius, "r", "dp")}

${scale("MochilFontSize", "tokens.fontSize — the web's px as sp (11 is 11.5, 12 is 12.5).", tokens.fontSize, "s", "sp")}

/** tokens.chrome — heights and widths of the shell itself. */
object MochilChrome {
${chrome}
}
`;
}

// ---------------------------------------------------------------------------------------------------------------
// docs/design-tokens.md — human-readable, so a person can check a value without reading JSON or Kotlin.
// ---------------------------------------------------------------------------------------------------------------
function designTokensMd() {
  const themeRows = tokens.canonicalThemes.map((id) => {
    const theme = tokens.themes[id];
    const swatch = (mode) => Object.entries(theme[mode]).map(([role, hex]) => `${role}=${hex}`).join(", ");
    const modes = theme.modes ?? ["dark", "light"];
    const lines = modes.map((mode) => `- **${mode === "dark" ? "Dark" : "Light"}:** ${swatch(mode)}`).join("\n");
    return `### ${theme.label} (\`${id}\`)\n\n${theme.description}\n\n${lines}\n`;
  }).join("\n");
  const legacy = Object.entries(tokens.legacyPaletteMap).filter(([k]) => k !== "note")
    .map(([old, canonical]) => `- \`${old}\` → \`${canonical}\``).join("\n");
  return `# Design tokens — generated reference

GENERATED by \`scripts/gen-tokens.mjs\` from \`design/tokens.json\`. Do not hand-edit — edit tokens.json instead.
Reference theme: **${tokens.meta.reference_theme}** (every other theme matches its style with its own colours).

## Scale

- **Radius:** ${Object.entries(tokens.radius).map(([k, v]) => `${k}=${v}`).join(", ")}
- **Font size:** ${Object.entries(tokens.fontSize).map(([k, v]) => `${k}=${v}px`).join(", ")}
- **Space:** ${Object.entries(tokens.space).map(([k, v]) => `${k}px`).join(", ")}
- **Chrome:** header ${tokens.chrome.headerHeightDesktop}px desktop / ${tokens.chrome.headerHeightPhone}px phone, dock
  ${tokens.chrome.dockHeight}px / ${tokens.chrome.dockHeightPhone}px phone, sidebar ${tokens.chrome.sidebarWidth}px,
  mini player ${tokens.chrome.playerMiniHeight}px, touch target min ${tokens.chrome.touchMin}px

Derived web-only roles (computed per theme by the generator, never exported to Android): \`--color-surface-lift\`,
\`--color-underlay\`, \`--color-line-strong\`, \`--color-divider\` (decorative only — a faint mix of text into the
background; control edges keep \`line\`) and \`--color-nav\` (the sidebar and dock surface: explicit per theme where
tokens.json gives one, otherwise the derived bg/surface mix).

## Themes

${themeRows}

## Legacy palette migration

Old saved palette ids still read from storage migrate to one of the four canonical themes; anything unrecognised
lands on \`mochil\`.

${legacy}
`;
}

// ---------------------------------------------------------------------------------------------------------------
// web/src/lib/tokenMeta.ts — the small bits of tokens.json a React component needs at runtime (theme ids, the
// font-size scale's keys) without importing design/tokens.json across the web/ project root, which Vite's dev
// server refuses by default. Generated so the gallery can never list a theme or size that doesn't exist.
// ---------------------------------------------------------------------------------------------------------------
function tokenMetaTS() {
  const themeList = tokens.canonicalThemes.map((id) => JSON.stringify(id)).join(", ");
  const themeLabels = tokens.canonicalThemes
    .map((id) => `  ${JSON.stringify(id)}: ${JSON.stringify(tokens.themes[id].label)}`)
    .join(",\n");
  const themeModes = tokens.canonicalThemes
    .map((id) => {
      const modes = tokens.themes[id].modes ?? ["dark", "light"];
      return `  ${JSON.stringify(id)}: [${modes.map((m) => JSON.stringify(m)).join(", ")}]`;
    })
    .join(",\n");
  const fontSizeKeys = Object.keys(tokens.fontSize).map((k) => JSON.stringify(k)).join(", ");
  const spaceKeys = Object.keys(tokens.space).join(", ");
  const radiusKeys = Object.keys(tokens.radius).map((k) => JSON.stringify(k)).join(", ");
  // The theme a first-time visitor lands on. Taken from tokens.json's meta.reference_theme rather than being
  // canonicalThemes[0]: the array order is the order a switcher lists themes in, which is a presentation
  // choice, while "which one is the product" is a design decision — Kevin picked Tide, and it happens to be
  // listed second.
  const defaultTheme = JSON.stringify(tokens.meta.reference_theme);
  // Retired palette ids → the canonical id that replaced them. This used to exist only in the generated docs: nothing
  // read it, so a visitor with `catppuccin-mocha` in localStorage silently got an unrecognised [data-palette] and no
  // colours at all (every var() falls back, and the page renders unstyled). The trim to Mocha/Latte on 6 Dec 2026 is
  // exactly that case, so the map ships to the app and ThemeContext resolves stored picks through it.
  const paletteAliases = Object.entries(tokens.legacyPaletteMap)
    .filter(([old]) => old !== "note" && tokens.canonicalThemes.includes(tokens.legacyPaletteMap[old]) && !tokens.canonicalThemes.includes(old))
    .map(([old, canonical]) => `  ${JSON.stringify(old)}: ${JSON.stringify(canonical)}`)
    .join(",\n");
  // Each theme's page background, for the browser's theme-color meta tag. Mirrors appconfig.ThemeBackground and
  // appconfig.ThemeBackgroundLight in the generated Go, so the server-rendered shell and a client that switches
  // palette after load paint the status bar with the same colour.
  const themeBackground = tokens.canonicalThemes
    .map((id) => {
      const theme = tokens.themes[id];
      const bg = (theme.dark ?? theme.light ?? {}).bg;
      return `  ${JSON.stringify(id)}: ${JSON.stringify(bg ?? "#000000")}`;
    })
    .join(",\n");
  const themeBackgroundLight = tokens.canonicalThemes
    .map((id) => {
      const theme = tokens.themes[id];
      const bg = (theme.light ?? theme.dark ?? {}).bg;
      return `  ${JSON.stringify(id)}: ${JSON.stringify(bg ?? "#ffffff")}`;
    })
    .join(",\n");
  return `// GENERATED by scripts/gen-tokens.mjs from design/tokens.json. Do not hand-edit — edit tokens.json instead.
export const canonicalThemes = [${themeList}] as const;
export type CanonicalTheme = (typeof canonicalThemes)[number];
export type ThemeMode = "dark" | "light";
// The theme the app opens in (tokens.json meta.reference_theme). Not canonicalThemes[0] — that's list order.
export const defaultTheme = ${defaultTheme} as CanonicalTheme;
// Retired palette ids that may still sit in a visitor's localStorage, mapped to what replaced them. Resolve through
// this before trusting a stored id, or the page renders with no palette at all.
export const paletteAliases: Record<string, CanonicalTheme> = {
${paletteAliases},
};
// The human-facing name for each theme (e.g. "kiln" reads as "Deep Teal (Tide)") — a theme switcher shows this,
// never the raw id, so a legacy name like "Tide" stays recognisable even though it's stored as an alias of kiln.
export const themeLabels: Record<CanonicalTheme, string> = {
${themeLabels},
};
// Which modes each palette actually defines. Mocha is dark-only and Latte is light-only, so the switcher must not
// offer a mode a palette has no colours for — that would paint the same thing twice and look like a broken control.
export const themeModes: Record<CanonicalTheme, ThemeMode[]> = {
${themeModes},
};
// The page background each palette paints, for the browser theme-color meta tag. Mirrors the generated Go
// appconfig.ThemeBackground / ThemeBackgroundLight; single-mode palettes use the one mode they define.
export const themeBackground: Record<CanonicalTheme, string> = {
${themeBackground},
};
export const themeBackgroundLight: Record<CanonicalTheme, string> = {
${themeBackgroundLight},
};
export const fontSizeKeys = [${fontSizeKeys}] as const;
export type FontSizeKey = (typeof fontSizeKeys)[number];
export const spaceKeys = [${spaceKeys}] as const;
export type SpaceKey = (typeof spaceKeys)[number];
export const radiusKeys = [${radiusKeys}] as const;
export type RadiusKey = (typeof radiusKeys)[number];
`;
}

// ---------------------------------------------------------------------------------------------------------------
// internal/web/static/manifest.webmanifest — the installed home-screen tile and splash. Its theme_color and
// background_color must match the default theme's dark background (the app's first frame), so those two fields are
// generated from tokens.json alongside `appconfig.ThemeBackground` rather than hand-copied here.
// ---------------------------------------------------------------------------------------------------------------
function manifestWebmanifest() {
  const theme = tokens.themes[tokens.meta.reference_theme];
  const background = (theme.dark ?? theme.light ?? {}).bg ?? "#000000";
  const manifest = {
    name: "Mochil",
    short_name: "Mochil",
    description: "Your books, audio and video in one calm place.",
    id: "/",
    start_url: "/",
    scope: "/",
    display: "standalone",
    launch_handler: { client_mode: "focus-existing" },
    background_color: background,
    theme_color: background,
    icons: [
      { src: "/assets/icons/icon-48.png", sizes: "48x48", type: "image/png", purpose: "any" },
      { src: "/assets/icons/icon-128.png", sizes: "128x128", type: "image/png", purpose: "any" },
      { src: "/assets/icons/icon-256.png", sizes: "256x256", type: "image/png", purpose: "any" },
      { src: "/assets/icons/icon-192.png", sizes: "192x192", type: "image/png", purpose: "any" },
      { src: "/assets/icons/icon-512.png", sizes: "512x512", type: "image/png", purpose: "any" },
      { src: "/assets/icons/icon-maskable-512.png", sizes: "512x512", type: "image/png", purpose: "maskable" },
    ],
  };
  return JSON.stringify(manifest, null, 2) + "\n";
}

// ---------------------------------------------------------------------------------------------------------------
const outputs = [
  { path: "internal/web/static/design-tokens.css", content: designTokensCSS() },
  { path: "web/src/styles/tokens.css", content: webTokensCSS() },
  { path: "web/src/lib/tokenMeta.ts", content: tokenMetaTS() },
  { path: "internal/appconfig/themes_gen.go", content: themesGo() },
  { path: "android/app/src/main/java/net/kdhmedia/mochil/ui/theme/GeneratedTokens.kt", content: generatedTokensKt() },
  { path: "android/app/src/main/java/net/kdhmedia/mochil/ui/theme/GeneratedDimens.kt", content: generatedDimensKt() },
  { path: "docs/design-tokens.md", content: designTokensMd() },
  { path: "internal/web/static/manifest.webmanifest", content: manifestWebmanifest() },
];

// Generated Go is piped through gofmt before it is compared or written, so `--check` measures what gofmt would
// produce and `gofmt -l` never disagrees with a freshly generated file.
const gofmt = (text) => execFileSync("gofmt", [], { input: text, encoding: "utf8" });

let drift = false;
for (const { path: relPath, content: rawContent } of outputs) {
  const content = relPath.endsWith(".go") ? gofmt(rawContent) : rawContent;
  const abs = path.join(root, relPath);
  const current = existsSync(abs) ? readFileSync(abs, "utf8") : null;
  if (current === content) {
    console.log(`unchanged  ${relPath}`);
    continue;
  }
  if (CHECK) {
    drift = true;
    console.error(`DRIFT      ${relPath} does not match tokens.json — run: node scripts/gen-tokens.mjs`);
    continue;
  }
  writeFileSync(abs, content, "utf8");
  console.log(`${current === null ? "created  " : "updated  "}${relPath}`);
}

if (CHECK && drift) {
  console.error("\nGenerated files are out of sync with design/tokens.json.");
  process.exit(1);
}