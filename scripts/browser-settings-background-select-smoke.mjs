// Settings > Appearance > Background: the native <select> must show its option
// text without being clipped mid-word (no CSS overflow/ellipsis handling meant
// the long "Automatic (...)" option text got cut off abruptly, e.g. "...otherw").
// This spins up a tiny static file server over the real stylesheets (no running
// app server, no accounts/library data needed) and renders an isolated fixture
// of the real Appearance panel markup to check computed style and containment
// at 320px and desktop widths.
import assert from "node:assert/strict";
import http from "node:http";
import { readFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { chromium } from "playwright";

const here = path.dirname(fileURLToPath(import.meta.url));
const staticDir = path.join(here, "..", "internal", "web", "static");
const executablePath = process.env.CHROMIUM_PATH || "/usr/bin/chromium";

// The same markup backdrop-controller.js inserts into the real Appearance
// panel, with the real long "Automatic" option that triggered the bug.
const BACKDROPS = [
  ["", "Automatic (Glow with Twilight and Ember, otherwise none)"],
  ["none", "None · flat colour"],
  ["glow", "Glow · amber and violet light"],
  ["spines", "Book spines · faded, drifting"],
  ["aurora", "Aurora · soft colour clouds"],
  ["dawn", "Dawn · light from above"],
  ["paper", "Ruled paper · notebook lines"],
  ["mist", "Mist · quiet and light"],
];
const options = BACKDROPS.map(([value, label]) => `<option value="${value}">${label}</option>`).join("");

const FIXTURE_HTML = `<!doctype html>
<html lang="en" data-theme="dark" data-palette="twilight">
<head>
<meta charset="utf-8" />
<link rel="stylesheet" href="/assets/design-tokens.css" />
<link rel="stylesheet" href="/assets/app.css" />
<link rel="stylesheet" href="/assets/settings-unified.css" />
<link rel="stylesheet" href="/assets/settings-modern.css" />
<link rel="stylesheet" href="/assets/settings-cards.css" />
</head>
<body>
<div id="settings-view">
  <section class="settings-panel" data-settings-panel="appearance">
    <header><h2>Appearance</h2></header>
    <div class="system-card appearance-settings">
      <label>Theme family<select id="theme-palette"><option>BoboBooks (warm)</option></select></label>
      <label>Brightness<select id="theme-mode"><option value="system">Follow device</option></select></label>
      <label>Background<select id="theme-backdrop" autocomplete="off">${options}</select></label>
      <small>Drawn from the theme's own colours, so it follows the palette and light or dark.</small>
    </div>
  </section>
</div>
</body>
</html>`;

function startServer() {
  const server = http.createServer(async (req, res) => {
    try {
      if (req.url === "/" || req.url === "/fixture") {
        res.writeHead(200, { "Content-Type": "text/html; charset=utf-8" });
        res.end(FIXTURE_HTML);
        return;
      }
      if (req.url.startsWith("/assets/")) {
        const name = req.url.slice("/assets/".length).split("?")[0];
        if (name.includes("..")) throw new Error("bad path");
        const body = await readFile(path.join(staticDir, name));
        const type = name.endsWith(".css") ? "text/css" : "application/octet-stream";
        res.writeHead(200, { "Content-Type": type });
        res.end(body);
        return;
      }
      res.writeHead(404);
      res.end();
    } catch {
      res.writeHead(404);
      res.end();
    }
  });
  return new Promise((resolve) => {
    server.listen(0, "127.0.0.1", () => resolve(server));
  });
}

async function inspect(browser, baseURL, width, height, name) {
  const page = await browser.newPage({ viewport: { width, height } });
  await page.goto(baseURL + "/fixture", { waitUntil: "load" });
  const select = page.locator("#theme-backdrop");
  const computed = await select.evaluate((el) => {
    const style = getComputedStyle(el);
    return { textOverflow: style.textOverflow, overflow: style.overflowX, whiteSpace: style.whiteSpace };
  });
  const selectBox = await select.boundingBox();
  const cardBox = await page.locator(".appearance-settings").boundingBox();
  const scrollWidth = await page.evaluate(() => document.documentElement.scrollWidth);
  await page.close();
  return { name, width, computed, selectBox, cardBox, scrollWidth };
}

const server = await startServer();
const baseURL = `http://127.0.0.1:${server.address().port}`;
const browser = await chromium.launch({ executablePath, headless: true });
const results = [];
try {
  results.push(await inspect(browser, baseURL, 320, 720, "compact-320"));
  results.push(await inspect(browser, baseURL, 1440, 900, "desktop-1440"));
} finally {
  await browser.close();
  server.close();
}

for (const result of results) {
  assert.ok(["hidden", "clip"].includes(result.computed.overflow), `${result.name}: the Background select must clip overflow (overflow-x), got ${result.computed.overflow}`);
  assert.equal(result.computed.textOverflow, "ellipsis", `${result.name}: the Background select must show ellipsis for its clipped option text, got ${result.computed.textOverflow}`);
  assert.equal(result.computed.whiteSpace, "nowrap", `${result.name}: the Background select text must stay on one line, got ${result.computed.whiteSpace}`);
  assert.ok(result.selectBox.width <= result.cardBox.width + 1, `${result.name}: the Background select (${result.selectBox.width}px) must not overflow its card (${result.cardBox.width}px)`);
  assert.ok(result.scrollWidth <= result.width + 1, `${result.name}: the page must not scroll horizontally (document scrollWidth ${result.scrollWidth} > viewport ${result.width})`);
}

console.log("Settings > Appearance > Background select: no clipped text, no overflow, at", results.map((r) => r.name).join(" and "));
