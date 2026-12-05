# Mochil rewrite plan — one design system, fewer copies, every surface consistent

Decided with Kevin on 21 Nov 2026. This is the master plan for rebuilding the web UI and aligning the Android apps.
It is written so any session can pick it up cold. **Read §0 first, then `docs/rewrite-progress.md` for the live
"next action".** The visual spec stays in `docs/ui-overhaul-plan.md` and the mock-ups in
`/mnt/data/DEV/app mockups/mochil/{mobile mockups,desktop web mockups,tv mockups}` — this file decides *how and where*
those screens get built, not what they look like.

---

## 0. Resume protocol (every session, in this order)

1. Read `AGENTS.md`, this file, and the top of `docs/rewrite-progress.md` (**Next action**, **Open questions**).
2. Do the Next action — one slice at a time. Do not start a second slice before the first is committed, deployed to
   `/next` on the dev box and verified.
3. **Evidence rule.** A slice is not done until it has been measured on the dev instance
   (`http://192.168.50.13:8099/next/…`, vault entry `mochil local account`) in **Chromium and Firefox** at 390×844 and
   1440×900, with numbers or screenshots, and `Settings → About` has been read back so we know which build was tested.
   "It should work" is not a status.
4. Update `docs/rewrite-progress.md` (tick boxes, rewrite *Next action*, log surprises), commit, deploy.
5. Production (`mochil.kdhmedia.net`) is **never touched** until Kevin says the work is perfect. The dev box is the only
   place he looks.

---

## 1. Decision record

| Layer | Decision | Why | Rejected, and why |
|---|---|---|---|
| Server | **Go stays**, untouched except for the small API additions in §6 | Single static binary, streaming, OPDS, embedded assets — the right tool; nothing here is a bottleneck | Rewriting it: all risk, zero user-visible gain |
| Web UI language | **TypeScript (strict) + React 19** | Largest AI corpus of any UI stack, so I write it fastest and most correctly; the type checker catches the class of bug that has been costing us (wrong props, wrong class names, wrong shapes) before Kevin sees it; the richest accessible-primitive ecosystem | Vanilla JS (status quo): HTML built in template strings, no checking, per-screen layout rules. Svelte/Vue/Solid: fine frameworks, but smaller ecosystem and less AI training data for no gain here |
| Web build | **Vite**, static SPA, output embedded in the Go binary | No server-side rendering needed for an authenticated, LAN-hosted app; instant deploy story stays "one binary" | Next.js/Remix: a Node server we would have to run for nothing |
| Styling | **CSS Modules + generated CSS custom properties**, stylelint-enforced | Zero runtime cost, plain CSS the browser understands, tokens come from one file | Tailwind: utilities in screens *invite* per-screen layout, the exact thing we are stopping. CSS-in-JS: runtime cost, no benefit |
| Accessible primitives | **Radix UI** (headless) for dialog, popover, menu, tabs, slider, toggle | Focus trapping, keyboard, ARIA done once and correctly | Hand-rolling them again |
| Data | **TanStack Query** + **zod** at the API boundary | Caching, pagination, infinite lists, retry, request ownership — most of our hand-written `request-cache`, `bounded-window`, `continuous-pager` and race fixes | The current ad-hoc controllers |
| Routing | **TanStack Router**, history mode, typed paths and search params | `?status=in_progress` and friends become typed, not string-parsed | Hash routing (the stale-title and stale-route bugs live here) |
| Lists | **TanStack Virtual** | Real windowing; replaces the hand-rolled eviction that leaves blank spacers | `bounded-window.js` |
| Tiny client state | **Zustand** (player, prefs, shell) | Small, unambiguous | Redux |
| Icons | **One** set (Lucide), normalised | The mock-ups mix icon styles; one set removes it for good | Per-screen inline SVG |
| Android TV | **Kotlin + Jetpack Compose stays** | D-pad focus model, ExoPlayer/Media3, codec and hardware-decoder access, 10-foot density: a web view on TV SoCs is worse on every axis | WebView-on-TV; Compose-for-web |
| Android phone | **Compose stays. Gate G-PHONE closed No-go on 25 Nov 2026 (see `docs/android-ui-plan.md`); the phone is restyled to the web's tokens and components instead** | Honest: phone offline downloads, background audio, and readers are real native work; I will not bet the app on a shell before it is proven on the real app | Committing now; or Flutter/KMP (a third UI codebase) |
| Design source of truth | **`design/tokens.json`**, generated into CSS and Kotlin | One edit retunes every surface and every theme | Hand-mirroring tokens into Compose (what exists today) |
| KOReader plugin | Lua, untouched | Not UI | — |

