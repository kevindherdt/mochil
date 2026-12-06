# UI overhaul — the plan, from the mock-ups

> **Scope note (21 Nov 2026):** this file is the *visual spec* — what every screen looks like and the rulings behind
> it. *Where and how* those screens get built is `docs/rewrite-plan.md`: the web UI is being rebuilt in TypeScript +
> React on generated design tokens, and batches B1–B8 below become the Phase 2/3/5 slices there. Do not keep polishing
> the legacy vanilla UI for these batches; build them in the new app.

The mock-ups in `/mnt/data/DEV/app mockups/mochil/mobile mockups/` are the spec. This file turns them into work:
screen by screen, in the order it should be built, with the check that proves each one is done. If a change is not
in this file, it is not part of the overhaul.

## What exists today, and what "done" means

| Screen | Sheet | Now | Done when |
|---|---|---|---|
| Library (books/manga/comics) | 1 | close: pills → heading + count + search/layout → chips → cards | the chips are `All · In Progress · Unread`, the gap between pills and heading is the sheet's, cards match its anatomy exactly |
| Music library | 5 | grid + browse chips, has a `FLAC Lossless` chip he does not want | no FLAC chip, album cards with a `FLAC` strip on the artwork, one pill under the title |
| TV & Movies | 7 | video cards with a genre/`AI Sorted` line | no genre line, no `AI Sorted`, cover strip `4K · Direct Play` from the file's real height |
| Discover | — | **no view**: the router has no branch, it reloads the catalogue | its own screen: Continue reading + Recently added rails, honest empty state |
| Lyana AI | 4 | real streaming chat (22 Nov) | filter rows, suggestion chips, composer `+`/mic, step-by-step activity, multi-chat — all still left out, see rewrite-progress.md |
| Now Playing (big) | 2 | exists, unreviewed against the sheet | format line, quote card, controls, secondary row, queue sheet |
| Mini player | 6 | exists above the dock, only while playing (correct) | matches the sheet's height and contents |
| Reader + settings sheet | 3 | 3 tabs regrouped to match (Typography / Narration / Display & theme), 22 Nov — same real settings as before, just reorganized | the sheet's AI Voice Clone/Whispersync/Ask-Lyana/Summarize rows are aspirational — no backend exists for any of them (confirmed: no voice-clone/whispersync code anywhere), deliberately not built |
| Settings / Server | 6 | exists, unreviewed | section cards, rows, swatches at the bottom |
| Library hub | (implied) | grid of library cards, title twice (fixed 0.1.80) | one heading, the counts, nothing else |

## The shared primitives (do these once, then the screens follow)

1. **Ground.** Flat `#0b2b2c`; `--surface #103638`, `--raised #164445`, `--line #1e4f50`, `--text #e7f6f3`,
   `--muted #93b7b2`, `--accent #38e0c6`, `--accent-ink #04211f`. No gradient anywhere: not on the body, not on a
   card (`card-surface.css` had a radial wash — removed in 0.1.80).
2. **Spacing scale.** 4 / 8 / 12 / 16 / 24, nothing between. Phone gutter 12px (not 16), card gap 12px, row gap 14px.
3. **Type scale.** Screen title 19/600, count line 12/400 muted, chips 12.5/600, card title 14/600 (2 lines max, fixed
   block), author 12/400 muted, pill 11/600 in a 22px pill, dock label 10/600.
4. **Header, phone.** Row 1: pills, 34px tall, 8px gaps, one scrolling line, active = filled accent.
   Row 2: title + count on the left, `search` then `layout` then `AI` on the right, all 38px targets. The pill row
   and this row together must fit in 96px (measured: 43 + 48 today — 9px to lose).
5. **Card families — three, not nine** (his ruling, 21 Nov):
   - **Book family** (Books, Light Novels, Manga, Comics, Storyteller, Texts/Testbooks, Audiobooks): cover 2:3 →
     title → author → one pill. Audiobooks use the same card as books; Storyteller *is* audiobooks, not a separate
     design.
   - **Video family** (Movies, TV Series): the same anatomy with a 16:9 still and the format strip on the artwork
     (`1080p · Direct Play`), then title and one metadata line. Movies and series share one card.
   - **Music** (Music, Podcasts): its own card, because album art is square and rarely exists at 2:3 — square art,
     title, artist, and the format strip (`FLAC`) on the artwork. No 2:3 crop, ever.
   Card anatomy, in detail: cover (2:3, radius 12) → title → author → one pill. On the artwork: reading strip only
   (`72% read` + 3px bar) or format strip (`FLAC`, `4K · Direct Play`). `Vol. N` plate top-right when the book has a
   series index. No `⋯` on the artwork (list layout keeps it). Every card in a row: same text block height, so the
   pill is on one line.
