# Rewrite progress — the live tracker

Master plan: `docs/rewrite-plan.md`. Visual spec: `docs/ui-overhaul-plan.md` + the mock-ups. Update this file in the
same commit as every slice. Newest information at the top of each section.

## Next action

**Phase 0.1 — `design/tokens.json` + `scripts/gen-tokens.mjs`.**
1. Read `internal/web/static/theme-tokens.css`, `deep-teal.css`, `theme-controller.js` and
   `android/app/src/main/java/net/kdhmedia/mochil/ui/theme/Theme.kt` (+ the TV theme) to extract today's real values.
2. Write `design/tokens.json` with the Tide values already settled (`--bg #0b2b2c`, card `#103638`, raised `#164445`,
   hairline `#1e4f50`, accent `#38e0c6`, ink `#04211f`, gradient `#123a3b → #0d3031 → #0a2728`) and the other three
   themes from the desktop mock-up swatches.
3. Generate `web/src/styles/tokens.css` (path may not exist yet — create `web/` minimal), `GeneratedTokens.kt`,
   `docs/design-tokens.md`; regenerate legacy `theme-tokens.css` from it so legacy benefits immediately.
4. Add the "regenerate and diff" check to CI.

## Open questions for Kevin (defaults in brackets; he only needs to answer if he disagrees)

- E-ink stays as a theme *mode* [yes].
- Four swatches (Dark Teal, True Black, Sepia, Warm White) + e-ink replace the current palette list [yes].
- Old `/#/…` bookmarks redirect to new paths at cutover [yes].
- Lucide as the single icon set [yes].
- Legacy UI frozen to real bug fixes only [yes].
- Phone-shell decision deferred to Gate G-PHONE [yes].

## Phase checklist

### Phase 0 — Foundations (legacy still ships)
- [ ] 0.1 tokens.json + generator; legacy CSS and Kotlin themes generated from it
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

_Nothing built yet. Each slice adds a line: date · slice · build (`/about`) · engines tested · evidence path._

## Later (ideas that must not interrupt the current slice)

- `GET /api/bootstrap` (session + modules + libraries + prefs in one round trip)
- Visual regression dashboard from the gallery shots

## Surprises and lessons (add as they happen)

- Firefox Android lays the page out behind its bottom bar; `100dvh` is the large viewport there. Visible height must
  come from `visualViewport` (law L8). Found 21 Nov 2026 at 0.1.86.
- The deployed binary used to report `local` because `MOCHIL_VERSION` was never passed; the deploy command in
  `AGENTS.md` now carries it. Always read `/about` back after deploying.