**Why not Compose Multiplatform/Wasm for everything:** it is the only option that truly collapses the UI into one
codebase, but it ships a multi-megabyte bundle for a library UI whose job is lists of thousands of covers, ships a
canvas that reimplements scrolling, text selection and accessibility, and cannot host the Readium reader cleanly. It
would trade a layout-consistency problem for a performance and accessibility problem. Rejected.

---

## 2. The bottlenecks this fixes (so nothing here is abstract)

| Pain we have had | Root cause | What removes it |
|---|---|---|
| Same fix needed in CSS, Compose phone, Compose TV | Three hand-kept copies of one design | Generated tokens + parity doc + (later) shared phone UI |
| Blank strip under A–Z, 114px header, stretched card rows, dock jumping | Layout rules living inside screens, fighting each other with `!important` | Laws L1–L3: screens cannot own layout; primitives do |
| Firefox dock behind its own toolbar while Chrome is fine | `100dvh` means different things per engine; nobody tested Firefox | Law L8 (one viewport hook) + a 3-engine gate that fails CI |
| Cards that say "To read" at different heights, pills missing | Card markup built in several places | One `BookCard`, one `VideoCard`, one `MusicCard`, typed |
| Stale pages after deploys, `?v=` bumping, cached broken scripts | Hand-versioned assets and a hand-written service worker | Content-hashed bundles + a build-keyed SW with a kill-switch |
| Races (late responses populating the wrong view), blank gaps when scrolling back | Hand-rolled request ownership and windowing | TanStack Query + Virtual |
| Wrong shapes between server and UI | Untyped JSON | zod schemas validated against fixtures generated by Go tests |
| Themes drifting (teal palette only half-applied, `kiln`/`tide` aliasing) | Per-theme CSS blocks written by hand | Themes are token sets only; CI checks contrast for every one |

---

## 3. Target repository layout

```
design/
  tokens.json            # the ONE source: colour, type, space, radius, shadow, motion, themes, tv scale
  components.md          # the component contract (names, props, anatomy) shared by web and Compose
  themes.md              # per-theme rules + the contrast table CI enforces
scripts/
  gen-tokens.mjs         # tokens.json -> web CSS, Kotlin, docs/design-tokens.md
  contrast-check.mjs     # fails if any theme pair is under WCAG AA
web/                     # the new app (Vite + React + TS)
  src/
    app/                 # bootstrap, providers, router, service-worker registration
    shell/               # AppShell, PhoneShell, DesktopShell, Dock, Sidebar, PlayerSlot — the ONLY place that
                         #   positions chrome and the ONLY place that reads viewport size
    ui/                  # the primitives (§4.3). The only place CSS Modules may live (plus shell/)
    features/            # one folder per domain: library, video, audio, reader, lyana, notes, settings, import…
      <feature>/api/     #   typed endpoints + zod schemas
      <feature>/screens/ #   screens: compose ui/ primitives and feature components, NO css files
      <feature>/…        #   feature components (a screen's own widgets), props typed, no layout rules
    lib/                 # http client, auth, query client, viewport hook, format helpers
    gallery/             # /__gallery: every primitive in every theme and viewport (living style guide + screenshots)
    styles/tokens.css    # GENERATED — never hand-edited
  tests/                 # vitest + testing-library
  e2e/                   # playwright (chromium + firefox + webkit)
internal/web/static/     # LEGACY UI — frozen to bug fixes until cutover (§11), then deleted
internal/web/static/next/# build output of web/ (gitignored, embedded via the existing go:embed)
contracts/               # existing; gains api/*.json fixtures written by Go tests (§5.4)
android/                 # unchanged layout; gains GeneratedTokens.kt and the parity doc
```

