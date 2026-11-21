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
