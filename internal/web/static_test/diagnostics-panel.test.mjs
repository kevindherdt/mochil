import assert from "node:assert/strict";
import test from "node:test";
import { diagnosticsHTML, formatUptime, mountDiagnostics } from "../static/diagnostics-panel.js";

test("uptime reads as the largest useful units", () => {
  assert.equal(formatUptime(30), "0m");
  assert.equal(formatUptime(3 * 3600 + 5 * 60), "3h 5m");
  assert.equal(formatUptime(2 * 86400 + 4 * 3600), "2d 4h");
});

test("the summary escapes request paths and explains empty lists", () => {
  const html = diagnosticsHTML({ uptime_seconds: 90, heap_mb: 33.4, requests: 12, failures: 0, libraries: 2, goroutines: 18,
    slow: [{ method: "GET", path: "/<b>x</b>", status: 200, duration_ms: 900, at: 0 }], errors: [] });
  assert.match(html, /&lt;b&gt;x&lt;\/b&gt;/);
  assert.doesNotMatch(html, /<b>x/);
  assert.match(html, /No server errors since the server started\./);
  assert.match(html, /33 MB/);
});

test("the panel loads only when opened and survives a failed request", async () => {
  let toggle, body = { textContent: "", innerHTML: "" };
  const details = { open: false, addEventListener: (type, fn) => (toggle = fn) };
  const panel = {
    querySelector: (selector) => (selector === "#diagnostics" ? (panel.mounted ? details : null) : selector === "#diagnostics-body" ? body : null),
    insertAdjacentHTML() { panel.mounted = true; },
  };
  let calls = 0;
  mountDiagnostics({ querySelector: () => panel }, async () => { calls++; throw new Error("503"); });
  assert.equal(calls, 0);
  details.open = true;
  await toggle();
  assert.equal(calls, 1);
  assert.match(body.textContent, /unavailable/);
});