---

## 4. The design system contract

### 4.1 Tokens and themes

`design/tokens.json` holds everything visual and nothing else may hold it:

- **Colour roles**, not colours: `bg`, `bg-raised`, `surface`, `surface-raised`, `hairline`, `text`, `text-muted`,
  `accent`, `accent-ink`, `danger`, `success` (the finished tick), plus `scrim` and `glow`.
- **Type scale** (one list, used everywhere): 11/12/13/14/16/18/20/26/34, families Newsreader (display) and Source Sans
  (UI), weights, line-heights.
- **Space scale:** 4 / 8 / 12 / 16 / 24 / 32 / 48. Nothing else exists.
- **Radius:** 6 / 8 / 12 / 16 / pill. **Shadow:** two steps. **Motion:** two durations, one easing.
- **Sizes of chrome:** `header-h`, `dock-h`, `sidebar-w`, `player-mini-h`, `touch-min` (44) — chrome dimensions are tokens
  too, so changing the dock height is a one-line edit.
- **TV scale:** a separate `tv.*` set (min 16sp body, larger focus rings, overscan insets) so 10-foot rules never leak
  into phone.
- **Themes** are token sets and nothing more. Initial set, from the mock-ups: **Dark Teal (Tide — the reference)**,
  **True Black**, **Sepia**, **Warm White**; plus **E-ink** as a *mode* (no gradients, no transitions, opaque badges,
  hard contrast) because the app is e-ink aware today and that is a real device class. Every other theme must be built
  to Tide's *style* — same surfaces, hairlines, contrast steps — with its own colours. A theme may not change layout.
- Saved legacy palette names (`kiln`, `tide`, `manjaro`, `material`, `ember`, `paper`, …) migrate through one table
  written in Phase 0 by reading `theme-controller.js`; unknown values land on Tide.

**Pipeline:** `node scripts/gen-tokens.mjs` writes `web/src/styles/tokens.css`, `android/.../ui/theme/GeneratedTokens.kt`
and `docs/design-tokens.md`. CI regenerates and fails on a diff, so the generated files can never drift from the JSON.
`scripts/contrast-check.mjs` fails CI if any theme's text/surface pair is below WCAG AA (4.5:1 body, 3:1 large and UI).

### 4.2 Layout laws (each has a machine check — a rule that is only documented gets broken)

