# Phone shell — the design contract

**The mock-ups are the spec.** `/mnt/data/DEV/app mockups/mochil/mobile mockups/` holds eight sheets, and the
filenames carry rulings that outrank anything written below:

| Sheet | Ruling in the name |
|---|---|
| `1 Library tab and its pills` | the pill row, the heading with its count, the icons beside it |
| `2 music player big` | the expanded player |
| `3 Reader and its settings` | reader chrome + the settings sheet |
| `4 lyana ai look dont take all pills from this tho` | her header and body; **not** every pill in it |
| `5 music library, pretty good except for that flac lossless pill` | music grid; **drop** the `FLAC Lossless` chip |
| `6 settings page and also the small music player look` | settings sections; the mini player |
| `7 tv and music page but dont take the genre showing or ai sorted it takes too much space away` | TV/music grid; **no genre line, no "AI Sorted"** |
| `Gemini_Generated_Image_*` | palette reference: deep teal ground, cyan accent, flat (no gradient) |

Anything implemented before these sheets arrived that contradicts them is void. Specifically:

- **Tag pills are IN.** Cards end with one pill under the author (`Narrated / Whispersync`, `Book & Audiobook`,
  `To Read`, `Light Novel`). The earlier "card = cover, title, subtitle, nothing else" rule is withdrawn.
- **The reading state stays on the cover** as a short scrim (`72% read` + bar), and the pill under the author says
  what the cover cannot. The same word twice is still wrong.
- **Flat ground.** Deep teal `#0b2b2c`, cyan `#38e0c6`, no gradient.
- **No `AI Sorted`, no genre subtitle, no FLAC Lossless chip** — the three the filenames single out as wasting space.
- Pills row, then heading + count with search and the layout switch tight beside it, then the chips, then cards.


## The shell, top to bottom

1. **Pills** — one scrolling row, first thing on the page, no bar above it:
   `Books · Audiobooks · TV & Movies · Music · Manga` and a trailing menu icon.
   ~34px tall, 999px radius, 15px icon + 13px/650 label, 8px gaps, active pill filled with accent.
2. **Heading** — shelf name at 20px semibold (`Books to Read`, `Music Library`, `Sci-Fi & Cyberpunk`),
   second line at 12–13px muted: `12 items · AI Sorted`.
3. **Icons, right of the heading** — search (magnifier), sort/settings (sliders), AI (sparkle, only when
   the AI module is on). ~20px glyphs on 44px targets.
4. **Chips** — one scrolling row under the heading, context-dependent:
   - Books: `All · In Progress · Unread · Audio Synced · Light Novels`
   - Music: `All · Albums · Artists · Playlists · FLAC Lossless`
   - TV: `All · Movies · TV Series · Continue Watching · Anime`
5. **Cards** — 2 columns, 12px cover radius, save/bookmark glyph top-right of the cover, a status strip
   on the cover's bottom edge (`72% read` + progress bar, `4K HDR · Direct Play`, `FLAC`), then title
   (15px 600), subtitle (13px muted), and for video a third line of metadata.
6. **Mini player** — full-width bar sitting directly on top of the dock: cover, title, subtitle
   (`Girls' Generation` / `Playing on TV`), play-pause, next, queue, close, progress with elapsed/total.
   Only present when something is playing.
7. **Dock** — five places, equal width, icon above label:
   `Library · Discover · Lyana AI · Notes · Settings`.

## Deliberate deviations from the mock-ups

- **No tag pills on cards.** The mock-ups show `Narrated / Whispersync`, `Book & Audiobook`, `To Read`,
  `Light Novel`, `FLAC Lossless · Album`. Kevin wants these gone: card = cover, title, subtitle,
  cover strip. Nothing else.
- **No `Connected to Server · Whispersync Active` subtitle noise** outside the player and Lyana header.

## Per-screen notes

- **Library (books/music/TV)**: shell as above. Heading names the shelf; pills name the library.
- **Now Playing**: own screen — collapse chevron, `Now Playing` + status line, large art, format line
  (`FLAC · 16-bit · 44.1 kHz`), title/artist/album, quote box with `Read along / Open Book`, scrubber,
  15s-back / prev / play / next / 15s-forward, then shuffle, sleep, AI, speed, queue; queue sheet bottom.
- **Reader**: bar is `← Title · Chapter` with bookmark, search, menu. Text block, quote card, progress
  (`Page 42 of 312 · 13%`). Settings sheet with tabs `Typography | Narration & AI | Display & Theme`;
  typography has font select, size stepper, theme swatches, AI block, layout/margins row.
- **Lyana AI**: bar is `Lyana AI` + `Connected to Library & Whispersync`, gear and info on the right.
  Pills filter what she may answer from (`Books · Audiobooks · Music`, then `All · Manga`). Chat bubbles,
  a recommendation card with cover, quick-suggestion chips, composer with `+`, field, mic.
- **Settings / Server**: sections as cards (`SERVER CONNECTION`, `LYANA AI & VOICE CLONE`,
  `PLAYBACK & STREAMING`, `APPEARANCE`), rows with toggles/sliders, swatch themes at the bottom.

