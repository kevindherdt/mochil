# Rewrite progress — the live tracker

Master plan: `docs/rewrite-plan.md`. Visual spec: `docs/ui-overhaul-plan.md` + the mock-ups. Update this file in the
same commit as every slice. Newest information at the top of each section.

## Next action

**Phase 0.3 — Go contract fixtures for the 10 most-used endpoints.**
1. Write a Go test helper that seeds `internal/*` stores with fixture data and calls the real HTTP handlers, writing
   the JSON response to `contracts/api/<endpoint>.json` (extends the existing `contracts/` dir pattern, e.g.
   `contracts/annotation_interop.json`).
2. Cover: `/api/books`, `/api/authors`, `/api/collections`, `/api/audio`, `/api/video-details`, `/api/reading`,
   `/api/accounts`, `/api/version`, library list, modules.
3. These fixtures are what let Phase 1's web tests validate zod schemas against real server shapes without a live
   server, and what lets `layout-gate.mjs`'s header-height/first-cover checks run with real data in CI (currently
   skipped there — see 0.2's evidence below).
4. Tick 0.3, move to 0.4 (contrast checker) or 0.5 (palette migration table — likely trivial now, see 0.2 log: the
   alias table was already captured verbatim into `design/tokens.json.legacyPaletteMap` during 0.1, so 0.5 may just
   need a one-line confirmation + checkbox, not new work).

0.1 and 0.2 are done (see log below) — do not redo them.

## Open questions for Kevin (defaults in brackets; he only needs to answer if he disagrees)

- E-ink stays as a theme *mode* [yes].
- Four swatches (Dark Teal, True Black, Sepia, Warm White) + e-ink replace the current palette list [yes].
- Old `/#/…` bookmarks redirect to new paths at cutover [yes].
- Lucide as the single icon set [yes].
- Legacy UI frozen to real bug fixes only [yes].
- Phone-shell decision deferred to Gate G-PHONE [yes].

## Phase checklist

### Phase 0 — Foundations (legacy still ships)
- [x] 0.1 tokens.json + generator; legacy CSS and Kotlin themes generated from it
- [x] 0.2 Playwright chromium + firefox + webkit installed in this sandbox
- [x] 0.2 Layout gate written against legacy: dock flush at 390×844, header height, first-cover offset, nothing clipped
- [ ] 0.3 Go contract fixtures for the 10 most-used endpoints (`/api/books`, `/api/authors`, `/api/collections`,
      `/api/audio`, `/api/video-*`, `/api/reading`, `/api/accounts`, `/api/version`, libraries, modules)
- [ ] 0.4 `scripts/contrast-check.mjs` (WCAG AA for every theme)
- [ ] 0.5 Legacy palette migration table (read from `theme-controller.js`)
- [ ] 0.6 Kotlin card adopts the single-pill law (`PublicationItems.kt`, `BookCardTextTest.kt`)

### Phase 1 — Skeleton and design review
- [ ] `web/` scaffold: Vite, React 19, TS strict, TanStack Router/Query/Virtual, Zustand, Radix, CSS Modules, Lucide
- [ ] Lint laws L1–L7 enforced (stylelint + eslint rules, with tests that the rules actually fail on a violation)
- [ ] `shell/`: AppShell, PhoneShell, DesktopShell, Dock, Sidebar, PlayerSlot, `useVisibleViewport`
- [ ] Theme switcher driven by tokens (4 themes + e-ink mode)
- [ ] Primitive set v1 (plan §4.3)
- [ ] `/__gallery` + baseline screenshots (3 engines × 4 themes × 2 viewports)
- [ ] `lib/http`, auth/session, Query client, typed router
- [ ] Service worker (build-keyed) + legacy-SW kill-switch
- [ ] Node build stage in the three Containerfiles; served at `/next/`; SPA fallback + cache headers
- [ ] First real screens: login, Settings → About
- [ ] `docs/rewrite-parity.md` inventory written
- [ ] **Design review: Kevin approves the gallery on his phone before any feature screen is built**

### Phase 2 — Screens
- [ ] 2.1 Library: hub, pills, books/series/authors/collections, Discover (B3), chips + `?status=` (B1)
- [ ] 2.2 Settings/Server (B6) + all panels: accounts, modules, libraries, metadata providers, playback, narration,
      diagnostics, reading sync, appearance, about
- [ ] 2.3 Video: library, detail, show/season, player, TMDB match (B2)
- [ ] 2.4 Audio: music, audiobooks, podcasts, playlists, queue, mini player, now playing (B2, B5)
- [ ] 2.5 Reader: Readium wrapper, comics, reader settings sheet (B6)
- [ ] 2.6 Lyana AI (B4)
- [ ] 2.7 Notes: wiki, vault, documents, editor
- [ ] 2.8 Import, metadata review, pairing, setup, 404, activity

### Phase 3 — Desktop web shell (B7)
- [ ] Sidebar + media tabs + 4-column grid + persistent player + two-column settings, verified at 1440px

### Phase 4 — Cutover
- [ ] Kevin signs off on `/next` on the dev box
- [ ] New app at `/`, legacy at `/legacy` for one release
- [ ] Hash-URL redirect map, PWA start_url, SW kill-switch verified on a device that had the old SW
- [ ] Legacy deleted (static JS/CSS, static_test, assetbuild, `?v=`), AGENTS.md + skills + CI updated
- [ ] Production host updated **only on Kevin's go**