| # | Law | Enforcement |
|---|---|---|
| **L1** | Only `shell/` may use `position: fixed|sticky`, `100vh/dvh/svh/lvh`, or read viewport size. Everything else flows. | stylelint `declaration-property-value-disallowed-list` on `features/**` and `ui/**`; eslint bans `window.innerHeight`, `matchMedia` outside `shell/` and `lib/viewport` |
| **L2** | **Screens own no layout.** `features/**/screens/**` and feature components may not import a `*.module.css`. A screen needing a new arrangement extends or adds a primitive in `ui/`. | eslint `no-restricted-imports` |
| **L3** | Colour, spacing, radius, font-size, shadow, duration come from tokens only. No raw `px`, `#hex`, `rgb()`, `ms` in a module. | stylelint `declaration-strict-value` + a custom no-raw-numbers rule |
| **L4** | **One card per family:** `BookCard` (books, light novels, manga, comics, audiobooks, Storyteller, texts **and movies/TV/anime** — a poster is 2:3 like a cover and the mock-up draws them identically, so a separate `VideoCard` would be a copy that drifts; it stays in `ui/` for the gallery and any video-specific chrome), `MusicCard` (music, podcasts). Props are typed to their domain, so a book cannot be passed to a music card. **Which endpoint feeds a shelf is a separate question from which card draws it** — audiobooks are `BookCard` over `/api/audio` (410 files, 0 catalogue rows). | TypeScript |
| **L5** | Every async view uses `<Async>`: loading is a skeleton of the real layout, empty and error are the shared `<EmptyState>`/`<ErrorState>` (one muted line + the one action that fixes it). | eslint rule forbidding bare `isLoading ? … : …` in screens; lint for `useQuery` outside `<Async>`-wrapped screens |
| **L6** | Themes are tokens only; contrast is checked. | `contrast-check.mjs` |
| **L7** | Responsive behaviour comes from the shell variants (below) and **container queries** inside primitives — not from per-screen `@media`. | stylelint bans `@media` outside `shell/` and `ui/` |
| **L8** | Visible height comes from **one** hook (`useVisibleViewport`, built on `visualViewport`) that publishes `--vvh`/`--dock-bottom`. No viewport units anywhere else. (Lesson: Firefox Android lays the page out behind its bottom bar; `100dvh` lies.) | Covered by L1 + the 3-engine layout gate (`web/e2e/shell.spec.ts`, `npm run test:e2e` — chromium + firefox + webkit at 390×844, hermetic on `contracts/api` fixtures) |

**Shell variants** (the only responsive switch): **phone** below 760px *and* tablet 760–1099 (phone shell, never a
half-sidebar); **desktop ≥ 1100** (196px sidebar, media tabs, persistent bottom player — the B7 mock-ups).

### 4.3 Primitive inventory, v1 (`web/src/ui/`)

Layout: `Page`, `Stack`, `Inline`, `Grid`/`MediaGrid` (the single card-grid rule, `align-items:start`), `Rail`,
`Section`, `Divider`. Navigation: `Dock`, `Sidebar`, `PillRow`/`Pill` (library switcher), `Tabs`, `FilterChips`.
Content: `BookCard`, `VideoCard`, `MusicCard`, `CardStrip` (progress/format strip on the cover), `FinishedTick`,
`StatusPill` (parked/dropped/narrated only), `CoverImage` (fallback, decode, aspect), `Heading`, `Text`, `MetaLine`.
Controls: `Button`, `IconButton`, `Toggle`, `Select`, `Slider`, `SearchField`, `Segmented`, `LayoutToggle` (the single
grid/list button). Surfaces: `Card`, `Sheet`, `Dialog`, `Menu`, `Popover`, `Toast`. Feedback: `Async`, `Skeleton`,
`EmptyState`, `ErrorState`, `ProgressBar`. Media chrome: `MiniPlayer`, `NowPlaying`, `Scrubber`, `QueueSheet`.

Card anatomy is fixed by the mock-ups and the rulings in `docs/ui-overhaul-plan.md`: cover → title → author → (pill
only for parked/dropped/narrated); progress is the cover strip; finished is the green tick; no `⋯` on artwork; no
volume plate other than the top-right `Vol.` badge.

### 4.4 The gallery is the contract

`/__gallery` renders every primitive in every theme at both viewports. Playwright takes baseline screenshots of it in
three engines. A design change is: edit a token or a primitive → the gallery diff shows exactly what moved, on every
surface at once → Kevin approves the diff. This is what makes "tweak it globally" real.

---

## 5. Web app architecture

### 5.1 Routes (history mode; legacy hash URLs get a redirect map at cutover)

`/` → last library shelf · `/library/:libraryId/:mode` (`discover | series | authors | books`, `?status=`, `?sort=`,
`?layout=`) · `/library/:libraryId/series/:id` · `/library/:libraryId/authors/:id` · `/collections/:id` · `/video/:id`,
`/video/show/:id` · `/audio/…` (music, audiobooks, podcasts) · `/read/:libraryId/:bookId` · `/lyana` ·
`/notes/:vaultId/*` · `/settings/:section` · `/import` · `/pair` · `/login` · `/setup`.

