# Visual identity: why it reads flat, and three directions

## Diagnosis

Three separate colour systems exist today, and all three are monotone:

- web dark: `--bg:#171513 --surface:#211e1b --raised:#2a2622 --accent:#f09a72` (warm brown-black, one accent)
- web light: `--bg:#f5efe6 --surface:#fffaf2 --accent:#b34c2a`
- Android: `base #0C0D12 card #171921 raised #232632` (cool navy-black, one accent) plus a duplicate palette in `reader.css` and `login.css`

So the phone/TV and the web do not even share a hue family, and inside each there is exactly one accent and one flat surface ramp. Every section of the app therefore looks identical: same background, same card, same accent, only the text changes. That is the "soulless" feeling — not a lack of colour, but an absence of *hierarchy between areas* and of any colour that comes from the content.

Plex solves this with three separate devices, and they are what the app is missing:

1. **A per-section hue.** Browse, video, music, podcasts each get their own accent, used for the section's header, its focused state and its progress bar. The user always knows where they are without reading a title.
2. **Artwork-driven colour.** The hero/detail backdrop is a gradient sampled from the poster, so the page takes its colour from the content rather than a fixed grey.
3. **Value range.** Not one surface: a near-black page, a lifted card, a raised focus ring, plus a type scale with real weight steps. Depth comes from contrast before colour.

## Three directions

**A. Warm cinema (recommended first step).** Keep the warm brown-black base exactly as it is. Add four section accents and poster gradients. Lowest risk: nothing existing moves, the app simply gains area identity. Amber books, violet video, teal music, magenta podcasts.

**B. Plex charcoal.** Neutral near-black (`#0B0B0D`) with a warm amber brand accent and strong artwork tinting. The most Plex-like and the most dramatic; also the biggest change, because every card and surface value moves.

**C. Two-tone editorial.** Near-black plus cream, one action accent and one metadata accent, depth from spacing and weight rather than hue variety. The most restrained; least likely to feel "boring" only if typography improves at the same time.

## Shared foundation, needed by all three

1. One token file per platform instead of four copies; `reader.css`/`login.css` import the same values.
2. Section accents as tokens (`--accent-books`, `--accent-video`, …) with a `data-section` attribute on the page root; default stays the current accent.
3. An e-ink branch that maps all accents to the neutral text colour, so nothing regresses on e-ink panels.
4. Contrast checked per accent against surface *and* the raised focus state (AA at the sizes used), the way `MediaKindContrastTest` already does for kind icons on Android.

Order of work: tokens → section accents on web → same on phone/TV → poster gradients last, because they need a sampler and a cache.

## Correction found while starting: section accents belong to the palette layer

A first attempt added one global section-accent set to `app.css` and switched it from the library
menu. Reverted, because the app already has **ten palettes** in `theme-tokens.css` (bobobooks, dusk,
eink, ember, manjaro, material, rosewood, tide, twilight, ubuntu), each defining its own `--accent`
for dark and light — twenty values. A global set would override whichever palette is selected; the
live instance runs one whose accent is `#5a47c2`, so the first thing that happened was the app
ignoring the chosen palette.

Correct layer: every palette owns its own section accents, harmonised with that palette's hue — warm
palettes get warm-violet/teal/rose siblings, cool palettes get cool versions. Then "warm cinema"
means: within each palette, books keep the palette accent and video/music/podcasts take siblings,
instead of adding a second competing colour system.

Implementation order that follows from this:
1. Add `--accent-video`, `--accent-music`, `--accent-podcast`, `--accent-comics` to all ten palettes,
   dark and light, derived per palette (not one global set).
2. `eink` maps every one of them to `--text`.
3. Set `data-section` from the shelf the reader is browsing; the tokens then apply themselves.
4. Contrast-check every derived accent against its own palette surface, the way
   `MediaKindContrastTest` does on Android — this is the step that catches a pretty-but-unreadable hue.
5. Poster gradients last, since they need a sampler plus a cache.

## Should the look be unified? Yes — unify roles, prune values

