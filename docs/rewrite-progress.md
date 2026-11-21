# Rewrite progress — the live tracker

Master plan: `docs/rewrite-plan.md`. Visual spec: `docs/ui-overhaul-plan.md` + the mock-ups. Update this file in the
same commit as every slice. Newest information at the top of each section.

## Next action

**Phase 0.2 — Playwright × 3 engines + the cross-engine layout gate against legacy.**
1. `npx playwright install --with-deps chromium firefox webkit` in this sandbox (currently empty —
   `~/.cache/ms-playwright` had nothing on 21 Nov 2026).
2. Write a Playwright spec (e.g. `scripts/layout-gate.spec.mjs` or under a new `e2e/` dir) against the **legacy** UI on
   the dev box (`http://192.168.50.13:8099`, vault `mochil local account`): dock flush at 390×844 in all three
   engines (the Firefox regression from 0.1.86 is the regression test), header height at the hub, first-cover offset,
   nothing clipped on `#/settings`. Run it in Chromium, Firefox and WebKit.
3. Wire it into `.github/workflows/ci.yml` as its own step/job, `playwright install --with-deps chromium firefox
   webkit`.
4. Tick 0.2, move to 0.3 (Go contract fixtures).

0.1 is done (see log below) — do not redo it. If you need to retune a theme colour or the scale, edit
`design/tokens.json` and run `npm run tokens:gen`, then `npm run tokens:check` before committing.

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
- [ ] 0.2 Playwright chromium + firefox + webkit installed in this sandbox
- [ ] 0.2 Layout gate written against legacy: dock flush at 390×844, header height, first-cover offset, nothing clipped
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
  Android release. Not yet done: the gallery, the 3-engine layout gate, and the TV theme file (TV reuses
  `MochilTheme`/`asCinema()`, confirmed no separate `TvTheme.kt` exists, so Phase 5 A0 has nothing extra to parity
  here — only B8's own TV-scale tokens are new work).

## Later (ideas that must not interrupt the current slice)

- `GET /api/bootstrap` (session + modules + libraries + prefs in one round trip)
- Visual regression dashboard from the gallery shots

## Surprises and lessons (add as they happen)

- Firefox Android lays the page out behind its bottom bar; `100dvh` is the large viewport there. Visible height must
  come from `visualViewport` (law L8). Found 21 Nov 2026 at 0.1.86.
- The deployed binary used to report `local` because `MOCHIL_VERSION` was never passed; the deploy command in
  `AGENTS.md` now carries it. Always read `/about` back after deploying.