### Phase 5 — Android
- [ ] A0: Compose phone + TV themes read `GeneratedTokens.kt` (see 0.1)
- [ ] `design/components.md` parity table web ↔ Compose
- [ ] B8 TV pass on the `tv.*` token scale (read the five TV sheets first)
- [ ] Gate G-PHONE spike (offline reading, background audio + lock-screen, download queue, cold start, scroll)
- [ ] Decision recorded here: **Go** or **No-go** (default if ambiguous: No-go)

## Slice evidence log (newest first)

- **21 Nov 2026 — Phase 0.2, `scripts/layout-gate.mjs` + CI `layout-gate` job.** Installed Playwright's Chromium,
  Firefox and WebKit in this sandbox (`~/.cache/ms-playwright` was empty before). Wrote one script with two kinds of
  check: a **mechanism** check that replaces `window.visualViewport` with a fake (height 780) via `addInitScript`
  before any app script runs, then asserts the phone frame's body height and the dock's position follow it — this is
  a deterministic, engine-independent regression test for the exact shape of the 0.1.86 Firefox bug (law L8), since
  Playwright cannot emulate Firefox Android's real bottom-bar chrome; and a **visible** check against the real,
  unmocked viewport (dock flush with the bottom, Settings heading not clipped above the header or below the dock).
  Header-height/first-cover checks run only when a library pill exists, skip cleanly otherwise.
  **Verified against the real dev box** (`http://192.168.50.13:8099`, session cookie from the vault login rather than
  a password in a shell var — `MOCHIL_SESSION_COOKIE` is a supported auth mode now, alongside `OPDSHELF_USERNAME`/
  `OPDSHELF_PASSWORD`): all three engines OK, including the header-height check against the real library (no SKIP).
  **Bug found and fixed in the gate itself before it was trustworthy:** the Settings-not-clipped check first reported
  false failures in all three engines — `document.querySelector("#settings-back")` returns the element even while it
  carries the `hidden` attribute (outside a sub-panel), so `||` never fell through to the real heading; fixed by
  picking the first *visible* candidate (non-zero `getBoundingClientRect`) instead of the first DOM match.
  **CI wiring reproduced locally end to end**, not just written and hoped: built `mochil:layout-gate`, booted it on
  ephemeral volumes exactly like `install-smoke.sh`, created an account via the real `/setup` CSRF flow, ran
  `node scripts/layout-gate.mjs` against it — all three engines OK, header/first-cover SKIP (no library on a fresh
  install, as expected and documented). Added the `layout-gate` CI job (own job, builds the image, boots it, creates
  the account, runs all three engines) and `npm run test:layout-gate`. Not yet done: this CI job has not seen a real
  GitHub Actions run (only reproduced locally); header/first-cover coverage in CI needs Phase 0.3's fixtures or a
  seeded library step.

- **21 Nov 2026 — Phase 0.1, `design/tokens.json` + `scripts/gen-tokens.mjs`.** Extracted real values from
  `theme-tokens.css` (4 canonical themes: `mochil`/Ember, `kiln`/Deep Teal (reference), `magenta-cream`, `eink`, each
  dark+light) and the legacy alias table from `theme-controller.js` (dusk/twilight/tide/manjaro/material/nocturne →
  kiln; paper → eink; ember/rosewood/ubuntu → mochil). Generator writes `internal/web/static/design-tokens.css`
  (first generation diffed identical except `.15s`→`0.15s` formatting — proves the extraction is correct),
  `android/.../ui/theme/GeneratedTokens.kt`, `docs/design-tokens.md`. Wired `Theme.kt` to read `GeneratedTokens`
  instead of literal hex — **found and fixed a real drift bug**: Compose's "Tide" was `#45DCD4`/`#334246`, the web's
  Tide/kiln is `#38e0c6`/`#0b2b2c` — two different colours under the same name, because nothing enforced they match.
  `npm run tokens:check` added and wired into CI before `test:frontend`. Gates: `go build ./...` / `go vet ./...` /
  `gofmt` clean (no Go touched); `./scripts/check-module-sizes.sh` SIZES_OK; `npm run test:frontend` 1388/1388 (one
  asset-versions hash bump for `design-tokens.css?v=3→4` across all 7 HTML entry points, re-recorded); Android
  `:app:compileDirectDebugKotlin` BUILD SUCCESSFUL. No container deploy needed — `design-tokens.css`'s generated
  bytes are functionally identical to what 0.1.86 already serves, and the Kotlin change isn't shipped until the next
  Android release. Not yet done: the gallery, and the TV theme file (TV reuses `MochilTheme`/`asCinema()`, confirmed
  no separate `TvTheme.kt` exists, so Phase 5 A0 has nothing extra to parity here — only B8's own TV-scale tokens are
  new work).

## Later (ideas that must not interrupt the current slice)

- `GET /api/bootstrap` (session + modules + libraries + prefs in one round trip)
- Visual regression dashboard from the gallery shots

## Surprises and lessons (add as they happen)

- Firefox Android lays the page out behind its bottom bar; `100dvh` is the large viewport there. Visible height must
  come from `visualViewport` (law L8). Found 21 Nov 2026 at 0.1.86.
- The deployed binary used to report `local` because `MOCHIL_VERSION` was never passed; the deploy command in
  `AGENTS.md` now carries it. Always read `/about` back after deploying.