The maintenance tax is not "too many palettes" by itself; it is that **each surface keeps its own
private list of tokens**. One visual change today is four edits in four places: `app.css` (dark),
`app.css` (light), `reader.css`/`login.css` (duplicates), `theme-tokens.css` (ten palettes x2), and
`Theme.kt` (palette literals + `asCinema` overrides). That is why small tweaks feel expensive, and why
the three surfaces drifted into different hue families in the first place.

**Unify the roles, not the values.** One semantic contract, twelve roles:

`bg · surface · raised · line · text · muted · accent · accent-ink · wash · accent-video ·
accent-music · accent-podcast · accent-comics`

Every component names a role and never a hex. Each platform then needs only a *mapping* from the
contract to its platform type (CSS custom properties, Compose `ColorScheme`, Swift/other later), and
one palette becomes one row of thirteen values instead of a hand-written block in four languages.

**Prune the palettes.** Ten palettes is the real tax: each one multiplies every future contrast check,
section accent, e-ink branch and screenshot review. Long run I would keep four — bobobooks (warm
default), one cool (twilight and tide merged), e-ink, and the system/Material dynamic one for people
who want OS colours. Fewer, better-tuned palettes read as a designed product; ten near-identical ones
read as a settings page.

**What does NOT get unified.** Layout density and type scale should stay per-surface: a 10-foot UI and
a phone held at 40cm genuinely need different spacing and type. Unify tokens and primitives; diverge
on density.

## Design choices that age well

1. **Roles over raw colours** — the single highest-leverage rule. It is what makes a palette swap a
   data change rather than a code change.
2. **Colour that comes from content**: per-section accents plus an artwork-derived wash. Content
   colours never go stale the way a hand-picked accent does.
3. **Depth from value and type, not borders and shadows.** Shadows are the thing that breaks on e-ink
   and smears on low-end panels; a value step costs nothing anywhere.
4. **A spacing scale as tokens** (4/8/12/16/24/32). Most "soulless" feedback is rhythm, not hue — the
   phone currently uses five different gutters (12/14/16/20/24dp), which reads as accidental.
5. **One type ramp per surface, five or six steps, no continuum.** The TV just got one; the phone and
   web still inherit defaults.
6. **One motion spec** (duration + easing) with the reduce-motion branch inside the primitive, so a
   call site cannot forget it.
7. **Contrast as a test, not a review.** `MediaKindContrastTest` already does this on Android; the
   palette work in flight adds the web equivalent. A pretty hex that fails AA should not be able to
   merge.
8. **Four screenshot checks per theme** (home, library grid, detail, player) as a repeatable smoke, so
   regressions are seen rather than felt.

## Order of work

1. Write the thirteen-role contract down once (this doc) and map it per platform.
2. Prune to four palettes; every remaining palette gets the full role set, verified by contrast test.
3. Section accents wired through `data-section` on web, `MediaKindStyle` on Android.
4. Artwork wash from the loaded image (TV first, phone after, web last).
5. Rebuild TV cards/focus/rail and phone gutters on the shared roles.

## The theme set: five BoboBooks-original palettes, three of them mode-agnostic

Dropping the OS-named themes (ubuntu, manjaro, material) is right — they are borrowed brands, and
they were never tuned for this app. Replacing ten near-variants with five deliberate ones.

**Mode-agnostic is a mechanism, not a vibe.** Today `data-theme=light` always overrides, so every
palette must be authored twice. A theme that simply has *no light block* keeps its values whichever
mode the system reports — that is exactly the Kavita behaviour. So a palette declares one look, and
`data-theme` only matters for themes that choose to offer both.

Every value below was contrast-computed, not eyeballed (ratios are against the theme's own surface /
background):

**Espresso** — warm near-black, amber. The current default, mode-agnostic (dark only).
`bg #171513 · surface #211E1B · raised #2A2622 · line #3A342E · text #F4EEE6 (14.4) · muted #B8AEA3 (7.6) · accent #F09A72 (7.6) · ink #2A1510 (7.9) · wash #6B4A38`

