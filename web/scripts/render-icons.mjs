// Renders the Mochi mark at every size the product ships: the PWA/web icon set, the browser favicon and the Android
// adaptive-icon layers. One SVG is the source (web/public/cat-mark.svg); this script is how the PNGs are made, because
// the box has no SVG rasteriser (no rsvg-convert / inkscape / ImageMagick / cairosvg) but does have Playwright's
// Chromium, which renders SVG exactly as the browser will.
//
//   node web/scripts/render-icons.mjs   (from the repo root; run inside web/ where Playwright is installed)
//
// Sizes/names below are the ones the server actually serves (internal/web/static_http_pwa_test.go asserts this set),
// so adding an icon means adding it here, not hand-copying a PNG.
import { chromium } from "@playwright/test";
import { readFileSync, writeFileSync, mkdirSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const root = join(dirname(fileURLToPath(import.meta.url)), "..", "..");
const mark = readFileSync(join(root, "web/public/cat-mark.svg"), "utf8");

// The icon's ground. kiln dark bg is the app's default palette, matching manifest background_color/theme_color, so a
// home-screen tile and the splash behind it are the same colour as the app's first frame.
const GROUND = "#0b2b2c";
const MARK = "#38e0c6";

/** A standalone page whose body is exactly `size` px square, so a full-page screenshot is a pixel-exact icon. */
function page({ size, background, colour, scale = 1, maskable = false }) {
  // `scale` shrinks the mark inside the tile: a maskable icon must keep its art inside the safe circle (80% of the
  // width), and a favicon wants a little more air than a launcher tile does.
  const inner = Math.round(size * scale);
  return `<!doctype html><html><head><meta charset="utf-8"><style>
    html,body{margin:0;padding:0;width:${size}px;height:${size}px;overflow:hidden}
    body{display:grid;place-items:center;background:${background}}
    svg{width:${inner}px;height:${inner}px;color:${colour};display:block}
  </style></head><body>${mark}</body></html>`;
}

// The browser-tab mark is the same artwork in fixed product colours (a favicon is painted by browser chrome, not by
// the app, so there is no `currentColor` to inherit). Composed from cat-mark.svg rather than kept as a second copy:
// two hand-maintained paths is how a logo drifts and one surface ends up showing an older cat.
function writeFavicon() {
  const inner = mark
    .replace(/^[\s\S]*?<svg[^>]*>/, "")
    .replace(/<\/svg>[\s\S]*$/, "")
    .replace(/<!--[\s\S]*?-->/g, "")
    .trim();
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64" role="img" aria-label="Mochil">
  <rect width="64" height="64" rx="14" fill="${GROUND}"/>
  <g transform="translate(6.4 6.4) scale(0.8)" style="color:${MARK}">${inner}</g>
</svg>
`;
  writeFileSync(join(root, "web/public/favicon.svg"), svg);
  console.log(`${String(svg.length).padStart(7)}  web/public/favicon.svg  64px (vector)`);
}

const jobs = [
  // Web / PWA icon set, served under /assets/icons/.
  { out: "internal/web/static/icons/icon-48.png", size: 48, background: GROUND, colour: MARK, scale: 0.86 },
  { out: "internal/web/static/icons/icon-128.png", size: 128, background: GROUND, colour: MARK, scale: 0.86 },
  { out: "internal/web/static/icons/icon-192.png", size: 192, background: GROUND, colour: MARK, scale: 0.86 },
  { out: "internal/web/static/icons/icon-256.png", size: 256, background: GROUND, colour: MARK, scale: 0.86 },
  { out: "internal/web/static/icons/icon-512.png", size: 512, background: GROUND, colour: MARK, scale: 0.86 },
  // A maskable icon is cropped to a circle by the OS: the art sits inside the inner 80% so nothing is clipped.
  { out: "internal/web/static/icons/icon-maskable-512.png", size: 512, background: GROUND, colour: MARK, scale: 0.66 },
  { out: "internal/web/static/icons/apple-touch-icon.png", size: 180, background: GROUND, colour: MARK, scale: 0.8 },
  { out: "internal/web/static/icons/favicon-32.png", size: 32, background: GROUND, colour: MARK, scale: 0.92 },
  // Android adaptive icon layers, 432 px each (the size the launcher asks for at xxhdpi). The system composites
  // foreground over background and may mask it to a circle, so the foreground art is inset to the safe zone.
  { out: "android/app/src/main/res/drawable-nodpi/mochil_icon_background.png", size: 432, background: GROUND, colour: "transparent", scale: 0 },
  { out: "android/app/src/main/res/drawable-nodpi/mochil_icon_foreground.png", size: 432, background: "transparent", colour: MARK, scale: 0.6 },
  // Monochrome (themed icons on Android 13+) is a flat silhouette with the eyes/nose punched out, so the wallpaper
  // tint shows through them. Rendered in white because the system recolours it.
  { out: "android/app/src/main/res/drawable-nodpi/mochil_icon_monochrome.png", size: 432, background: "transparent", colour: "#ffffff", scale: 0.6 },
];

writeFavicon();

const browser = await chromium.launch();
const context = await browser.newContext({ deviceScaleFactor: 1 });
const tab = await context.newPage();
await tab.setViewportSize({ width: 512, height: 512 });

for (const job of jobs) {
  const html = page(job);
  await tab.setContent(html, { waitUntil: "load" });
  await tab.setViewportSize({ width: job.size, height: job.size });
  const png = await tab.screenshot({ omitBackground: job.background === "transparent" });
  const dest = join(root, job.out);
  mkdirSync(dirname(dest), { recursive: true });
  writeFileSync(dest, png);
  console.log(`${String(png.length).padStart(7)}  ${job.out}  ${job.size}px`);
}

await browser.close();