### 5.2 Data layer

One `lib/http` client (CSRF, session expiry → login, device-token routes untouched). Each feature has `api/` with
endpoint functions and **zod schemas**; screens only call hooks. TanStack Query owns caching, retries,
cancellation-on-unmount (the request-ownership bugs go away structurally), and `useInfiniteQuery` against the
existing cursors. Query keys include library + sort + filter (`status`), mirroring how the server keys its cursors.

### 5.3 Heavy parts are lazy chunks

Reader (Readium navigator), editor (CodeMirror), video player (HLS), Lyana chat, wiki. The shell + library route has a
**budget of 150 KB gzipped JS**; any chunk over 250 KB gz needs a written reason. A 5,000-item shelf must scroll
without dropped frames on a mid-range phone (measured, not assumed).

### 5.4 Contract between Go and TypeScript

Go tests that seed stores and call the real handlers write response fixtures to `contracts/api/<endpoint>.json`
(extends the existing `contracts/` directory). The web tests parse every fixture with its zod schema, so a server change
that breaks the UI fails CI on either side. No code generator, no spec to maintain.

### 5.5 Offline and service worker

New SW is keyed by the build's content hash and precaches only the shell. A **kill-switch**: the old SW's scope is
unregistered by the new app on first load and by a `/sw.js` that self-unregisters during the transition. Authenticated
API responses are never cached by the SW (offline reading goes through the app's own stores, as today).

### 5.6 Reader, player, editor specifics

Reader keeps `@readium/navigator` (already TypeScript) wrapped in one React component; comics and PDF paths ported
behind the same `ReaderSurface` interface. Position sync keeps the existing endpoints and conflict rules untouched.
CodeMirror editor and the wiki renderer port as-is inside a feature chunk. Video/audio keep their current engines
(HLS, chapters, queue) behind typed hooks; the **player bar and now-playing are shell slots**, not per-screen.

---

## 6. Server changes the plan needs (all small)

1. `GET /api/books?status=in_progress|unread|read` — a `Keep` predicate in the query layer, part of the cursor key (B1).
2. SPA fallback: any non-API, non-asset GET under `/next/` (later `/`) returns the app's `index.html`; hashed assets get
   `Cache-Control: immutable`, `index.html` gets `no-store`.
3. Fixture writers for the contract (§5.4).
4. Optional later: `GET /api/bootstrap` (session + modules + libraries + prefs in one round trip).
5. Already done: `/api/version`, `/about`, version + commit stamped into images (0.1.84–0.1.86).

---

## 7. Android

**A0 — parity now (Phase 0):** `GeneratedTokens.kt` becomes the only source for colours/type/space/radius in phone and TV
Compose themes (`ui/theme/Theme.kt`, TV theme). `design/components.md` names each Compose composable against its web
primitive (`BookCard`↔`BookCard`…). The Kotlin card keeps the single-pill law; today it still uses the old
pill-carries-state rule and diverges — that is fixed here.

**TV (Compose, permanent):** B8 from the five TV mock-ups on the generated `tv.*` scale; focus ring, rail and poster-wall
density come from tokens. No web content on TV.

**Gate G-PHONE (CLOSED, No-go, 25 Nov 2026 — the spike was not run: no-server mode, offline downloads, the native readers and on-device narration have no web equivalent, so a shell would still carry a second native UI):** build the web app inside the existing app's activity with a
narrow native bridge (auth/pairing token, downloads queue, Media3 background audio + lock-screen controls, offline
reader, share). **Go only if all pass on a real mid-range phone:** offline EPUB/CBZ opens and syncs position; audio
continues with the screen off and shows lock-screen controls; download queue survives process death; cold start and
shelf scroll are not worse than native by a margin Kevin accepts; no regression on the 1,381 existing Android tests that
remain relevant. **If anything is ambiguous the answer is No** — phone stays Compose on generated tokens, and the parity
doc keeps it honest. Either outcome is acceptable; the gate exists so we never get stuck half-migrated.

---

## 8. Build, embed, serve, deploy

- `web/` builds with Vite to `internal/web/static/next/` (gitignored). The existing `//go:embed static` already embeds
  it; the server serves it at `/next/` until cutover.
- `Containerfile`, `Containerfile.narration`, `Containerfile.calibre` gain a Node build stage
  (`node:22-alpine`, `npm ci && npm run build` in `web/`) before the Go build. `cmd/assetbuild` and `?v=` bumping are
  deleted at cutover.
- Dev loop: `npm run dev` in `web/` with a proxy to the dev box; deploy loop unchanged
  (`MOCHIL_VERSION=… MOCHIL_COMMIT=… docker compose … up -d --build`, see `AGENTS.md`).
- Version policy unchanged: `VERSION`, `internal/changelog/changelog.json`, About panel.

---

## 9. Testing and gates

Existing gates stay (`go test -race`, `go vet`, `gofmt`, `check-module-sizes.sh`, Lua, Android). New, added in Phase 0/1:

| Gate | What it proves |
|---|---|
| `npm run lint` | stylelint + eslint enforcing L1–L7 |
| `npm run typecheck` | TypeScript strict |
| `npm run test` | vitest + testing-library, incl. contract fixtures against zod |
| `npm run e2e` | Playwright in **Chromium, Firefox, WebKit**: layout assertions (dock flush, header height, first cover position, nothing clipped), keyboard paths, axe accessibility scan |
| `npm run gallery:shots` | gallery screenshots × 4 themes × 2 viewports × 3 engines against baselines |
| `scripts/contrast-check.mjs` | every theme meets WCAG AA |
| tokens diff | generated files equal the generator's output |
| bundle budget | `npm run size` — **first paint** ≤ **200 KB gz**, and no single lazily-loaded chunk > 60 KB gz; the check fails the build rather than relying on someone re-measuring (see the three notes below) |

Playwright browsers are **not installed in this sandbox yet** (`~/.cache/ms-playwright` is empty): Phase 0 installs
chromium, firefox and webkit here so Firefox bugs are reproduced on the box instead of discovered on Kevin's phone.

**Why the budget moved (22 Nov 2026).** 150 KB gz was set in Phase 0, when the app was a shell plus one book shelf.
By the time it was hit — for real video/audio browsing, four detail screens, a global player, audio grouping and a
theme picker — the number had been silently doing the job of "don't add anything else", which is not what a budget
is for. 170 KB is the number that fits the app as it actually is, with room for the next couple of Phase 2 screens;
it is enforced by `npm run size` in CI so it can't drift back into a hand-tracked note.

**Why the *metric* changed (23 Nov 2026), and why the number did not.** The gate measured the sum of every emitted
chunk, which was correct while the app was one file: the total and "what a screen pays" were the same number. The
moment the player became a lazy route (`/play/...`, its own 18.44 KB gz chunk) those diverged, and the gate started
failing *because* the app had got faster to open — 176.27 KB of total JS against 170, while the entry had in fact
fallen from 160.53 to 157.83. A budget that punishes code-splitting teaches the wrong lesson, so `npm run size` now
budgets the entry chunk (what every screen pays before the user asks for anything) and separately caps any single
lazy chunk at 60 KB gz, so nothing can quietly dump a dependency into a lazy route either. 170 KB stays the number:
it is the entry that is measured now, and 12.17 KB of headroom remains.

**Why the number moved to 200 KB (5 Dec 2026) — the gate was measuring the wrong files.** The 23 Nov change above was
right about the principle and wrong about the implementation: it treated every emitted file not named `index-*` as
lazy, but Vite puts shared code in sibling chunks that the entry imports with a top-level `import`. The design
system, `useMatch` and the filter-chip UI are all fetched before the first render, and they were being counted as
"lazy". Measured honestly the entry was **125.31 KB reported, 195.46 KB actually downloaded** — the gate printed
"44.69 KB of headroom" while the app was 25 KB *over* budget. `check-bundle-budget.mjs` now walks the emitted static
import graph, so `import(...)` is lazy and a top-level import is not, which is a property of the code rather than of
a filename.

200 KB is the honest budget for the app as it stands, with ~4 KB of headroom so the number still bites. The next real
reduction is moving `zod` (≈36 KB gz, pulled in by the router and the API schema layer) off the landing route, which
is a refactor rather than a dependency bump. Raising a budget stays a two-file change: this note and the constant in
the script, together.

---

## 10. Phases, exit criteria, honest estimates

Estimates are focused-work calendar time; Kevin's review cadence is the real clock.

**Phase 0 — Foundations that pay off immediately (≈ 4–6 days).** Legacy UI keeps shipping.
0.1 `design/tokens.json` + generator; legacy `theme-tokens.css` regenerated from it; Kotlin tokens emitted.
0.2 Playwright × 3 engines installed; layout gate written *against the legacy UI* (dock flush at 390×844, header height,
first cover offset). 0.3 Go contract fixtures for the 10 most-used endpoints. 0.4 contrast checker. 0.5 legacy palette
migration table.
*Exit:* a Firefox-only dock regression turns CI red; tokens are single-source; Kotlin themes read generated tokens.

**Phase 1 — Skeleton and the design review (≈ 1–1.5 weeks).**
`web/` scaffold, lint laws L1–L7 live, `AppShell` (phone + desktop), `useVisibleViewport`, theme switcher, primitive set
v1, `/__gallery` with baseline screenshots, `lib/http` + auth + Query + router, SW + kill-switch, Node build stage, served
at `/next/`. First real screens: **login** and **Settings → About** (proves auth, theme, shell, data end to end).
*Exit:* gallery stable in 3 engines; **Kevin reviews the gallery on his phone and approves the primitives before any
feature screen is built** — this is the one cheap place to change the design.

**Phase 2 — Screens as vertical slices (≈ 5–7 weeks).** Order follows Kevin's priority (dock → settings → pills → cards →
themes), then breadth. Each slice = typed API + screens + parity checklist + tests + `/next` deploy + evidence.
2.1 Library: hub, pills, books/series/authors/collections, **Discover (B3)**, chips + `?status=` **(B1)**.
2.2 Settings/Server **(B6)** and every settings panel (accounts, modules, libraries, metadata providers, playback,
narration, diagnostics, reading sync, appearance, about).
2.3 Video: library, detail, show/season, player, TMDB match **(B2)**.
2.4 Audio: music, audiobooks, podcasts, playlists, queue, mini player, now playing **(B2, B5)**.
2.5 Reader: Readium wrapper, comics, reader settings sheet **(B6)**.
2.6 Lyana AI **(B4)**.
2.7 Notes: wiki, vault, documents, editor.
2.8 Import, metadata review, pairing, setup, 404, activity.
*Slice exit (all required):* matches the sheet (side-by-side screenshot saved under `docs/ui-evidence/`); L1–L8 lint
clean; passes in Chromium+Firefox+WebKit; axe clean; keyboard-complete; legacy feature checklist ticked (§12); legacy
tests for the area triaged (ported in intent or explicitly dropped, logged in the progress file).

