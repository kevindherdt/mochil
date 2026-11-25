# Android phone UI, steps 0–1: foundations + dock (implementation plan)

Spec: `docs/android-ui-plan.md` (approved 25 Nov 2026). Web reference: `web/src/shell/{Dock,AppShell,places}.tsx`,
`web/src/shell/*.module.css`. Gradle only via `scripts/android.sh`; never beside the frontend suite.

## Changes to the approved plan (decided while reading the code)

- **No Roborazzi.** A ~40-line golden helper on `captureToImage()` does the same job with no new dependency and no
  AGP-9 plugin risk. `-PrecordGoldens=true` rewrites, normal runs verify.
- **The kit grows with the steps.** Step 0 builds only what step 1 needs (`Dock`, icons, dims, type). `PillRow`,
  `BookCard` and the rest arrive with steps 3–4, so each is built beside the screen that proves it.
- **The library dropdown stays until step 3.** Dropping it in step 1 would leave no way to switch libraries.
- **The ≥840dp drawer is only renamed in this pass** (Home → Discover, Notes entry). Its restyle to the web sidebar is
  step 1b.
- **AI is a launcher, not a destination.** The chat is its own activity (`HermesChatActivity`), so the AI tab starts it
  and never shows as active.

## Global constraints

- `design/tokens.json` is the only source of sizes: `space`, `radius`, `fontSize`, `chrome`. Dock: 54dp
  (`chrome.dockHeightPhone`), glyph 17dp / stroke 1.8, label `fontSize.11` (11.5sp), gap `space.4`, min touch 44dp,
  background `surface`, flat (no top border). Active: glyph = accent, label = text. Inactive: muted.
- Dock order and labels: `Library · Discover · AI · Notes · Settings`. AI only when `LocalHermesChatEntry` exists.
- `ui/kit/` holds no literal dp, sp or colour (enforced by a test). TV keeps `TvTypography`.
- Dock hides while the keyboard is open, takes the navigation-bar inset, and grows with font scale (min-height).
- Back from any tab goes to Library; Back on Library leaves the app.

## Tasks (each: RED test → GREEN → commit)

1. **Dims.** `gen-tokens.mjs` emits `ui/theme/GeneratedDimens.kt`: `MochilSpace.s4…s48`, `MochilRadius.r4…r28 + pill`,
   `MochilFontSize.s10…s30` (sp, 11 → 11.5, 12 → 12.5), `MochilChrome.*` (dp). Test: `GeneratedDimensTest`; gate
   `npm run tokens:check`.
2. **Type.** `res/font/source_sans.ttf`, `newsreader.ttf` (variable, converted from `web/src/assets/*.woff2`);
   `ui/theme/Type.kt: fun mochilTypography(): Typography` (UI = Source Sans, headings = Newsreader); `MochilTheme`
   uses it unless `cinema`. Test: `MochilTypographyTest` (sizes from the token scale, display family on headings, TV
   typography unchanged).
3. **Icons.** `scripts/gen-lucide-kt.mjs` → `ui/kit/LucideIcons.kt` (BookOpen, Compass, Sparkles, NotebookText,
   Settings) as stroke `ImageVector`s. Test: `LucideIconsTest` (24×24 viewport, stroke 2, paths present).
4. **Dock.** `ui/kit/Dock.kt`: `DockPlace(id, label, icon)`, `Dock(places, activeId, onSelect, modifier)`. Test
   `DockTest` (labels, selected semantics, click, 2.0 font scale does not clip, no raw literals) + `Goldens.kt` helper
   + golden per theme.
5. **Shell.** `ui/ShellRoutes.kt` holds the pure rules (`MobileShellDestination`, back target, `dockPlaces`,
   `dockActiveId`, `notesLibrary`, `libraryTabTarget`); `AppShell` wires the dock above the navigation bar below the
   mini player. Tests first: rewritten `MobileShellNavigationTest`, new `ShellRoutesTest`.
6. **Gate + preview.** `-PmochilPreview=N` (code + N, name `x.y.z-previewN`); unit tests both flavours, optimized
   assemble, size/tokens gates; install-verified APK sent to Kevin.

## Review focus

1. Font scale 2.0 clips the dock labels → Task 4 test.
2. Account without chat / without a vault → four-place dock; Notes shows one muted line → Task 5 tests.
3. TV picks up phone typography or dock → Task 2 test; shell dock only in the compact branch.
4. Process death keeps the tab → `rememberSaveable` as today; destination saved by name, so renames are migrated
   (`Home` → `Discover`) with a safe default.
5. Keyboard over a field: dock hidden while the IME is up.
