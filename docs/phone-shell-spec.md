# Phone shell — the design contract

Seven mock-ups: Books library, Music library, TV & Movies, Now Playing, Reader + settings sheet,
Lyana AI, Settings / Server. They agree on one shell. This file is the authority when a screenshot
and the code disagree; the PDF is only used for things this file does not cover.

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

1. **Blank rounded strip between the A-Z row and the first card** (~130px). A real element, not padding. Find the
   node (a `#library-tools` child or the status line) with `getBoundingClientRect` before changing any CSS.
2. **Title-to-author gap inside cards still ~30px.** `min-height: 0` on the title/author did not land on the node
   that holds the height; find the meta wrapper.
3. **Status chips** `All · In Progress · Unread · Audio Synced · Light Novels` need `?status=` on the library
   endpoint. Backend feature, not paint.
4. **Cover status strip** (`72% read`, `FLAC`, `4K HDR · Direct Play`) is missing on our cards.
5. TMDB bulk matching needs its Settings -> Library / metadata home.

Trap found twice: `$("#shelf-title")`-style guards returning early skipped `libraryPills.render()` and left the
pill row stale, and an edit that removed the `inHub` line threw `ReferenceError` inside the shelf change handler,
which silently killed navigation. Both were caught by reading the browser console, not by the test suite.
