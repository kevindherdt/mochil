# Third-party notices

The browser reader vendors Foliate JS at commit
`78914aef4466eb960965702401634c2cb348e9b1` (2026-05-01). Foliate JS is MIT
licensed; its license is retained at
`internal/web/static/vendor/foliate-js/LICENSE`.

Foliate JS includes these runtime dependencies:

- zip.js 2.7.52 — BSD-3-Clause
- fflate 0.8.2 — MIT
- PDF.js 5.5.207 — Apache-2.0

The optional Readium preview reader bundles the Readium ts-toolkit
(`@readium/navigator` 2.14.0 and `@readium/shared` 2.8.0, with their
dependencies) under the BSD-3-Clause license. The license text is in
`internal/web/static/vendor/readium/LICENSE`; rebuild the bundle with
`node scripts/vendor-readium.mjs`.

The wiki note editor bundles CodeMirror 6 (`@codemirror/state`, `view`,
`commands`, `language`, `lang-markdown`, `autocomplete` and their Lezer dependencies) under the
MIT license. The license text is in
`internal/web/static/vendor/codemirror/LICENSE`; rebuild the bundle with
`node scripts/vendor-codemirror.mjs`.

The interface embeds Newsreader Variable 5.2.8 and Source Sans 3 Variable
5.2.8, both under the SIL Open Font License 1.1. Complete license texts are in
`internal/web/static/vendor/licenses/` and are embedded in the distributed
server binary with the corresponding assets.

The video player bundles hls.js (Apache-2.0); the license text is in
`internal/web/static/vendor/hls.js/LICENSE`.

The optional avatar module bundles PixiJS 6.5.10 (MIT), `pixi-live2d-display`
(MIT, Copyright (c) 2020 Guan), and the Live2D Cubism Core library in
`internal/web/static/vendor/avatar/cubism4.min.js`. License texts for PixiJS and
pixi-live2d-display are beside them.

Live2D Cubism Core is **not** open source: it is distributed by Live2D Inc. under
its own proprietary license, and the Mochil license does not grant any rights to
it. It is included because the avatar feature needs it at runtime. If you fork
Mochil and redistribute it, check whether Live2D's terms cover your use, or ship
your build without `internal/web/static/vendor/avatar/` and the avatar module.