**Phase 3 — Desktop web shell, B7 (≈ 1–2 weeks).** Sidebar, media tabs, 4-column grid, persistent player, two-column
settings. Small because primitives already respond via container queries; mostly shell work and verification at 1440px.

**Phase 4 — Cutover and deletion (≈ 1 week).** §11.

**Phase 5 — Android (parallel from Phase 0; the spike after Phase 3).** A0 parity now; **B8 TV** on generated tokens;
Gate G-PHONE closed No-go; the phone Compose restyle follows `docs/android-ui-plan.md` (≈ 3–4 weeks).

Total honest range: **roughly 10–14 weeks to cutover**, plus 3–4 more only if the phone shell passes its gate.

---

## 11. Cutover and rollback

1. All Phase-2/3 slices ticked and Kevin signs off on `/next` on the dev box.
2. Server serves the new app at `/`; legacy moves to `/legacy` for **one release** as the rollback.
3. Redirect map for old hash URLs (`/#/library/books/series` → `/library/books/series` …), the PWA `start_url` and any
   saved bookmarks.
4. SW kill-switch confirmed on a device that had the old SW (this is where we have been burned before).
5. After one release with no rollback needed and Kevin's approval: delete `internal/web/static/*` legacy JS/CSS,
   `internal/web/static_test/*`, `cmd/assetbuild`, `?v=` machinery, `scripts/check-module-sizes.sh` entries that point at
   deleted files; update `AGENTS.md`, the `bobobooks-web-ui` and `bobobooks-eink-ui` skills, CI.
