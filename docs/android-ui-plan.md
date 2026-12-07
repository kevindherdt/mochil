# Android phone UI: matching the new web app

**Status: APPROVED 25 Nov 2026 (Kevin: "go"). Facts checked against the tree that day. Gate G-PHONE closed No-go.**
**Round 2 (the web's December changes, the seven palettes, the theme following the account): `docs/android-parity-plan.md`.**
Visual spec: `docs/ui-overhaul-plan.md` + the mobile mock-ups. Reference implementation: `web/` (served at `/`).
Master plan: `docs/rewrite-plan.md` §7. Scope: the connected phone/tablet shell (`ui/AppShell.kt`). The no-server
shell (`LocalFirstApp.kt`) gets the new components but keeps its own layout. TV (B8) comes after, in a separate pass. Readers
keep their own chrome except for the settings sheet (step 6).

Each step below gets its own TDD implementation plan (`superpowers:writing-plans`) when it starts. This file fixes
*what* and *in what order*; it is not that plan.

## Decision first: G-PHONE (web app in a native shell) or Compose

**Recommendation: record G-PHONE as No-go now, without running the one-week spike, and restyle Compose.** The app
does things the web app cannot host:
- no-server mode: `LocalFirstApp`, with a device folder, third-party OPDS and WebDAV sources
- offline books, music and wiki
- native EPUB, comic and PDF readers
- on-device narration and read-along

The gate's bridge list in `rewrite-plan.md` §7 covers none of no-server mode. A shell would therefore still carry a
second, native UI inside the app, which is the outcome the gate exists to prevent.

**Cost:** the phone stays a second implementation of the design. Three things keep it honest: the tokens (now
including sizes and type) generated into Kotlin, `design/components.md`, and screenshot goldens.

**If you want the single-codebase path instead,** the spike has to come first and this plan waits. A Go would throw
away the restyled phone screens; only the theme and the components carry over to TV. (Draft v1 said the restyle survives
either outcome. It does not.)

## What exists today (verified)

| Area | State | Gap to the web |
|---|---|---|
| Colours | `Theme.kt` reads `GeneratedTokens` for Ember, Tide, Magenta Cream, E-ink, the web's four canonical themes | Default differs: app Ember, web Tide (`meta.reference_theme: kiln`) |
| Sizes, type, radius | `GeneratedTokens.kt` holds colours only. Phone uses Material's default `Typography()` and Roboto. About 900 literal `.dp` and 25 `Color(0x…)` in 80 phone UI files | Web uses the `space`/`radius`/`fontSize`/`chrome` tokens, Source Sans (UI) and Newsreader (display) |
| Navigation | **No dock.** Compact = a top `MobileLibraryRail` dropdown (Home, libraries, Collections, Sources, chat, Settings); mini player as `Scaffold.bottomBar`. ≥840dp = `PermanentNavigationDrawer` | Web dock: `Library · Discover · AI · Notes · Settings`, with AI only when the chat module exists. Editor is desktop-sidebar only. `/` redirects to `/library` |
| Home | `DashboardScreen`: continue reading/listening/watching + parked rows | Web Discover = the same three rails + **Recently added** (`?sort=recent`) |
| Book card | Still has `CardTagPill` and an accent series line under the title | Web (22 Nov ruling): no pill; kind icon on the cover, `Vol. N` plate, headphones badge, bar/check. *v1 called this done. It isn't* |
| Video card | `VideoItem` does not parse `video_streams[].height` or `direct_play`, which the server's video JSON has | Needed for the `1080p · Direct Play` strip |
| Music card | `AudioTrack` already has `codec`/`container` | `FLAC` strip; no FLAC chip |
| Filters | `/api/android/v1/books` dispatches to the same `apiBooks`, so `?status=` and `?sort=recent` already work with Bearer auth | v1 pointed at `/api/books`, the browser namespace |
| Collections / Sources | Both are top-level destinations | Web: Collections is a "Show" option in Library's view menu. Sources has no web equivalent |
| Settings | `PillTabs` over 7 device categories | Web: a card list (icon, label, one-line description) → sub-page. Server-admin pages stay on the web |
| AI | `HermesChatScreen`, administrator-paired devices only, name from the server | Header carries the name only, no subtitle (ruling) |
| Notes | Vault library, labelled "Wiki" | Web calls it Notes |

Constraints that bind every step: 1,432 `@Test` across 407 files. `MobileShellNavigationTest` (3 tests) and
`MobileLibraryRailTest` (1) pin today's shell. Robolectric 4.15.1 + Compose BOM are already test dependencies; there is no
screenshot tool. CI already fails on stale generated tokens (`npm run tokens:check`) and runs `tokens:contrast`. Kotlin
files have a 550-line budget, and `LibraryViewModel.kt` is at it now. `minSdk` 26, so variable fonts work.

## Calls I made (correct any of them)

1. **Start destination becomes Library**, as on the web (plan §5.1). Back from any tab → Library → exit.
2. **Home becomes Discover:** renamed, restyled as rails, with Recently added. The parked row stays, because dropping a
   feature needs your say.
3. **Collections → Library's view menu**, as on the web. **Sources → a Settings card** ("where content comes from" is
   configuration). Hidden-destination preferences keep working.
