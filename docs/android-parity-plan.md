# Android parity, round 2: the web's December changes and the themes

**Status: SHIPPED — every step landed in 0.2.13; the Jellyfin source followed in 0.3.0. Kept as the record of what the round
was for rather than a live plan.**
Starts when the web is settled (Kevin's ruling: the web is finished before APK work resumes). Round 1 is
`docs/android-ui-plan.md`. Its steps 0–4 and 6–8 shipped with 0.2.0, step 5 is half done, and this plan builds on that
work rather than redoing it. Visual spec: the web app as served at `/`, plus the mock-ups. Same rules as round 1: one
commit per step, each step's preview build on the phone, nothing called done without its goldens and gates.

## What moved on the web since round 1

| Web change (commit) | Android today | Gap |
|---|---|---|
| Seven palettes: Ember (`mochil`), Deep Teal/Tide (`kiln`), Magenta Cream, **Dusk**, **Mocha** (dark only), **Latte** (light only), E-ink (`22c42545`, `36012617`, `6beb8078`) | `AppPalette` is a hand-written enum of four (`AppThemePreferences.kt:7`), switched by hand in `Theme.kt:124` and `:178`. `GeneratedTokens.kt` already holds Dusk, Mocha and Latte, but nothing reads them | Three palettes missing. Adding one on the web still needs a Kotlin edit |
| Default palette is **Dusk** (`appconfig.DefaultTheme`) | New installs default to Ember (`AppThemeSelection`) | Default differs |
| The theme belongs to the **account**, stored on the server in `<cache>/theme.json`, so it survives a container rebuild (`e2a4abc0`) | Stored in SharedPreferences only. A phone and a browser on the same account disagree | No endpoint in `/api/android/v1/` |
| A single-mode palette ignores the mode (`appconfig.ThemeModes`) | Mode is always Device/Light/Dark | The app would ask Latte for a dark scheme that does not exist |
| Sign-in page follows the palette (`e2a4abc0`, `29be74ed`) | `LoginScreen.kt` (184 lines) uses no spacing tokens | Restyle |
| Shelf header: one **counted** status tab row, an always-on search field, one browse/layout menu (`fb991f3b`) | Status chips without counts; search sits behind an icon in the tools (`LibraryHeader.kt:27`) | Counts and the visible field |
| Settings: four named sections of destination rows, About as a footer row (`5a01c576`, `62ac4877`) | One flat list of nine cards (`SettingsCategories.kt`) | Grouping |
| Card titles in the reading face, author line aligned (`256a1e9f`); Discover rails use the grid's card size (`24ae63d9`) | Titles in Source Sans (`Type.kt:33`); the display face is only used for large headings | Card type and rail sizing |
| Cat mark | Launcher icons already updated in `6beb8078` | None |
| 44px touch areas on chips and menus (`c89e321d`) | Already 44dp since round 1 | None |

Still open from round 1, step 5: the mini player does not read `chrome.playerMiniHeight` (no reference in
`MiniPlayer.kt`), and the AI header's name-only treatment has not been checked against the web since then. The Now
Playing transport landed in `cbb0ce0c`.

## Decisions

**D1. What syncs: the palette or the whole theme.**
*Recommendation:* sync the **palette** through the account. Keep the **mode** per device, defaulting to "Follow
device". A phone that follows its system's dark mode at night is expected behaviour, and a browser on a desk that chose
Light should not override it.
*Exceptions:*
- An e-ink device keeps its E-ink palette until someone picks another one on that device. A Boox should not turn into
  Dusk because a browser chose it.
- No-server mode (`LocalFirstApp`) has no account, so it stays local.

*Cost:* the web stores a mode as well, so "theme" means slightly different things on the two surfaces. The other
option, syncing both, is simpler but takes "Follow device" away from phones.

**D2. Existing installs.**
*Recommendation:* a stored choice is never changed, as in round 1. New installs, and phones that never chose a palette,
take the **account's** palette, which is Dusk by default. *Cost:* none beyond the migration test.

**D3. Settings grouping.**
*Recommendation:* use the web's section anatomy with the app's own rows:
- **Look and feel**: Appearance, Reading, Playback.
- **Content**: Libraries, Sources, Downloads.
- **This device**: Privacy.
- **Server**: Server.
- **About** as a footer row.

Server-admin pages stay on the web. *Cost:* settings tests and goldens get re-recorded, with no behaviour change.

## Steps

**A. Palettes come from the generator.** *(app only)*
- `gen-tokens.mjs` emits, from `canonicalThemes`:
  - a `Palettes` table holding id, label, the modes each palette defines and its `GeneratedTokens` object;
  - the `legacyPaletteMap` as a Kotlin map.

  `tokens:check` then fails whenever the two sides drift.
- `AppPalette` becomes a value keyed by the web's id (`dusk`, `mochil`, …). Nothing chooses palettes in a hand-written
  `when` any more.
- Stored values migrate: the old enum names map to their web ids (Ember→`mochil`, Tide→`kiln`,
  MagentaCream→`magenta-cream`, EInk→`eink`), and the existing `legacyPaletteName` path is kept.
- A single-mode palette resolves to its one mode regardless of the mode setting. TV asks every palette for its dark
  scheme (`Theme.kt:102`); for Latte it gets the light scheme, which `asCinema()` already darkens (`Theme.kt:138`). A
  test pins that.
- *Done:*
  - `PaletteTableTest`: every canonical id resolves, every legacy name resolves, and the single-mode rule holds.
  - The TV Latte test.
  - `tokens:check` green.

**B. The theme endpoint.** *(server)*
- `GET`/`PUT /api/android/v1/theme`, in the device namespace and Bearer-gated, as AGENTS.md requires.
  `androidDeviceAPI` already puts the account's identity on the request (`android_devices.go:498`), so the route calls
  the same `themeStore` as `apiTheme`: one store, two doors.
- The response carries `palette`, `mode`, `label`, `default` and the palette's `modes`, so a newer server can offer a
  palette an older app does not know. The app shows only the ones it has tokens for.
- *Done:* Go tests showing that a device `PUT` is what that account's browser `GET` returns, that another account is
  unaffected, that an unknown palette gets 400, and that a missing token gets 401.

**C. The app follows the account.**
- On sign-in and on each foreground, the app fetches the theme. If D1 is adopted, the palette syncs and the mode stays
  local.
- A pick in Appearance is applied at once, saved locally, and `PUT` to the server. When offline, the last pick is sent on
  the next successful fetch, and the server's answer does not overwrite a pick that has not been sent yet.
- The e-ink and no-server exceptions from D1 apply.
- *Done:* view-model tests covering a server change, an offline pick, an unsent pick racing a fetch, an e-ink device and
  no-server mode.

**D. Appearance screen.**
- Seven swatches drawn from the table. The mode control is shown only for palettes that have two modes, which is the
  web's rule.
- Goldens for every palette in each mode it has: twelve schemes in total. These replace round 1's eight `palette-*`
  goldens.
- *Done:* the twelve goldens, looked at, with the low-contrast ones checked first (Latte, Ember light, E-ink).

**E. Sign-in screen.** The web's sign-in card, built on the kit and following the palette. *Done:* goldens in Dusk dark
and Latte, plus the existing login tests.

**F. Shelf header.**
- The status tabs show counts, using the same `limit=1` + `X-Total-Count` call as the web; `/api/android/v1/books`
  dispatches to the same handler. An unknown count is left out rather than shown as zero.
- Search stays an icon that expands into the field (owner's ruling: it need not always be visible); the header keeps that behaviour.
- *Done:* `LibraryHeaderTest` extended for counts and the collapsed/expanded search, and goldens at font scale 1.0 and 2.0.

**G. Settings sections.** The grouping from D3. *Done:* the settings goldens and the existing tests green.

**H. Cards and Discover.**
- Card titles use the reading face.
- The author line is aligned the way the web aligns it.
- Discover rails use the grid's card width.
- *Done:* `CardGoldenTest` re-recorded, plus one Discover golden.
  - The three card families (book, music album, video) share one `MochilType.cardTitle` / `.cardAuthor` in
    `ui/theme/Type.kt`, which is the web's `.title` (14/500, leading 1.25, −0.01em) and `.author` (11.5/1.5) from
    `web/src/ui/BookCard.module.css`. Titles hold two lines and authors one, so baselines line up across a row.
  - The grid's numbers are now single-sourced in `PublicationItems.kt` (`MOBILE_GRID_CARD`, `MOBILE_GRID_GAP`,
    `MOBILE_GRID_PADDING`) and `railCardWidth(available)` is GridCells.Adaptive's own arithmetic less one gutter and
    a 16dp peek, so `DashboardRail` cannot drift from `BookGrid` the way a hardcoded 148dp did.

**I. Round-1 leftovers.**
- The mini player's height comes from `chrome.playerMiniHeight`.
- The AI header is checked against the web.
- *Done:* the bar is `MochilChrome.playerMiniHeight` (96dp, already pinned by `GeneratedDimensTest`) with the
  progress line as the first 4dp and the controls centred in what is left; the chat screen's heading is `AI`, as
  `web/src/features/lyana/screens/LyanaScreen.tsx` and `docs/rewrite-progress.md` rule, with the configured name kept
  for the copy.

## Not in this plan

- TV layout. TV keeps `asCinema()` and `TvTypography` on top of whichever palette is chosen. Its 172 tests run in every
  step's gate, and step A adds the Latte case.
- The web's open UI questions: the sidebar showing two active items, the FLAC badge on every music card, and a single
  "Continue listening" card. They are decided on the web first, then copied here. That is why this plan waits for the
  web.

## Order and delivery

Order: A → B → C → D first, because the themes are the visible headline and A–C carry the risk. Then E, F, G, H and I,
each small and independent.

B is server code. It ships with the next server build, and an app without C simply never calls it. C has to handle an
older server that answers 404 by keeping the local choice.

Previews use `-PmochilPreview=N` as in round 1, built through `scripts/android.sh` and signed with the release key. One
release at the end, once Kevin has looked at it: both version files bumped (`android_distribution.go` and
`build.gradle.kts`), the changelog written for a stranger, and `scripts/check-android-apk.sh` run after deploy.

## Gates (every step)

`scripts/android.sh testDirectDebugUnitTest testStoreDebugUnitTest assembleDirectOptimized assembleStoreOptimized
lintDirectOptimized lintStoreOptimized`, plus `npm run tokens:check` and `./scripts/check-module-sizes.sh` from the repo
root. Step B adds `go test -race ./internal/web/`, run with `static/next` moved aside. Never run Gradle at the same time
as the frontend suite.

## Estimate

| Steps | Estimate |
|---|---|
| A + B + C | 3–4 days, with C's offline and race handling as the largest part |
| D | 1 day |
| E–I | 3–4 days |

**About 1.5–2 weeks in all.**