6. **Chips.** The sheet's row is a *filter*, not navigation: `All · In Progress · Unread` (Audio Synced and Light
   Novels are explicitly out). That needs `?status=` on `/api/books`; the Series/Authors/All *destinations* move
   behind the `⋯` at the end of the pills row.
7. **Dock.** Five places, icon over label, flat, no top border; the mini player only while playing.

## Batches, in order

**B1 — Header density + chips (phone).** Tighten rows 1–2 to 96px total; put the destinations behind `⋯`; add
`?status=in_progress|unread|read` to `/api/books` (filter implemented in the query layer with a `Keep` predicate, the
filter part of the cursor key) and render `All · In Progress · Unread`.
*Check:* measured header height, chip click changes the count, empty state says "No books in progress".

**B2 — Music + TV cards.** Drop the FLAC chip; album/track cards get a `FLAC` strip on the artwork; video cards get
`<height>p · Direct Play` from the real item, never an invented `4K HDR`; no genre line, no `AI Sorted`.
*Check:* three screenshots (music grid, album open, TV grid) at 390px.

**B3 — Discover.** A real view: `Continue reading` (reuse `/api/reading`), `Recently added` (`/api/books?sort=recent`),
both as rails with the same card; empty state for a fresh library. Router gets an explicit branch — the current
fall-through to the plain catalogue is the bug.
*Check:* screenshot with data and without.

**B4 — Lyana body.** Filter rows (Books · Audiobooks · Music / All · Manga — *not* every pill in the sheet), message
cards with the waveform avatar, the recommendation card (cover + "Recommended from your Server"), suggestion chips
above the composer, composer with `+`, field, mic. Palette applies (fixed 0.1.73).
*Check:* screenshot of a conversation with one answer and one suggestion chip row.

**B5 — Now Playing (big) + mini player (sheet 2, 6).** Format line, quote card with `Read along / Open Book`,
scrubber with times, main controls, secondary row (shuffle, sleep, AI, speed, queue), queue sheet. Mini player matches
the sheet's height; still only while playing.
*Check:* screenshots with and without a queue.

**B6 — Reader settings sheet + Settings/Server (sheet 3, 6).** Tabs, rows, swatches; the settings sections as cards.
*Check:* screenshots per tab.

**B8 — Android TV** (sheets in `/mnt/data/DEV/app mockups/mochil/tv mockups/`, five images). Not started and not
covered by this plan yet: the TV shell is Compose (`ui/Tv*.kt`), so it gets its own pass after the web shells — focus
rings, 10-foot type sizes, poster wall density and the playback dock are the known pressure points there. Read those
sheets before writing anything down; the plan gets its B8 section then.

**B7 — Desktop web pass** (sheets in `/mnt/data/DEV/app mockups/mochil/desktop web mockups/`, four images).
This is the desktop *web* version, not a desktop application: same server, same browser, a different shell because a
mouse and 1440px of width are a different medium. It is a different shell, not the phone shell widened:

- **Fixed left sidebar, ~196px**, dark teal, hairline divider: brand, then `Library · Discover · Lyana AI · Notes ·
  Settings / Server`, each an icon + label, the active one a teal pill with a left accent bar, and
  `Connected • 18ms` muted at the bottom. No counts or badges in it.
- **Top of the content area:** the media-type tab row (`Books · Audiobooks · TV & Movies · Music · Manga`), one teal
  outlined pill for the active tab, and `search` + `filter` icons at the far right. Under it the filter pill row
  (`All · Movies · TV Series · Continue Watching · Anime` for a video shelf). **No page title and no item count** on
  desktop — the opposite of the phone, which keeps both. *(Superseded 6 Dec 2026: shelves are navigation and live in
  the sidebar; the library carries a visible title and counts live inside the filter labels. See
  `docs/ui-shelf-navigation.md`.)*
- **Grid:** 4 columns at this width, 16–24px gutters, 24px content padding, poster radius ~12. Card anatomy matches
  the phone: cover with bookmark top-right and a status badge on a bottom scrim (`4K HDR · Direct Play`), then title
  in white and one muted metadata line (`Movie · Sci-Fi`). No `⋯` on the artwork.