4. **Settings** uses the web's card list with the app's own categories, plus a **Server** card (URL, connection, account,
   sign out). No server-admin pages in the app.
5. **New installs default to Tide.** A stored choice is never changed. The app keeps "Follow device", which the web lacks;
   on a phone, following the system setting is expected.
6. **Fonts:** bundle Source Sans + Newsreader as variable TTFs converted from the web's own files (29 KB + 58 KB woff2;
   expect a few hundred KB as TTF). TV keeps `TvTypography`.
7. **Icons:** the glyphs the web shows (dock, header, card badges, player) come from the same lucide set, as vector
   drawables (ISC licence, noted in About). Other screens switch when they are restyled. Material icons go once the last
   one is gone.

## Steps, in your priority order (dock → settings → pills → cards → theme)

Each step is one commit with screenshots. Each step's preview build goes to your phone (see Delivery).

**0. Foundations.**
- `scripts/gen-tokens.mjs` also emits sizes (`space`, `radius`, `fontSize` in sp, `chrome`) into Kotlin; `tokens:check`
  covers it automatically.
- `ui/theme/Type.kt`: the phone `Typography` from tokens + bundled fonts.
- New package `ui/kit/`, with names matching `web/src/ui`: `Dock`, `PillRow`, `FilterChips`, `BookCard`, `VideoCard`,
  `MusicCard`, `Card`/`SettingsRow`, `ScreenHeader` (title hidden visually, kept as a semantics heading), `EmptyState`,
  `ErrorState`. `design/components.md` maps each one to its web primitive.
- Law: `ui/kit/` holds no literal dp, sp or colour. A JVM test scans that directory; screens catch up by being rebuilt on
  the kit, never by a blanket rule that would fail 900 lines on day one.
- Roborazzi on the existing Robolectric: goldens per kit component × {Tide dark, Ember light, E-ink} × font scale {1.0,
  2.0}. Record through `scripts/android.sh`; verify inside the normal unit run.
- *Done:* the kit gallery goldens, looked at beside `/__gallery` at 390px; `tokens:check` green.

**1. Shell + dock.**
- `MobileShellDestination` becomes `Library, Discover, Ai, Notes, Settings`, with Collections/Sources as sub-routes.
  Rewrite the shell tests first (RED), then the shell.
- Dock: 54dp (`chrome.dockHeightPhone`), icon over label, flat, sitting on the navigation-bar inset. It hides while the
  keyboard is open. The mini player sits on it, and only while something plays.
- AI appears only when the chat entry exists (administrator + module), so other accounts get a four-place dock.
- Notes opens the vault library. With no vault: one muted line saying how to add one on the server.
- The library dropdown retires; its job moves to the pill row (step 3). The ≥840dp drawer takes the web sidebar's
  anatomy (196dp, same places).
- *Done:* screenshots at compact and 840dp; tests for the 4- and 5-place docks and the back order.

**2. Settings.**
- Card list → sub-screens: Server, Appearance (four swatches + mode), Libraries (visibility), Downloads, Reading, Playback,
  Privacy, Sources, About.
- *Done:* one screenshot per sub-screen; existing settings tests green.

**3. Library header.** *(built; preview 3)*
- Pill row = the libraries, each with its Lucide kind glyph (`libraryGlyphId`, the web's `libraryIcon` rule: id patterns first, then
  kind). A notes vault has no pill; the dock holds Notes. The chosen pill scrolls into view and the row fades at the edge that has
  more behind it.