**Parchment** — warm light, burnt sienna. Mode-agnostic (light only), for daylight reading.
`bg #F4EDE3 · surface #FFFBF4 · raised #EADFD1 · line #D8C9B8 · text #221C16 (16.3) · muted #6A5E52 (6.1) · accent #9C4522 (6.2) · ink #FFF8F2 (6.1) · wash #E0C6AE`

**Kiln** — mid-tone charcoal with copper. Mode-agnostic, the "fits both" theme: not black, not white,
so switching OS mode changes nothing.
`bg #26262B · surface #303037 · raised #3A3A43 · line #4A4A55 · text #EDE7DE (10.7) · muted #B0A79B (5.5) · accent #E0A458 (6.0) · ink #241C12 (7.7) · wash #8A6440`

**Nocturne** — cool ink blue with violet. Mode-agnostic, for people who want cool rather than warm.
`bg #14161D · surface #1C1F28 · raised #252934 · line #333846 · text #E9ECF5 (13.9) · muted #A6AEC2 (7.4) · accent #A99BFF (6.9) · ink #16121F (7.7) · wash #4A3F7A`

**Paper** — flat high-contrast, replaces the e-ink palette and doubles as a no-colour light theme.
`bg #F7F7F5 · surface #FFFFFF · raised #EDEDE9 · line #C9C9C3 · text #1A1A18 (17.4) · muted #5D5D57 (6.6) · accent = ink #1A1A18 · wash #DADAD4`

Every foreground clears AA (>=4.5) with room; muted never drops below 5.4 anywhere.

**One consequence to design for deliberately:** surface-vs-background contrast lands at 1.07-1.21 in
all five. That is intentional calm, not an oversight — but it means a card can never be defined by its
fill alone. Cards get a 1px `line` border and a value step on hover/focus; that is what makes a poster
wall read as objects instead of a spreadsheet, and it is the same fix the TV needs (its cards are
1.11:1 today with no border at all).

## TV show detail: three defects Kevin sees on the real set (2026-11-13)

Reported with a photo: repeated episode text on the right, episode tiles cut off, and the screen wobbling while moving around. All three are in `android/.../ui/TvShowDetail.kt`.

**1. Two long synopses side by side.** `:113` renders `show.overview` clamped to three lines under the title, and `:155-159` renders `focusedEpisode?.overview` in a `fillMaxWidth(.42f)` box beside the rail. They are different texts, but both are multi-line synopses in the same weight and colour, so on screen they read as one paragraph printed twice — and the right-hand one is clipped because the row's total width exceeds what the parent's `end = 44.dp` padding leaves.
Smallest fix: drop the right-hand box and put the focused episode's synopsis in the space the show overview already uses, or hand it to the focus detail line that already exists. One synopsis on screen at a time is the rule.

**2. Episode tiles clip their own text.** `TvMediaCard` is `Box(Modifier.width(230.dp))` with a fixed row height, and the card draws its title and `S1 · E2 · 24 min` inside that fixed box. My `TvTypography` change raised `titleSmall` to 18sp and `bodySmall` to 15sp, so a two-line title plus the label no longer fits and is cut at the card's edge. This is a regression from the type scale, not a pre-existing bug.
Smallest fix: let the card's text area size to its content (the artwork keeps its ratio), or clamp the landscape title to one line with the label beneath. Do not shrink the type back — the type was the point.

**3. The row wobbles as focus moves.** Cards animate a 1.06f focus scale and a `.graphicsLayer` alpha inside a `LazyRow` that is `weight(1f)` of a `Row`; every focus change re-measures the weighted parent, so the shelf shifts horizontally while you browse. The neighbouring-synopsis box changing size adds to it.
Smallest fix: draw the focus scale and halo in a `graphicsLayer` that does not affect measurement (already partly true) and give the trailing box a fixed width so it cannot push the rail; then confirm with the emulator.

**Verification is possible here.** `~/start-android.sh` boots a headless AVD (`AI_Phone`, `-no-window`, GPU swiftshader, 2400s timeout) and `adb exec-out screencap` captures what it draws — so these three can be fixed against real pixels instead of reasoning. That is the right way to do "careful fixing" here, and it is why they were recorded rather than patched blind at the end of a session.