6. Production host gets the new image only on Kevin's explicit go.

Rollback at any point before step 5 = flip the server back to serving legacy at `/`. No data migration is involved: the
server, API, stores and device endpoints do not change.

---

## 12. Parity safety net (so nothing silently disappears)

The legacy UI is ~319 JS + 68 CSS files with 299 test files encoding behaviour nobody remembers. Phase 1 produces
`docs/rewrite-parity.md`: an inventory of every user-visible feature, grouped by screen, each with the legacy test that
covers it. A feature is "ported" when its row is ticked *and* its behaviour has a new test; it is "dropped" only with a
written reason Kevin has seen. The 1,388 legacy frontend tests are mined for intent, not copied.

---

## 13. Risks

| Risk | Likelihood | Mitigation |
|---|---|---|
| Readium wrapper or HLS player regressions | Medium | Reader/player are their own slices with their existing browser smoke tests ported first; legacy stays available at `/legacy` |
| Lost behaviour nobody remembers | Medium | §12 inventory + test triage per slice |
| Service-worker / stale-asset trouble at cutover | Medium | Build-keyed SW + kill-switch + tested on a device with the old SW |
| Scope creep ("while we're here…") | High | Slices are small; anything new goes to the progress file's *Later* list |
| Phone shell fails its gate | Medium | The gate exists for this; phone stays Compose on generated tokens |
| Rewrite fatigue (weeks without visible change) | Medium | Everything lands on `/next` on the dev box with screenshots every slice; the gallery review in Phase 1 shows the new look early |
| Design drift between web and Compose | Medium | Generated tokens + `components.md` parity doc + CI tokens diff |