- Under it: status chips at the left (`All · In Progress · Unread`), the screen's own tools at the right (search, view menu / layout).
  This is the web as shipped; the plan's `⋯` at the end of the pill row was not what the web does.
- No visible title or count. No AI button in the header: the dock has AI.
- Chips set `?status=` on `/api/android/v1/books` (the server already filters there, totals and paging included). They belong to the
  plain list of books, online only: a grouped view, the downloaded list and an open book have none. A library or a grouping change
  starts at All; the choice is not saved. Empty state: `No books in progress.` + `Show all`.
- On a wide screen the chips stay while a book is open (the list is still beside it); on a phone the open book takes their place.
- Sources draws its own heading and back arrow, so the shell gives it no title row; only Collections gets one.
- **Calls made, correct any:** (1) a phone with no saved view opens a library on *All books* (web default), not Series; a saved
  choice is kept, and the television keeps Series. Chips only show on the plain list, so on a phone that saved Series they appear after
  View options → All books. (2) The view menu's "Only books in progress" is gone: it is the chip now. The chip orders by the chosen
  order (title / author / recently added), not by last read as the old Continue list did. (3) Collections is one tap from the view
  menu ("Group by" row). (4) Music keeps its own controls row for now (no tools row above it). (5) The old drop-down is gone from the
  Library, Settings and Collections; Discover and the chat still draw it until step 5. Collections gets the shell's title row.
