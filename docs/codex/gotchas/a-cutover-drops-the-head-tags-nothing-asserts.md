---
title: A cutover drops the head tags nothing asserts
created: 2026-12-04
updated: 2026-12-04
type: gotcha
tags: [gotcha, web, pwa]
sources: [web/index.html, internal/web/static/manifest.webmanifest, internal/web/static_http_pwa_test.go, internal/web/router.go, internal/web/static_http.go]
confidence: high
---

# A cutover drops the head tags nothing asserts

## The trap

Moving the shell's document to the React app's `web/index.html` lost
three `<head>` tags and nobody noticed for eleven days. The new document kept `<title>Mochil</title>`,
the favicon and the viewport, and dropped:

- `<link rel="manifest" href="/manifest.webmanifest">`
- `<link rel="apple-touch-icon" href="/assets/icons/apple-touch-icon.png">`
- `<meta name="theme-color" content="…">`

The shell's own index — the file cdedfb11 deleted — had all three, on its lines 7, 8 and 28.
Without the manifest link the browser never requested `/manifest.webmanifest` at all, so the app
was not installable and the file's contents were irrelevant — which is exactly why the *second*
defect hid behind the first.

## The mechanism

`internal/web/router.go:56-57` still routes the manifest and the service-worker kill-switch to `pwaFile`,
and `pwaFile` still serves the file with the right content type, and
`static_http_pwa_test.go` still asserted the display mode and content type over HTTP. Every layer
in the chain except the one that names the file was covered. A server-side test of a URL nobody
requests passes forever.

The second defect was in the file itself: `"name"` and `"short_name"` were both `BoboBooks`, the
product's retired name, while the page title (`web/index.html:7`), the login page
(`internal/web/login_page.go:7`), setup (`setup_http.go:59`), pairing (`android_pairing.go:225`)
and Jellyfin's advertised `ServerName` (`jellyfin_http.go:69,144`) all said Mochil. The manifest is
the only place a person actually sees a product name as a label — a home-screen icon — and no
test read it, because `static_http_pwa_test.go:22` only looked for `"display": "standalone"`.

## The rule

When a document moves, diff the `<head>` against the one it replaces, tag by tag. Head tags are
the least exercised code in a web app: nothing in the router, the templates or the test suite fails
when one disappears, and each one fails silently and differently (no install prompt, wrong icon on
a home screen, wrong status-bar colour). Assert the *contents* of what you serve, not just that
you serve it: a served-but-wrong manifest passes every test that only checks the response code.

Both are now locked: `static_http_pwa_test.go` requires `"name": "Mochil"` and
`"short_name": "Mochil"` and rejects `BoboBooks` (proved by RED — restoring the old name fails the
test), and `web/index.html` carries the manifest, apple-touch and theme-color again.

Colour note: the manifest's `background_color`/`theme_color` were `#1f1b18`, a value from the retired
palette that now appears nowhere in `design/tokens.json`. The app opens in kiln
(`meta.reference_theme`, `web/src/lib/tokenMeta.ts:5`), whose dark background is `#0b2b2c`, so both
the manifest and `<meta name="theme-color">` use that.
