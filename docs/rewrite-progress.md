# Rewrite progress — the live tracker

Master plan: `docs/rewrite-plan.md`. Visual spec: `docs/ui-overhaul-plan.md` + the mock-ups. Update this file in the
same commit as every slice. Newest information at the top of each section.

## Next action

**Phase 0 is closed** (see "Phase 0 closed" note at the top of the evidence log for the honest summary of what
exists and what's explicitly deferred). **Start Phase 1** — read plan §4 and §9 first, this is the first slice that
creates new user-facing surface, however small:

1. Scaffold `web/`: Vite, React 19, TypeScript strict, TanStack Router/Query/Virtual, Zustand, Radix UI, CSS Modules,
   Lucide icons. No feature code yet — just the toolchain, building to `internal/web/static/next/` (gitignored).
2. Wire the Node build stage into the three Containerfiles; serve `/next/` from the existing Go server (SPA
   fallback, hashed-asset cache headers, `index.html` no-store).
3. Enforce lint laws L1–L7 (stylelint + eslint rules) from the start, with a test that each rule actually fails on a
   deliberate violation — a lint rule nobody has seen fail is not proven to work.
4. Build `shell/`: `AppShell`, `PhoneShell`, `DesktopShell`, `Dock`, `Sidebar`, `PlayerSlot`, and
   `useVisibleViewport` (the hook version of what `dock.js` does today — this is the thing `layout-gate.mjs`
   already knows how to test, so port that test to the new app once the hook exists).
5. Primitive set v1 (plan §4.3) and `/__gallery` with baseline screenshots in all three engines.
6. First two real screens: **login** and **Settings → About** — chosen because they exercise auth, theming, the
   shell and real data end to end with the smallest possible surface.
7. Write `docs/rewrite-parity.md` (plan §12): inventory every user-visible legacy feature, grouped by screen, each
   with the legacy test that covers it.
8. **Stop before building any further feature screen and get Kevin to review the gallery on his phone** — this is
   the cheapest point to change the primitives, before screens start depending on them.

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
- [x] 0.3 Go contract fixtures — `books`, `libraries`, `authors`, `collections`, `audio`, `reading`, `accounts`,
      `modules` done (8/8 reachable endpoints). `/api/version` dropped (not deterministic, has its own tests);
      `/api/video-details` out of scope (needs a live TMDB network call, no fake-transport seam exists)
- [x] 0.4 `scripts/contrast-check.mjs` (WCAG AA for every theme)
- [x] 0.5 Legacy palette migration table (read from `theme-controller.js`)
- [x] 0.6 Kotlin card adopts the single-pill law (`PublicationItems.kt`, `BookCardTextTest.kt`)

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

- **22 Nov 2026 — Phase 0.3 completed: all 6 remaining contract fixtures.** Added `authors` and `modules` (free —
  same server as `books`/`libraries`, just a different path), then four endpoints each needing their own server
  construction: `collections` (needs `CollectionsState` wired and one real collection created first — an empty list
  fixture is indistinguishable from a bug); `audio` (needs a real `audio.Store` with a scanned file — files don't
  need valid codec data, `Scan()` doesn't decode them); `reading` (needs `ReadingState` wired and a seeded position
  — `readingAccount(r)` resolves to `"default"` on an open install with no login, which is the real shape of what
  this fixture would contain in production); `accounts` (needed a real admin login — discovered along the way that
  `/login` 404s under `AllowOpen:true`, so this is the one fixture that genuinely needs the walled, non-open
  config and an actual `/login` POST to get a session cookie, same as the product's real sign-in flow).
  **Found and fixed real non-determinism before trusting any of the three:** running the suite twice without
  `WRITE_CONTRACT_FIXTURES=1` showed collections' generated ID, audio's file-mtime/revision-token/artwork-`v=`,
  and reading's `updated_at` all changing between runs — added a small `redact` hook on `contractFixture` that
  rewrites each volatile field to a fixed placeholder before compare/record (not before, say, dropping the whole
  endpoint — these are otherwise-stable responses worth keeping, unlike `/api/version`). **Verified the redaction
  didn't also hide real drift:** ran the full suite 3× back-to-back with no writes (clean every time), then
  tampered a redacted field's *neighbour* (`fraction: 0.42 → 0.99` in `reading.json`, next to the redacted
  `updated_at`) and confirmed the test still failed with the right message, then restored it and confirmed clean.
  `/api/video-details` is the one endpoint from the original 8-item list left out, and it's an intentional
  exclusion, not an oversight: it only answers once `m.tmdb` is wired, and the handler calls the real TMDB API with
  no seam in `NewMulti` to inject a fake transport — adding one just to make this test possible would be backwards.
  **All gates green:** `go build`/`vet`/`gofmt`, `go test -race ./internal/web/...` (91.8s), size gate, `tokens:check`,
  `tokens:contrast` (56/56), `test:frontend` (1388/1388). No VERSION bump — pure test infrastructure, no server
  behaviour changed.

- **21 Nov 2026 — Phase 0 closed.** Everything below this line through "Phase 0.1" is Phase 0. Honest summary:
  **Built and verified:** generated design tokens (web CSS + Kotlin, one source, caught a real colour-drift bug);
  a 3-engine (Chromium/Firefox/WebKit) layout gate proven against both the real dev box and a disposable CI-shaped
  container, with a found-and-fixed bug in the gate itself; a Go→JSON contract-fixture mechanism proven to catch
  real drift, covering 2 of the originally-named 10 endpoints; a WCAG AA contrast checker covering all 4 themes,
  proven to catch a real violation; confirmed the legacy palette alias table has zero drift since it was captured;
  brought the Android grid card's finished-state to the same "tick, not a strip" rule as the web (0.1.83), with a
  real compile and a real Kotlin unit-test run (11/11) as proof, not just a code read.
  **Explicitly deferred, not forgotten:** the `/__gallery`
  and its baseline screenshots (Phase 1 work, needs `web/` to exist first); CI has not yet run the real
  `layout-gate` job on GitHub Actions (only reproduced locally, twice, in the exact shape CI will run it);
  `/api/version` and `/api/video-details` have no contract fixture by design (see `contract_fixtures_test.go`'s
  file comment for why each is unsuitable, not just unfinished).
  **No VERSION bump / no container deploy this phase** — every slice was either invisible infrastructure (tokens,
  test gates) or Android source that ships with the next ordinary Android release, consistent with how 0.1's
  Theme.kt change was handled.

- **21 Nov 2026 — Phase 0.6, Android grid card adopts the single-pill law.** Read `PublicationItems.kt`: the pill
  rule (`bookCardTag`) already matched the web exactly (no pill for unread, `Narrated`/`On hold`/`Dropped` only) —
  a prior pass had already aligned it. The real gap was the *progress strip*: a finished book still printed a
  full-width "Read" label with a 100%-filled 3dp bar over the artwork, the same clutter the web removed at 0.1.83.
  Fixed: `bookProgressLabel`/`bookProgressBarShown` now return `null`/`false` for a finished book (no strip at all),
  and a new `BookFinishedBadge` composable draws an 18dp solid green circle with a white check icon in the cover's
  top-left corner (opposite the read-along/collect cluster), mirroring the web's `.cover-done`. The list-row variant
  (`BookListRow.kt`) already used a plain "✓" glyph for finished and needed no change. Updated
  `BookCardTextTest.kt`'s two affected assertions. **Verified, not assumed:** `:app:compileDirectDebugKotlin` BUILD
  SUCCESSFUL; `:app:testDirectDebugUnitTest --tests BookCardTextTest` — 11/11 passed, 0 failures (confirmed via the
  JUnit XML report, not just the Gradle summary line).

- **21 Nov 2026 — Phase 0.5, legacy palette migration table confirmed.** Re-read the live `legacyPalettes` object in
  `theme-controller.js` and diff'd it against `design/tokens.json.legacyPaletteMap` byte-for-byte: identical
  (`dusk/twilight/tide/manjaro/material/nocturne → kiln`, `paper → eink`, `ember/rosewood/ubuntu → mochil`). No code
  change needed — the table was captured correctly in 0.1 and has not drifted.

- **21 Nov 2026 — Phase 0.4, `scripts/contrast-check.mjs`.** Pure-stdlib WCAG 2.1 relative-luminance/contrast-ratio
  implementation, no dependency. Checks 7 pairs per theme × mode (56 total across the 4 canonical themes): `text`/
  `muted` against both `bg` and `surface` at 4.5:1 (normal text), `accentInk` on `accent` at 4.5:1 (a button's
  label), `error` on `bg` at 4.5:1, `accent` on `bg` at 3:1 (non-text UI components — borders, icons, focus rings).
  **Real result, not rubber-stamped:** every one of the 56 pairs in the current token set clears AA on the first run
  — a genuine pass, not a threshold tuned to make it pass. **Verified the checker actually checks**, the same way as
  0.3's fixture gate: temporarily set Ember-dark's `muted` to a value close to its `bg`, confirmed the tool failed
  with the precise ratio (1.22:1 and 1.03:1, both named against their 4.5:1 requirement) and the exact theme/mode/pair,
  restored the real file, confirmed `git diff design/tokens.json` was clean before moving on. Wired into
  `package.json` (`tokens:contrast`) and CI (own step, right after `tokens:check`, before `test:frontend`, same job).
  Full gate: `tokens:check` unchanged, `tokens:contrast` passes, frontend 1388/1388, `check-module-sizes.sh`
  SIZES_OK, `go build`/`vet`/`gofmt` clean (no Go touched this slice).

- **21 Nov 2026 — Phase 0.3 (partial), Go contract fixtures.** `internal/web/contract_fixtures_test.go` constructs a
  real `multiServer` via `NewMulti(MultiConfig{AllowOpen: true}, ...)` with a fixed `staticBackend` of two books (the
  pattern already used throughout this package's own tests), calls the real handlers through `ServeHTTP`, and writes
  the pretty-printed JSON response to `contracts/api/<name>.json`. `WRITE_CONTRACT_FIXTURES=1` re-records; without it,
  the test fails if the live response no longer matches the committed file — same "regenerate and diff" shape as
  `tokens:check`. **Covered:** `books`, `libraries`. **Tried and dropped:** `/api/version` — its `started`/`uptime`/
  `pid` fields are never the same twice, so a frozen fixture for it drifts on every run and proves nothing; confirmed
  by running the check twice and watching it fail against its own just-recorded output. That endpoint keeps its
  existing behavioural tests in `about_http_test.go` instead. **Not yet done:** `/api/authors`, `/api/collections`,
  `/api/audio`, `/api/video-*`, `/api/reading`, `/api/accounts`, modules — each needs more setup than a one-line
  `staticBackend` (a live scan, a device token, or real media files) and is real remaining work, not an oversight.
  **Verified the gate actually gates, not just writes:** tampered a committed fixture's title field by hand, ran the
  check without the env var, watched it fail with the exact file and a re-record instruction; restored the real
  fixture and confirmed it passes again. Full suite: `go build`/`go vet`/`gofmt` clean, `go test -race
  ./internal/web/...` green (90s, includes the new test), `check-module-sizes.sh` SIZES_OK, `tokens:check` unchanged,
  frontend 1388/1388. No CI wiring needed beyond what exists — `go test -race ./...` is already a gate in the
  `server` job, and it runs this test in its default (checking, non-writing) mode.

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