## Still to be decided

- Whether `#/` lands on Library (with a Continue row) instead of the dashboard. The mock-ups have no Home.
- What the heading says on a plain library page, where the pill already names it.
- `?status=` on the library endpoint, so `In Progress · Unread · Audio Synced` can be real.

## Where the last session stopped (21 Nov, 0.1.66)

Done and deployed, measured at 390x844 unless noted:

- Dock is `Library · Discover · Lyana AI · Notes · Settings`; Home is gone and Library is the landing page
  (`#/` opens the last shelf, never the notes vault).
- The document no longer scrolls: `body` is a `100dvh` flex column, the bar is row one, the dock is the last row
  in normal flow, only `main` scrolls. Nothing is `position: fixed`, so the dock cannot move and Chrome's toolbar
  cannot drag it off screen. Notes (`body.vault-reading`) keeps document scrolling on purpose.
- Bar: pills row one, shelf name + search/sort/AI cluster row two. 131px -> 79px of chrome.
- Pills sit in the bar (`#library-pills` is a child of `.masthead`, grid rows), one scrolling line; browse chips
  and the A-Z index are one scrolling line each.
- The bar's title/back are hidden on Home/Settings/Lyana (they were naming the last shelf you visited).
- Cards and dock tightened: dock 50px with 20px glyphs and 10px labels.
- `Match everything with TMDB` no longer renders on a shelf (gated behind `body[data-metadata-tools="1"]`).
- No `N shows` count pill: `#status` carries messages only.

Open, in the order worth doing:

1. ~~**Blank rounded strip between the A-Z row and the first card.**~~ Fixed in 0.1.67. It was `#media-alphabet`,
   `hidden` but still painted: `library-hub.css` forces `.alphabet{display:flex!important}` for the one-line A-Z row,
   and `!important` beats `app.css`'s `[hidden]{display:none!important}`. Both that rule and the browse-chips rule
   now carry `:not([hidden])`. Measured at 390x844: nav height 30px -> 0, A-Z bottom 177 -> first card 189.
2. ~~**Title-to-author gap inside cards.**~~ Measured 10px (no tag) and 14px (tag pill present) at 390x844, not 30px;
   an earlier pass already removed the reserved second title line. The node that held the height was `.book-meta`
   with `align-items:center` — the 24px pill centred a 15px author line 6px lower. Now `align-items:baseline`.
   **Settled by the 21 Nov mock-ups:** the type pill stays (`Narrated / Whispersync`, `To Read`, `Light Novel`), and
   the reading state goes back onto the cover — a short scrim at the bottom edge with `72% read` and a thin bar.
   The two say different things, so a card shows both. Done in 0.1.68.
3. **Status chips** `All · In Progress · Unread · Audio Synced · Light Novels` need `?status=` on the library
   endpoint. Backend feature, not paint — and a design question first: the shell already has a browse-chip row
   (Discover/Series/Authors/All/Collections) in that slot, so a second row costs 44px of a phone screen. Doing this
   means choosing whether the two axes share one row or the browse chips move.
4. **Format line** (`FLAC`, `4K HDR · Direct Play`) is still missing from audio and video cards. Books are covered:
   a book with a position prints `72% read` and a bar — in the card body, not on the artwork, which was a later
   decision (`f93e754`) superseding the mock-up's cover strip.
5. ~~**TMDB bulk matching needs its Settings home.**~~ Done in 0.1.67: Settings -> Libraries carries
   "Match a video library with TMDB", one row per movies/tv/anime library, preview then save. The shelf no longer
   mounts it and the `body[data-metadata-tools="1"]` gate is gone.

Trap found twice: `$("#shelf-title")`-style guards returning early skipped `libraryPills.render()` and left the
pill row stale, and an edit that removed the `inHub` line threw `ReferenceError` inside the shelf change handler,
which silently killed navigation. Both were caught by reading the browser console, not by the test suite.

## Where this session stopped (21 Nov, 0.1.67)

- **A `display: … !important` in this stylesheet defeats the `hidden` attribute.** That is the blank strip, and the
  same shape was already recorded above for `.library-pills`. When a rule has to be important, write
  `:not([hidden])` into the selector instead of adding a second important rule later — the media jump nav cost a
  whole investigation because the element was correctly hidden and still on screen.
- **Measure the phone with the phone emulation actually applied.** `browser_exec` lost its
  `Emulation.setDeviceMetricsOverride` between calls and reported `innerWidth: 780`: a card measured 37px of
  reserved title height and a 0px gap, because every `@media (max-width: 760px)` rule was off. `matchMedia` and
  `innerWidth` first, numbers second.
- Developer verification: the demo instance (`scripts/ui-demo.sh`) got a third, empty `movies` library by hand to
  show the new Settings row; `--stop` removes it. Frontend 1384 tests, `go test -race ./...`, `go vet`,
  `check-module-sizes.sh` and `gofmt` all clean before the commit.