---

## 14. Assumptions I'm making (Kevin: correct any of these)

1. **E-ink stays** as a mode of the theme system (not a separate UI).
2. **Four swatches + e-ink**, replacing today's longer palette list; old saved names migrate, unknown → Tide.
3. **Old hash bookmarks redirect** to the new paths; nothing else about URLs is preserved.
4. **Lucide** is the single icon set.
5. **Legacy UI is frozen to real bug fixes** (data loss, security, blocking) while the rewrite runs; polish goes into
   the new app so it is done once.
6. **The phone-shell decision is made** (25 Nov 2026): Gate G-PHONE closed No-go; phone Compose is restyled per `docs/android-ui-plan.md`.
7. New app lives at `/next/` on the dev box first; production is untouched until he approves.

---

## 15. Rules for whoever (human or agent) works on this

- Never add layout to a screen. If you want to, extend a primitive instead; if the lint blocks you, the lint is right.
- Never write a raw colour, size, radius or duration. Add or change a token, regenerate, look at the gallery diff.
- Never claim done without the §0 evidence rule. Say which build (`About`) and which engines.
- One slice per commit, deployed to `/next`, progress file updated in the same commit.
- Legacy code: fix real bugs only; note anything else in `docs/rewrite-progress.md → Later`.
- Memory/skills: lessons about this rewrite go in the `bobobooks-web-ui` skill's references, not in global memory.