- **Persistent bottom player**, floating, spanning the content area (not the sidebar): art + title + `Playing on TV`,
  transport with a big teal circular play, scrubber with times, and on the right `Queue · 14 songs` + volume +
  fullscreen. On desktop it is *always* there (it is a player, not a mini-player), which is the one place the phone
  rule ("only while playing") does not apply.
- **Settings / Server** (first sheet): two-column grid of section cards — `SERVER CONNECTION` (status + latency,
  server URL, Whispersync URL, Test connection), `PLAYBACK & STREAMING` (FLAC lossless toggle, transcode quality),
  `LYANA AI & VOICE CLONE` (voice model + waveform, auto-sync, narration and highlighting rows), `APPEARANCE`
  (four circular swatches: Dark Teal selected, True Black, Sepia, Warm White). Save lives at the bottom of the last
  card, not a floating bar.

Desktop inherits the primitives (palette, type scale, card anatomy) and the four swatches replace the current palette
picker — that is a smaller list than today, which is the point.


## Rulings from Kevin (21 Nov, after B1 started)

These settle every open question in the sheets. Where a sheet contradicts this list, this list wins.

- **No page title, no item count.** Not on phone, not on desktop. The highlighted pill or the dock already says
  which shelf you are on; a heading that repeats it is clutter. The heading element stays in the DOM, visually
  hidden, so screen readers and the browser tab still name the shelf.
  *(Reversed 6 Dec 2026 with Kevin's sign-off: with the shelves moved into the sidebar there is no highlighted pill
  naming the shelf, so the heading becomes visible and carries the name. Item counts ride inside the filter labels
  instead of a subtitle line. See `docs/ui-shelf-navigation.md`.)*
- **Lyana's subtitle carries nothing.** No "Connected to …", no Whispersync, no invented brand names — that was
  a mock-up overreach, and a name we don't own is a licensing risk besides. The chat bar says *Lyana AI* and
  nothing else; her state shows only when it is genuinely wrong (model unreachable).
- **Empty and error states are not in the sheets** — design them, don't ask. One line of muted text plus the one
  action that resolves it ("No books in this shelf yet" + how to add; "This shelf didn't answer" + Retry). Same
  type scale, no illustrations, no exclamation.
- **The sheets are not internally consistent** — different icon sets, slightly different paddings and card
  measurements between images. Normalise: one icon set (the existing stroke set), one spacing scale (4/8/12/16/24),
  one card per family. Pick the reading that appears most often, not the outlier.
- **Priority order of the whole overhaul:** dock → settings → pills → cards → theme colours. Everything else
  (rails, hero, players, detail pages) follows those five.
- **Tide is the reference palette.** Every other theme (\`kiln\`, \`manjaro\`, \`material\`, \`sepia\`, \`paper\`, e-ink)
  must be built to the same *style* with its own colours — same surfaces, same hairlines, same one-gradient-or-none
  rule, same contrast steps. A theme is a token set, never a different layout.

## Traps that have already cost time

- A `display: … !important` beats `[hidden]`. Write `:not([hidden])` into the selector that must be important.
- The palette is stored as `kiln`; `tide`, `manjaro`, `material` are aliases of the same token block. Any rule for
  "the teal palette" must match all four, or it silently does nothing.
- The service worker serves a cached shell per build; a measurement taken without `Network.setBypassServiceWorker`
  and a cache clear can report the previous build as fact.
- `ui-demo.sh` leaves a server on 18399 if the pid file was overwritten; a second start silently fails and serves the
  old binary. Check `ss -ltnp | grep 18399` before believing a measurement.
- The demo has six books. Anything about density, long titles, many series or cover art must be judged on his library,
  not on it.

## What I need from him (three things, then this runs without questions)

1. **A way to see his real shelves.** The demo's six books cannot tell me whether a card row, the header or the chips
   work at 326 items with real covers. Either the reverse-proxied HTTPS hostname with credentials in the vault
   (planned earlier), or a handful of screenshots per screen after each batch. Without one of the two, every batch
   ends in another round of "still looks off".
2. **Desktop scope.** The folder is mobile only. My recommendation: desktop keeps its own layout and only inherits the
   palette, type scale and card anatomy; the phone gets the sheet's shell. The alternative — the phone shell widened —
   throws away the multi-column desktop grid that works. Say which.
3. **Landing screen.** `#/` today opens the last shelf. The sheets imply the hub (the grid of libraries). My
   recommendation: hub on `#/`, last shelf remembered per library, dock Library → hub. Confirm or overrule.

Everything else in this file is mine to decide and execute in order, each batch as its own commit with a screenshot
before it is called done.