- **Measured against the web at 390px** (headless Chrome on `/next/library`): band 80px (pills 24 at y16, 8 gap, chips 28 at y50,
  tools 32), covers start at y96. Here every row is a 44dp touch target, so the band is **88dp**; the visuals are the web's sizes.
  The covers start at 108dp, not 96: the cover grid still has its own 20dp padding (the header's gutter is 16), which step 4 fixes.
- *Done:* `LibraryHeaderTest` (geometry, chips, tools, offline, font 2x) + goldens, `LibraryHeaderFrameTest` (the slot plumbing),
  `BookStatusFilterTest` / `LibraryStatusFilterTest` (the request carries `status`, paging keeps it, a library change drops it).

**4. Cards.** *(built; preview 4)*
- The card is the web's: page-surface fill, hairline line, radius 12, poster inset at radius 8, padded text block.
- Book: `CardTagPill` and the series text line are gone; the kind glyph sits top-left on the artwork, the `Vol. N` plate and a
  headphones mark top-right, a thin accent bar along the foot while reading (no "42% read" words, as on the web) and a green tick
  when read. The percentage label went with the pill: the bar is the only reading chrome.
- The Android videos route already forwards the probe (`video_streams[]`, `direct_play` are embedded in the web's view); the client
  now reads them, and the card prints `1080p · Direct Play` on a scrim with the progress bar under it. No probe, no strip.
- Music: square art, name and one muted line, no badge — a group has no position and no single format. **The plan's `FLAC` strip is
  not built: the web's strip prints a track's `container`, which an album group does not carry, and inventing one would be a claim
  about every track in it.** Kevin's ruling also removed the FLAC pill from the mock-ups.
- Equal text heights come from two title lines and one subtitle line, not a fixed height, so they hold at every font scale.
- *Done:* `CardGoldenTest` (three families, Tide dark), `BookCardTextTest` (plate, bar), `VideoFormatLabelTest` (the ladder),
  `VideoStreamsParseTest` (the parse against the real JSON).

**5. Discover, players, AI.** *(Discover built; preview 5. Players and AI still to do.)*
- Discover is four rails of the shelf's own cards, as the web: Continue reading, Continue listening, Continue watching, and
  **Recently added** from `/books?sort=recent` (first browsable library). An empty rail is not drawn; the screen's empty state
  covers "nothing at all". The old mixed "Jump back in" list is gone with `dashboardJumpBackIn`.
- Removal from Discover stays behind a long press ("Remove … from Discover") on any rail card, never a visible button.
- Discover no longer draws the library drop-down: the dock switches places, the library's pills switch shelves, Settings has
  the Sources page. `DashboardScreen` lost six parameters with it.
- Still to do in this step: Now Playing (`FullPlayer.kt`) to sheet 2; mini player to sheet 6 (`chrome.playerMiniHeight`);
  `HermesChatScreen`: the name only in the header, composer `+`/mic only where a backend already exists.

**6. Notes + reader sheet.** *(built; preview 7)*
- "Wiki" → "Notes" in every label: the vault kind reads "Notes", the editor's button is "Note link", and the missing-note
  dialog says "This note link does not exist yet".
- Reader settings carry the web's three tabs. **Typography** holds the font and font size; **Display & theme** holds paging,
  tap zones, theme, sharper text, reading progress and status icons. **Narration** appears only for a book that can be read
  aloud, and carries the same speed, sleep-timer and voice settings as the read-aloud bar's menu, set out as rows; the bar
  keeps its play button and menu, so pausing never needs the sheet, and a book without narration has no Narration tab at all
  rather than an empty one.

**7. Theme pass.** *(built; preview 8)*
- One sheet per palette and mode — Ember, Tide, Magenta Cream and E-ink, each light and dark — carrying the book card with
  its marks, the status chips and a settings card. Eight goldens under `palette-*`; the four with the most contrast risk
  (Ember light, Magenta light, E-ink light and dark) were looked at, and two faults were fixed from that look: the settings
  card's label was clipped, and the E-ink plate for the marks was a brown that would print mid-grey.
- E-ink: the artwork's plates (kind glyph, Vol. N, headphones) are black on every ground, as the web's `--elev-rgb` is; the
  mini player and the opening banner lose their shadow; reduce-motion already defaults on for e-ink devices, so nothing glides.
- The faint card and chip borders in the light palettes are the web's own `line` token (about 1.4:1) and are left as parity,
  not as a defect to fix in one place.

**8. TV check + release.** *(built)*
- TV: all 172 TV unit tests pass with the phone's theme and kit changes in place; `TvTypography` and `asCinema()` are untouched.
- About: a Settings card opens a page with the app version and three notices — Lucide icons (ISC), Source Sans 3 and Newsreader
  (SIL OFL 1.1). The licence texts ship in `res/raw` and expand on the page, so a copy of the app carries them; a test asserts
  the ISC permission text is really read from the bundle, not just the title.
- Changelog: the android entry for 0.2.0 describes what a person will see. (The Go test compares the notes to the marshalled
  payload, so the copy avoids characters the JSON encoder escapes.)
- The release itself — tag, push, image, deploy — is run with `scripts/publish-public.sh --tag 0.2.0` and then a container
  rebuild; it waits for the owner's word, as every release does.

## Delivery: how each step reaches your phone

`versionCode` is `(M·10000 + m·100 + p)·100`, so two digits are spare. Add a `-PmochilPreview=N` Gradle property:
code + N, name `0.2.0-previewN`. A preview then installs over the current app without touching `VERSION`, and the next
real release (`0.2.1` = 20100) installs over every preview. Build through `scripts/android.sh` so it is signed with the
installed app's key. Check with `apksigner verify --print-certs` before sending the APK here on Telegram.

## Review focus (the failure modes no step's happy path exercises)

1. **Font scale 2.0:** fixed-height dock and pills clip labels. Goldens at 2.0; use min-heights, not fixed heights.
2. **Account without chat / no vault / server unreachable:** no dead tab, no blank screen. Each gets its one-line
   state plus the one action.
3. **TV regression:** `Theme.kt` and kit edits reach TV through `MochilTheme`. Keep `TvTypography`; TV tests in every
   step's gate.
4. **Process death and rotation** keep the tab, the shelf and the scroll (`rememberSaveable`, as the shell does now).
5. **Gesture navigation and keyboard:** the dock respects the navigation-bar inset and never covers an input.

## Gates (every step)

`scripts/android.sh testDirectDebugUnitTest testStoreDebugUnitTest assembleDirectOptimized assembleStoreOptimized
lintDirectOptimized lintStoreOptimized`, plus `./scripts/check-module-sizes.sh` and `npm run tokens:check` from the repo root (not `web/`). Never
run Gradle beside the frontend suite. `./gradlew --stop` after the chain.

## Left to the builder

Exact component APIs, how goldens are stored, lucide → vector conversion tooling, file splits needed to stay under 550
lines, empty-state copy beyond the examples above.

## Estimate

Step 0 ≈ 3–4 days. Steps 1–4 ≈ 1.5–2 weeks. Steps 5–8 ≈ 1–1.5 weeks. **About 3–4 weeks in all**, rather than v1's 2–3:
v1 had not seen that sizes, type and fonts were untokenised and that no dock exists yet.
