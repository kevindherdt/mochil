---
title: A static reference closure sees neither half of who loads a file
created: 2026-12-04
updated: 2026-12-04
type: gotcha
tags: [gotcha, web, deletion, android]
sources: [scripts/static-consumers.py, internal/web/static/vendor/foliate-js/pdf.js, android/app/src/main/assets/hermes_avatar.html, web/src/lib/hls.ts, internal/web/static_http.go, internal/web/router.go]
confidence: high
---

# A static reference closure sees neither half of who loads a file

## The trap

Deleting the retired shell looked like a graph problem: find the pages that ship, walk their
`<script>`/`<link>`/import edges, delete what the walk never reaches. That closure reported 45
files. Four of them were load-bearing for a shipped client, and the closure had no way to know,
because the consumer is not inside the tree it walked:

- **`hermes-avatar.js` and `hermes-scenes.js`** are fetched by the **Android app's WebView**
  (`android/app/src/main/assets/hermes_avatar.html`) from the server. An Android test pins the URL.
- **`internal/web/static/vendor/avatar/pixi.min.js`** (449 kB) is dragged in by the ones above, so protecting the two
  named files was not enough — the guard has to close over an external consumer's own dependencies.
- **`vendor/foliate-js/vendor/pdfjs/pdf.worker.mjs`** is fetched from a path **assembled in code**:
  `internal/web/static/vendor/foliate-js/pdf.js:5` builds it with `pdfjsPath()`. No literal anywhere names the file.

## The mechanism

Two independent blind spots, and one of them has a second layer:

1. **Runtime paths.** A string built at call time (`base + "pdf.worker.mjs"`) cannot appear as an
   edge in a static graph. It looks dead forever.
2. **External consumers.** The walk only sees edges inside `internal/web/static`. The Android
   WebView, the React app and Go all fetch `/assets/…` URLs from *outside* that directory.

The census was also wrong in the opposite direction, which is what made it dangerous to trust:
`internal/web/static/vendor/hls.js/hls.light.min.js` sat on a 101-file "dead" list (4.06 MB) while
`web/src/lib/hls.ts:37` loaded it from the new app. A census that is wrong in both directions is
not a census.

## The rule

Do not delete legacy assets on a static closure. Run `scripts/static-consumers.py`, which classifies
every file by **consumer** — reachable from a page that still ships, needed only by a superseded page,
fetched by a client outside the tree (Android, React, Go), fetched from a code-built path, or
unreferenced — and closes over the dependencies of any external consumer. Anything it calls
unreferenced still needs a real request log before deletion: the script cannot see a consumer that
does not exist in the repository.

Two shapes to check by hand every time:

- `grep -rn "/assets/" android web/src internal --include=*.html --include=*.kt --include=*.ts` —
  every hit outside `internal/web/static` is a consumer the closure cannot model.
- A file whose *name* is assembled (`fmt.Sprintf`, template literals, `path.Join`) is invisible.
  Search for the extension near string building, not for the filename.

The deletion landed as 44 files and 24 test files, not 45 and 25. The four Android dependencies and
their three transitive `vendor/avatar/*` files stayed, and so did the reader's vendored engines
(`vendor/readium/`, `vendor/foliate-js/`), which Kevin's 23 Nov ruling keeps as a server page.