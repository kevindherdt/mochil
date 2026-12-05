# Rewrite progress — the live tracker

Master plan: `docs/rewrite-plan.md`. Visual spec: `docs/ui-overhaul-plan.md` + the mock-ups. Update this file in the
same commit as every slice. Newest information at the top of each section.

## Decision: the reader stays the legacy page (23 Nov 2026)

Kevin: "the legacy as it is right now is already good enough and working fine. So unless there is a moment where we
can build something a lot better than that readium reader i dont know if we should change it."

Agreed, and it simplifies the endgame rather than delaying it. The reader is not "the old UI": it is a self-contained
engine page (Readium plus its own DOM, TOC, settings, sync, search and narration) that already works. Nothing about
retiring the old app *shell* requires replacing it.

Consequences, which are now the plan:

- **Cutover keeps two server pages**: `/next` becomes `/`, and `/reader/<lib>/<id>` plus `/pair` stay as pages. They
  are not a UI; they are a reader and a TV code entry. Everything else in `static/` can go.
- **The in-shell port is dropped.** `/next/read/<lib>/<id>` opened a book and resumed, but page turns and progress
  were never proven, and a half-working reader behind the Read button is worse than the page that works. The route and
  its screen were removed rather than left unreferenced; the work is in git history if it is ever revisited.
- **Revisit only if we add something the page cannot do**: a per-book notes/highlights panel wired to the same vault
  as Notes, in-reading AI help, or one shared design language with `/next`. Those are additive — a wrapper around the
  working reader — not a reimplementation of pagination, sync or settings.
- Recorded because it is the kind of decision that gets re-litigated: "the rewrite is incomplete" is not a reason to
  replace a component that is already better than its replacement.

## Next action

**1 Dec 2026 — corrections to the list below.** An audit compared every claim here against the code; five were false,
so read the rest of this section as history:

- **Gallery baselines: done, not open.** 42 PNGs (7 shots × 2 viewports × 3 engines) are committed in
  `web/e2e/gallery.spec.ts-snapshots` (1ca33b91, 22 Nov) and `gallery.spec.ts` asserts them. The "nothing has taken
  the shots yet" line below is stale, and this file already contradicts itself further down.
- **Gallery baselines in CI: now a gate (1 Dec).** `npm run test:visual` was a package script nothing ran. It is a
  `visual` job now, in the pinned `mcr.microsoft.com/playwright:v1.65.2-jammy` image, because pixel baselines are
  only meaningful in the environment they were taken in. That claim needed checking rather than assuming: the suite
  passes 42/42 inside that image against the committed shots, so the image is the canonical environment and the
  old comment saying "CI's font stack is not this machine's" was wrong for this baseline set. A drift step fails the
  job if the image tag and the lockfile's Playwright version disagree. The `web` job also runs `npm run test:e2e`
  now, which its own header had claimed since 22 Nov without the step existing.
- **Library editor depth: shipped, not open.** `LibrariesScreen.tsx` edits name, kind, rescan interval, page
  streaming, metadata writes and preferred formats through `updateLibrary` → `PUT /api/settings` (dcf31bee, 23 Nov).
- **Bundle budget: claim was false, now true.** `npm run size` existed but **was never a CI step** — the workflow
  had only the comment describing it. Added to the `web` job (build + size, 1 Dec); locally the entry is
  121.81 kB gz of 170 (48.19 kB headroom).
- **`/next` framing: superseded.** Cutover shipped 23 Nov (e1422178): the SPA owns `/`, and `/next/…` 308-redirects
  to the unprefixed path. Legacy survives only as `/reader/…` and `/pair`.
- **Bulk import: ported.** The app has its own `/import` screen (`router.tsx`, `ImportScreen.tsx`), so the
  "not ported, needs the legacy tree" note below no longer holds.

**Phase 1 is underway** (scaffold + shell skeleton + Dock/Sidebar composed at the app root + lint laws +
primitive set v1 (incl. the 3 card types + `TextField` + `PillRow`/`FilterChips`) + `lib/http`'s real
session-expiry path + `useSession` + the first three real screens (Settings → About, Login, **Library**) +
/next/ serving done — see the evidence log entries below for exactly what that means and doesn't mean yet).
Kevin reviewed `/next/__gallery` and `/next/` live (22 Nov) — no changes requested. Next:

Most of this list has since shipped (Discover, video/music real data, the audio detail/mini player, audio
grouping, last-shelf persistence, theme picker, `rewrite-parity.md`) — kept here as a record, not a live todo.
See the evidence log for what's current. Genuinely still open as of 22 Nov:

1. `?status=in_progress|unread` on `/api/books` — **confirmed already real**, not a gap: `internal/web/
   catalogue_http.go`'s `apiBooks` validates `status` against `in_progress`/`unread`/`read` and applies
   `keepByReadingStatus` as a real filter; the Library screen's `STATUS_CHIPS`/`FilterChips` are wired to it.
   This doc's older "needs real design" note was stale.
2. Baseline gallery screenshots in all 3 engines (Playwright is installed; `/__gallery` exists and now has real
   content worth baselining — nothing has taken the shots yet).
3. Bundle size: **170 kB gz budget, enforced** by `npm run size` in CI (raised from the hand-tracked 150 kB on
   22 Nov 2026). Currently 160.53 kB.
4. **Phase 2 is done** — every screen in the checklist now renders something real (2.8's Import is covered by
   Settings → Libraries' folder browser + add + scan; pairing is the server's own `/pair` page, which is correct
   for a TV code; activity and metadata review shipped 22 Nov), including the Reader settings
   sheet (2.5, 22 Nov: 5 tabs regrouped into 3 — Typography / Narration / Display & theme — matching the
   mock-up's structure; same real settings, no new features). Library editor depth (rename, kind change after
   creation, preferred formats, page streaming, scan intervals) is still open inside the Libraries panel. See
   the evidence log for Lyana AI (2.6) and Notes (2.7) and what's deliberately still left out of each.


## Open questions for Kevin (defaults in brackets; he only needs to answer if he disagrees)

- E-ink stays as a theme *mode* [yes].
- Four swatches (Dark Teal, True Black, Sepia, Warm White) + e-ink replace the current palette list [yes].
- Old `/#/…` bookmarks redirect to new paths at cutover [yes].
- Lucide as the single icon set [yes].
- Legacy UI frozen to real bug fixes only [yes].
- Phone-shell decision deferred to Gate G-PHONE [yes]. **Closed No-go 25 Nov 2026**; phone stays Compose, restyled per `docs/android-ui-plan.md` [yes].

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
- [x] `web/` scaffold: Vite, React 19, TS strict, TanStack Router/Query/Virtual, Zustand, Radix, Lucide
- [x] Lint laws L1/L2/L3/L5/L7 enforced (eslint.config.js + .stylelintrc.json + stylelint-declaration-strict-value),
      with `lint:fixtures` proving each rule actually fires on a deliberate violation — L6 already covered by
      `contrast-check.mjs`; L8 waits on real screens for `layout-gate.mjs`
- [x] `shell/`: `AppShell` composes `Dock` (phone)/`Sidebar` (desktop) + `ShellVariantProvider` +
      `useVisibleViewport` at the real app root (`App.tsx`/`router.tsx`) — a human can navigate the 5 real places
      (Library/Discover/Lyana/Notes/Settings, read from the legacy `dock.js`'s own place list so Phase 2 lands on
      names Kevin already knows) and see active-place highlighting, in both the phone dock and the desktop
      sidebar, verified live in a real browser. Screens behind each place are honest stubs ("Not built yet —
      Phase 2") until Phase 2 builds them. `PlayerSlot` still has no real content (nothing plays yet).
- [x] Theme switcher driven by tokens (4 themes + e-ink mode) — `lib/useTheme.ts` applies
      `[data-palette]`/`[data-theme]` to `document.documentElement`; the real app now also calls it (`App.tsx`),
      not just `/__gallery` — found missing while verifying the Dock in a real browser (the app rendered
      unthemed black-on-white) — [ ] still no user-facing picker UI, just the one default theme applied
- [x] Primitive set v1 (plan §4.3): `Page`, `Stack`, `Inline`, `Text`/`Heading` (now with an `error` tone),
      `Button`, `Card`, `Skeleton`, `EmptyState`, `ErrorState`, `Async`, `Pill`, `CoverImage`, `MediaGrid`,
      `BookCard`, `VideoCard`, `MusicCard`, `TextField` (added for login — not in the plan's original control
      list, but nothing else fit a plain text/password field), `PillRow`/`FilterChips` (added for the library
      switcher + status filter, data-driven — real library ids and which chips exist per shelf kind are a
      feature concern, not the primitive's)
      — each added to `/__gallery` in the same commit, verified rendering correctly in a real browser across all
      4 themes at both narrow and wide container widths. Card anatomy matched against the actual mobile mockups
      (not just the plan's prose): BookCard (books/audiobooks/light novels/Storyteller share one card — shelf-card
      parity), VideoCard (Movies/TV share one card, format strip + accent bar on the artwork, no pill), MusicCard
      (deliberately different per the parity note: square, no bookmark/progress chrome). Reading state follows
      Kevin's canonical ruling, not the busier mockup text: a plain accent bar while in progress, a small green
      check badge when finished — no "72% read" label, no second overlay line. Still to add: `PillRow`, `Tabs`,
      `FilterChips`, `Toggle`/`Select`/`Slider`/`SearchField`/`Segmented`/`LayoutToggle`, `Sheet`/`Dialog`/`Menu`/
      `Popover`/`Toast`, `ProgressBar`, media chrome (`MiniPlayer`/`NowPlaying`/`Scrubber`/`QueueSheet`)
- [x] `/__gallery` route exists and now renders every primitive built so far, theme-switchable — [ ] baseline
      screenshots (3 engines × 4 themes × 2 viewports) not taken yet
- [x] `lib/http` and `useSession`: fixed two real bugs found by checking against the *live* dev box rather than
      trusting the first draft — there is no CSRF token on `/api/*` at all (removed a fake `X-CSRF-Token`/meta-tag
      mechanism that matched nothing in `internal/web/session_auth.go`), and session expiry is **not** a 401:
      the real server 303-redirects every unauthenticated request to `/login?next=...`, confirmed live
      (`fetch('/api/books')` while signed out → `status: 200, redirected: true, url: '.../login?...'`). `lib/http`
      now detects the redirect-to-login shape (keeping the 401 check too, defensively); 5 vitest tests pin this,
      including one that would fail if a future change reverted to assuming a 401. Added `features/auth/api/
      session.ts` (zod schema validated against `contracts/api/accounts.json` AND a real authenticated
      `/api/accounts` call against the dev box) and `features/auth/useSession.ts`, shaped to drop straight into
      `<Async query={useSession()}>` with no adapter.
- [ ] Service worker (build-keyed) + legacy-SW kill-switch
- [x] Node build stage in the three Containerfiles; served at `/next/`; SPA fallback + cache headers — built and
      booted the real image, verified live (see evidence log)
- [x] First real screens: **Settings → About** (`features/about/`) — reads `/api/version` and `/api/accounts`
      through typed zod-validated endpoints — and **Login** (`features/auth/screens/LoginScreen.tsx`), both
      composed from `ui/` primitives only (law L2), both verified live end to end against the dev box with real
      saved credentials: a correct sign-in, a wrong-password failure showing the server's own message, and a
      retry with the fresh single-use CSRF token the failure response carries — all three paths actually
      exercised, not assumed. The legacy server-rendered `/login` keeps working too (shared session cookie); this
      doesn't replace it yet, cutover is Phase 1's final step (§11), not this slice's.
- [x] **Library screen** (`features/library/`) — the real shelf: `PillRow` driven by the live `/api/libraries`
      list (name + icon per `kind`), real `BookCard` grid from `/api/books?library=…` with real covers, titles,
      authors, the one tag pill derived from `library_kind`, `Vol. N` from `series_index`, and reading progress
      from the account's real `reading_progress`. Verified live signed in on the dev box against Kevin's actual
      326-item library. Not yet: `FilterChips` (blocked on backend `?status=`), video/music shelves
      (`VideoCard`/`MusicCard` need different real data), pagination past 120 items, last-shelf memory.
- [ ] `docs/rewrite-parity.md` inventory written
- [x] **Design review: Kevin approved `/next/__gallery` and `/next/` live on the dev box (22 Nov)** — with the
      note that the gallery alone wasn't enough to judge from, so real screens had to follow before a proper
      review; progression into real screens was authorised on that basis.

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
- [x] Sidebar + media tabs + grid + persistent player + two-column settings, verified at 1440px
      (23 Nov: sidebar 195 px; the library grid lands on **5** columns rather than the sheet's four — five fits ten
      covers without crowding and the breakpoint ladder is the thing that fixed the phone grid, so it is left
      alone, recorded here as a deliberate deviation; Settings is now two columns via `ui/GridList`, one on a
      phone)

### Phase 4 — Cutover
- [ ] Kevin signs off on `/next` on the dev box
- [x] New app at `/`, legacy at `/legacy` for one release
- [ ] Hash-URL redirect map, PWA start_url, SW kill-switch verified on a device that had the old SW
- [x] Legacy deleted (static JS/CSS, static_test, assetbuild, `?v=`), AGENTS.md + skills + CI updated
      — 44 files and 24 test files removed on 4 Dec 2026; `/legacy/*` now forwards into the app. `static_test`
      survives for the reader's own suites, and so does `static-consumers.py`'s `?v=` gate. Carrier: `internal/web/static` 11 MB → 8.8 MB.
- [ ] Production host updated **only on Kevin's go**

### Phase 5 — Android
- [ ] A0: Compose phone + TV themes read `GeneratedTokens.kt` (see 0.1)
- [ ] `design/components.md` parity table web ↔ Compose
- [ ] B8 TV pass on the `tv.*` token scale (read the five TV sheets first)
- [x] Gate G-PHONE: closed **No-go** on 25 Nov 2026 without running the spike (reasons in `docs/android-ui-plan.md`)
- [ ] Phone Compose restyle, steps 0–8 in `docs/android-ui-plan.md`

## Slice evidence log (newest first)

- **4 Dec 2026 — the deferred four, closed.** Everything the cold read left open, in one batch. (1) **KOReader,
  client half:** declining the "newer reading position" prompt used to leave the stale position pushable, so closing
  the book rewound it again from a device that was already linked; the decline now records the position it kept and a
  passive push equal to it returns early until the reader turns a page (plugin 1.28.1). (2) **Annotations:** a client
  cursor ahead of its publication's revision matched nothing, forever, because revisions restart when a publication's
  history is rebuilt; a cursor past the end now resyncs from zero, which is idempotent, instead of staying silent
  (`internal/annotations/store.go`). (3) **Ingest:** committing a verified import used `os.Link` as its no-clobber
  primitive, which fails outright on filesystems without hard links (exFAT, most network shares) — those now fall back
  to an exclusive create and copy, keeping the no-clobber guarantee (`internal/ingest/filesystem.go`). (4) **Vault
  writer:** new page and folder names are held to the same rules Obsidian enforces (`* " \ / < > : | ? # ^ [ ]`,
  trailing dots and spaces, reserved device names), because a name outside them is a file the vault's own index never
  lists — and `resolve` now returns the directory it actually verified instead of the spelling that was asked for.
  Existing names stay readable: the rules apply to names being chosen, not to names already stored. A review round
  then found four holes in that same batch, all fixed the same day: a first link *ahead* of the stored position is
  reading, not an open, and is recorded; the declined-position memory is cleared by the next successful push so
  returning to the declined page still saves; the no-hard-links commit publishes the finished temporary with a rename
  instead of copying into the final path, so a crash can no longer leave a partial book there; and Windows device
  names are matched before the *first* dot, so `CON.tar.md` is refused too.
- **4 Dec 2026 — cold read of `796f49ae..HEAD`: three defects found, three fixed, one deferred.** The audit was
  scoped to the four commits written after the 1 Dec sweep. (1) **Player:** a retry allowance that counted failures
  for the whole session let three *recovered* blips spend the budget, so the fourth killed playback; the allowance is
  now consecutive failures cleared by `FRAG_LOADED` — never by `MANIFEST_PARSED`, which fires on every reload and
  would restore the unbounded loop the cap exists to stop (`web/src/lib/hlsRetries.ts`). (2) **Notes:** typing was
  destroyed by any navigation — switching note, closing, or a rename/move completing — `openPage` had no request
  sequencing (a slow note landing last replaced the one opened after it), and a failed open was invisible whenever a
  note was already open on a phone. Bodies now live in a per-note draft (`web/src/features/notes/drafts.ts`), opens
  are ticketed, and the error is rendered above both layouts; the context menu also lifts itself above the fold
  instead of opening past it. (3) **KOReader:** a document digest seen for the first time was linked by title and the
  device's position recorded unconditionally, so a passive open of a second copy (epub vs kepub, a re-download)
  rewound a book that was already half read; a first link onto a book that has a position now keeps that position
  and the device is offered it on its next pull (`internal/web/koreader_plugin.go`). Deferred with reasons: the
  client half of that rewind (the plugin re-pushes an unchanged stale position after the "newer position" prompt is
  declined — needs a plugin release), an annotations cursor ahead of the server revision staying stuck, folder
  mutations without a revision guard, `os.Link` failing on hard-link-less vault filesystems, and the vault writer's
  name rules being weaker than Obsidian's and inconsistent with the attachment path. Gates: 159 web tests, Go
  `./internal/web` + `./internal/reading`, typecheck, lint, tokens, bundle 125 kB/170. Deployed to :8099; no version
  bump, no tag.

- **23 Nov 2026 — TMDB matching, behind a pencil.** Kevin: "I dont want a big button like before ... being able to
  click on the series/movie/ etc and have a edit button like a pencil". There is now no library-wide match control
  anywhere in the app. A pencil sits beside the title on a film or series detail page, and opens a search that
  starts from the item's own name; picking a candidate writes the same override the batch matcher would have
  (`/api/video-metadata/...`, `/api/video-show-metadata/...`), and "Remove this match" clears it. One new server
  endpoint answers the question the batch job could not — `GET /api/video-metadata-search/<lib>?q=&show=1`, ten
  candidates, nothing applied. The batch matcher stays for scripts only.
  Verified live: pencil on *Meet the Parents*, panel shows "Now pointing at Meet the Parents (2000)" and TMDB
  candidates with years and overviews.
- **23 Nov 2026 — a bug and performance pass over the cut-over app.** Measured rather than guessed: every static route
  at 390×844 and 1440×900 (no overflow, no missing alt text, no unnamed controls, no text under 4.5:1; four hit areas
  fixed), endpoint timings (core API 3–4 ms), first contentful paint 60 ms with all 120 grid covers lazy, and the editor
  list payload field by field. Three real defects came out of it: an unknown `/api/…` path answered with the app's HTML
  and a 200; the visual-regression suite still pointed at `/next/…` so all 60 checks timed out; and the editor list had
  no `Cache-Control`, so a heuristically cached GET could show rows as they were before an edit. The list payload also
  dropped the match blurb (68 kB per 100 rows) except where it is the only description there is — 292 kB → 227 kB.
- **23 Nov 2026 — cutover: the new app owns `/`.** The React app is the default at the root; the retired shell answers
  under `/legacy` (its index plus the spreadsheet editor, managed import and the legacy chat). `/next/…` is a 308 to the
  same path without the prefix, old `#/fragment` URLs are turned into paths before React mounts, and `/assets/…` now
  serves the new build's content-hashed files first and the legacy pages' own files second. Dead ends go to the app's
  own Not-found screen; a path that names a file keeps the branded server 404. The reader (`/reader/…`), pairing
  (`/pair`), login/setup, OPDS and every API route are untouched. The service worker needed no kill switch: its
  navigation handler was already network-first, so `/` cannot be pinned to the retired shell. Verified live: `/`,
  `/library`, `/editor` (the new one), `/legacy`, `/legacy/editor`, `/pair`, `/reader/…`, `/next/library` → `/library`,
  and a hashed asset all answer correctly.
- **Legacy retirement — the editor is out of the way now; the reader stays on purpose.** The spreadsheet editor was
  ported to `/next/editor` (Phases A–F in `docs/editor-plan.md`: virtualized grid, keyboard, the full column set, bulk
  edit, resizable/reorderable columns, bulk find→use metadata with the AI asks, collections, move-or-copy, and an entry
  point from Settings → Libraries), so `/editor` is no longer a reason to keep the legacy tree. What still only lives in
  `internal/web/static/`: the **reader** (`/reader/<lib>/<id>` → `reader-readium.html`, which `/next`'s Read button links
  to — kept deliberately: "already good enough and working fine"), **bulk import** (`/editor/import`, the managed-ingest
  triage page, not ported and the `editor` module is off in this config), the **device-pairing page** (`/pair`, where a
  TV enters its code), the legacy **chat page** (`/hermes`), and the **avatar renderer** (`hermes-avatar.js`). Cutover
  therefore means: retire the legacy *shell*, but keep `/reader` and `/pair` as server pages.

- **23 Nov 2026 — AI chat accepts pictures and documents.** The last item on Kevin's AI list. A chat request may carry
  up to four files as base64; the server turns images into OpenAI-style `image_url` parts and inlines plain text
  (txt/md/csv/json/yaml/log/toml/ini, any `text/*`), which works even on a model with no vision. Anything else is
  refused *with the file's name and the reason* rather than dropped. Nothing is stored server-side. Client: paperclip
  → chips → removable, and the user's bubble lists what was sent. `hermes_attachment_test.go` covers the five ways
  this can go wrong.
  **Blocked on the box, not in the code:** the request reaches Hermes and comes back 401 `gateway_auth_failed`
  ("Invalid gateway API key"), the same stale key that already broke the legacy `/hermes` page. No chat — with or
  without attachments — answers until Settings → Hermes holds a working key.
  **Avatar, stated plainly:** `/next` does not draw a Live2D avatar at all. The model choice is real and persists
  server-side (verified: `hiyori_free` → `mao_en` → back), which is exactly why a tick moved while nothing appeared.
  A show/hide toggle alone would be a control with nothing to hide; the renderer is its own slice
  (`hermes-avatar.js` + the Cubism core at `/api/avatar/core` + the model assets at `/api/avatar/files/…`), and the
  toggle belongs with it.

- **23 Nov 2026 — AI page: settings, voice input, configurable name; Discover: listening + watching rails.** Kevin
  listed five gaps at once. Fixed what the server can actually do, and said plainly what it cannot.
  **Naming**: the dock label and the page heading are **AI**; the name is a setting (default "AI") used in the copy
  and placeholder, so a server whose companion is called something else is not stuck with "Lyana". Stored per
  browser, and the sheet says so — `/api/settings` is the server's config document with no assistant section, and
  an invented one would be dropped on the next config save.
  **Assistant settings** (gear in the AI header): name, avatar model, voice, hands-free — all real endpoints that
  nothing had called: `/api/avatar/models` + `/api/avatar/select` (model *and* its voice, one call) and
  `/api/narration/status` + `/api/narration/default-voice`. Verified live: 8 avatars listed, selecting one
  persisted server-side, then restored to the original.
  **Voice input works**: `/api/narration/transcribe` existed all along (the Composer's "no dictation path" comment
  was stale). Tap to record, tap to stop, transcript fills the field or sends immediately when hands-free is on. The
  mic is not drawn when the server reports `listen: false` — which is the case on the dev box today, because
  narration reports `available: false` (the narration runtime is not running there). Set that up and the mic
  appears; nothing else is needed.
  **Not built, not faked**: pictures and documents. `/api/hermes/chat` takes `{session, message}` and the
  transcription path takes audio, so a paperclip would open a picker that could send nothing — that is a backend
  change, not a UI one.
  **Discover** now has Continue listening (`/api/audio-progress?continue=1`, music excluded — that store is music
  listening *history*, not continuation) and Continue watching (`/api/video-progress?continue=1`), both from
  progress stores that already had a `continue` filter. Verified with real data: 1 podcast episode and 4 videos.
  Two defects found by looking at the deployed screen rather than the code: the avatar picker drew eight buttons
  several of which read "runtime" (that server names models after their unpack directory), and Continue listening
  drew square podcast art in the 2:3 book card, cropping the show name — podcasts now use the square card.

- **22 Nov 2026 (evening) — visual baselines, library editing, and two stale-copy bugs.** The tracker's
  "nothing has taken the gallery shots yet" is closed: **42 baselines** (7 shots × phone 390×844 and desktop
  1440×900 × Chromium/Firefox/WebKit), tagged `@visual` and kept out of `npm run test:e2e` because baselines are
  per-environment and CI's font stack would fail them for reasons unrelated to a change; `npm run test:visual`
  runs them where they were taken and `test:visual:update` regenerates. Verified deterministic — 42/42 pass on a
  clean re-run after writing, and the layout gate still runs in CI untouched (18/18).
  **Libraries panel** gained Edit → rename + kind change, written through the settings document with every other
  field on that entry preserved. Verified by renaming a real library and renaming it back (`documents` →
  `documents-rename-test` → `documents`, confirmed in `/api/settings` each time). The kind picker explains itself,
  because kind decides the scanner *and* the metadata provider.
  **Two stale-copy bugs of the same shape**, both advertising an absence that had been filled: the Settings
  footnote still said accounts/libraries/metadata/playback/narration "are still to come" (all shipped), and the
  Libraries panel's footer still listed "renaming a library, changing its kind afterwards" as not built, three
  lines under the new Edit button. Worth watching for: a panel's own copy goes stale faster than its code.

- **22 Nov 2026 (later) — Phase 3 closed, plus Collections.** Settings was a single 928 px column of eleven cards
  inside a 1440 px window; it is now two columns via a new `ui/GridList` primitive (container queries: one column,
  two past 720 px of container, three past 1120), so phones are untouched. Verified at both widths: 2 cards per row
  at 1440, 1 at 390. The footnote under the list still claimed accounts/libraries/metadata/playback/narration "are
  still to come" — all five had shipped, so it was advertising the absence of what it was showing; replaced with the
  one true statement (reader settings live in the reader). Activity also stopped sharing Diagnostics' pulse glyph.
  **Collections** shipped as a Library browse mode: stacked GroupCards from `/api/collections?library=`, marked
  "smart" when the list is a saved search, drilling into `/api/collections/<id>/books`. Branched before the
  series/author path on purpose — same browsing shape, different endpoints, and falling into `useGroups` would have
  asked `/api/series`. Verified live on the real "to read" collection (4 books, authors correct, detail links work).

- **22 Nov 2026 — Notes rewritten onto the real vault; podcasts get pills, ordering and show stacking; audiobooks
  get chapters; queue playback; Activity; Metadata review; a shell-wide 404.** Kevin, in one stretch: "I want to
  get some obsidian feature parity", then "the podcast still has no podcast series stacking support ... playing,
  unplayed, all pills ... by title, newest and oldest", then "for audiobooks ... show chapters". Six commits,
  `dc4b0572` → `a41c9cad`.
  **Notes was pointed at the wrong backend** — `/api/wiki` (a server-side wiki store, empty) instead of the vault
  *library* the Obsidian folder is registered as. Now: folder tree (folders before notes, numeric-aware, counts on
  collapsed rows, search flattens), read mode with Edit, an Obsidian-flavoured markdown renderer built from React
  nodes (no `dangerouslySetInnerHTML`, no marked+DOMPurify against a 170 kB budget), `![[image.png|220]]` images
  resolved through the document index, `[[wikilinks]]` that open in place, frontmatter stripped, saving against the
  content hash (`edit_revision`, not the list's path+size+mtime fingerprint — that one made every save a bogus
  conflict). `.svg` became a vault attachment format with a sandboxing CSP on direct navigation.
  **Podcasts**: All/Playing/Unplayed/Played pills and Title/Newest/Oldest ordering — both were already server
  parameters (`played=`, `sort=`) and simply never wired; filtering server-side matters at 1836 episodes. Shows
  browse mode stacks subscriptions as GroupCards from `/api/podcast-feeds` (not `/api/audio-groups`, which only sees
  downloaded files) and drills in via `feed=`.
  **Audiobooks**: chapters from `audio.Item.Chapters` on the Now Playing screen, with an accent bar on the current
  one and tap-to-seek (needed a new absolute `seekTo`; `skip` is relative). 66 of 410 audiobooks carry markers.
  **Queue**: the player stopped dead at the end of every track. It now holds a queue + cursor, `onEnded` advances,
  and an album drill-down has "Play all · N". Client-side on purpose: `/api/audio-queue` rejects non-music libraries.
  **Activity** (Settings → Activity) reads `/api/jobs` as Failed / Running / Recently finished, polling 2 s while
  work is in flight and 30 s when idle. **Metadata review** (Settings → Metadata → Review) triages
  `/api/metadata/issues` per book library. **404**: a `$` catch-all inside the shell — `notFoundComponent` alone
  never fires for a path matching no child at all.
  **Budget**: these screens took the entry to 0.23 kB from the limit, so the two new ones are lazy routes; entry is
  now 110.1 kB (59.9 kB headroom, the most since the budget was raised).
  **Phase 3 measured, not yet closed**: at 1440×900 the sidebar is 195 px, the book grid is 5 columns (the sheet says
  four — five fits 10 covers without crowding, so the auto-fill ladder is left alone), nothing clips, and Settings is
  still a single 928 px column rather than the sheet's two-column layout. That two-column panel is the one Phase 3
  item still genuinely open.

- **22 Nov 2026 — Reader settings sheet (2.5): 5 tabs regrouped into 3, matching the mock-up.** Kevin: "Proceed"
  after Notes. Checked the mock-up first ("3 Reader and its settings") and found it mixes two different things:
  real, already-built settings (text size/font, theme, layout, margins, tap zones, read-aloud) and aspirational
  ones with no backend at all — AI Voice Clone narration, Whispersync, "Ask Lyana about this page", "Summarize
  Chapter" (confirmed by grep: zero voice-clone/whispersync code anywhere in the repo). Asked Kevin how to scope
  it rather than guess; he chose: restyle/regroup the real settings only, skip the aspirational AI pieces
  entirely for now.
  **Now**: the existing legacy reader's in-page settings `<dialog>` (`internal/web/static/reader-readium.html` +
  `reader-readium.js` — this is NOT part of the `/next` React rewrite; the reader itself is still the legacy
  vanilla-JS page) had 5 tabs (Text, Layout, Appearance, Page turning, Read aloud) built on a fully generic
  `data-rs-tab`/`data-rs-panel` matching mechanism with no other code referencing the old tab/panel ids (checked
  — only `rs-tab-narration`/`narration-settings` are special, read by id from a separate file,
  `readium-narration.js`, and were kept byte-identical). Regrouped into 3: **Typography** (size, font, custom
  font upload, line spacing — unchanged), **Narration** (unchanged, still hidden until the narration module
  reveals it), **Display & theme** (reader theme, warm filter, reading mode, pages-on-screen, page margins, tap
  zones — the old Layout + Appearance + Page turning tabs merged). No new controls, no color/token changes — the
  page already inherits the live app theme's CSS variables (`--accent`/`--raised`/`--line` etc. are defined
  elsewhere, not hardcoded here), so this was a structural regroup, not a retheme.
  **Verified**: `go build`/`go vet`/`go test ./internal/web/...` clean. Live-tested in the actual reader: settings
  dialog opens to Typography, the two real tabs show their regrouped content fully intact (checked every row),
  tab switching works, and a real control still functions end to end (clicked "larger text", readout went
  100% → 110%).

- **22 Nov 2026 — Notes (2.7): real wiki pages, the last stub route in the router.** Kevin: "continue with the
  rest" after the dock-keyboard fix. Checked for a mock-up first (`docs/ui-overhaul-plan.md` + the mockups
  directory) — only the nav label exists, no visual spec for this screen, so this is a plain functional first
  pass rather than a guess at an unspecified design.
  **Now**: folders + pages against the real, already-shipped `/api/wiki` CRUD API
  (`internal/web/wiki_http.go`) — list, create, open/edit/save, soft-delete with an inline confirm. One new
  primitive, `ui/TextArea` (TextField's multi-line sibling — nothing in the control list covered a real
  multi-line field before this).
  **Left out on purpose, said so in the code** (`NotesScreen.tsx`'s own header comment): trash/restore/purge and
  page history/backlinks — `/api/wiki` already supports all of this (`history`/`backlinks`/`restore`/`purge`/
  `restore-version` routes), this slice's delete is the plain soft-delete only, with no Trash view to recover
  from it. And "vault"/"documents" entirely: a different, read-only library kind with its own `/api/documents`
  API for browsing already-imported files — a Library-screen concern (more BookCard/MediaGrid than editor), not
  something this CRUD screen should grow a second mode to cover.
  **Bug found and fixed before shipping**: `GET /api/wiki` (the list) answers with every page's `content`
  stripped to `""` on purpose (`internal/wiki/query.go`'s `List()`) — opening a note for editing showed an empty
  body. Added `getPage(id)` and fetch the full page by id on open instead of trusting the list item's (summary)
  content field.
  **Verified**: `tsc -b --noEmit` clean, `npm run lint` (eslint+stylelint) clean, vitest 14/14, `go build`/`go vet`
  clean, bundle 161.55/170 kB gz (8.45 kB headroom). Live-tested a full round-trip against the real server:
  created a note, confirmed it in the list, reopened it and confirmed the content-stripping bug was actually
  fixed (content loaded, not blank), deleted it with the confirm step, confirmed the list returned to empty.

- **22 Nov 2026 — Lyana AI (2.6): a real, working chat, not the stub it was.** Kevin: "proceed with the
  rebuild/migration etc" after a round of bug fixes — this is the next genuinely-open Phase 2 slice (`/lyana` was
  `<StubScreen title="Lyana AI" />`).
  **Now**: real streaming chat against the live `/api/hermes/chat` wire protocol — the exact SSE shape the legacy
  `static/hermes.js`/`hermes-activity.js` already parse (`data: {...}\n\n`, OpenAI-shaped
  `choices[0].delta.content` deltas, `event: hermes.cards`/`hermes.error` on the same stream), ported into a new
  `features/lyana/useLyanaChat.ts` hook rather than reinvented. A session id persists in `localStorage` under the
  same key the legacy client uses (`mochil-hermes-current`), so the same Hermes session continues across a reload.
  Library recommendation cards (`hermesPlayLookup`'s `hermesCard` payload — kind/library/id/title/stream_url/
  artwork_url) render as small square covers and hand their `streamUrl` straight to the existing global
  `usePlayer()`, the same one Music/Audiobooks/Podcasts already use.
  **Left out on purpose, said so rather than faked** (`useLyanaChat.ts`'s and `ui/Composer.tsx`'s own header
  comments carry this too): the mock-up's filter row (Books/Audiobooks/Music/All/Manga) — nothing reads or writes
  a filter yet, so it would be chrome with no effect; suggestion chips; the composer's `+` and mic (no
  attachment/dictation path wired on the /next side); the legacy UI's step-by-step "searching the web / reading a
  page" activity list (`event: hermes.waiting`/`hermes.tool.progress`, deliberately not parsed — collapsed to one
  generic "Thinking…" line instead); and multi-chat history/rename/delete (`/api/hermes/chats`) — one continuing
  session only, same as before this slice existed.
  **Gate this doesn't change**: `/api/hermes/*` is administrator-only server-side (`hermes_http.go`'s own
  comment: "a thin, administrator-only pass-through") — this slice does not add a role check on top of that, it
  inherits the same gate every other `aiEnabled`-gated control in this app already has (the Sidebar/Dock AI place,
  the Library header's sparkle button). A non-administrator account hitting `/lyana` gets the server's 403, not a
  friendly message from this screen — a real gap, not new to this slice.
  **Verified**: `npm run lint` (eslint+stylelint) clean, `tsc -b --noEmit` clean, vitest 14/14, bundle budget
  160.38/170 kB gz (9.62 kB headroom). Not yet verified: a real round-trip message against the dev box's live
  Hermes Agent (next step before calling this done-done).

- **23 Nov 2026 — The video player is its own full-screen screen now, not a video embedded in a page.**
  Kevin: *"it played the video but i prefer a bit more plex styled video playback compared to seeing embedded video on
  the web browser like that"* — with a screenshot of the detail page holding an inline `<video>` under the poster and
  above the dock. The playback plumbing from the previous slice was sound; the presentation was "a web page with a
  video in it".
  **Now**: the detail page has Play / "Resume from 12:34" / "From the start" buttons and no video element at all. Play
  navigates to `/play/{library}/{item}`, and the shell renders that route **bare** — no header band, no dock, no mini
  player (new `AppShell.bare` + `shell/ShellLayout.tsx`, which is the only place that decides what chrome a route
  gets). The film fills the viewport; the chrome is ours: back, title, a painted scrubber with buffered and played
  portions, elapsed/total, ±15 s, play/pause, fullscreen, and the audio/subtitle menus. Controls fade out after 3 s
  **while playing** and never while paused, and any pointer movement, tap or key brings them back. Keyboard: space/k,
  arrows, f, Escape. On Android the first tap also asks for landscape, so a 16:9 film is not letterboxed into a third
  of a portrait screen (silently skipped on iOS, which has no orientation lock).
  **Two lint laws did real work here, and were obeyed rather than argued with**: a *screen* may not import a CSS
  module (L2), so the chrome is a new `ui/VideoPlayerSurface` primitive (presentation only, everything a prop) with the
  feature component `features/library/VideoPlayback` wiring source, progress, tracks and menus to it; and the router
  module may not export a component (fast refresh), so the layout moved to `shell/ShellLayout.tsx`. `border-radius:
  50%` was also rejected by L3 — `--radius-pill` is the token for a circle here, and the player's blacks/whites are
  declared as local custom properties rather than raw colours on a `background`, since a player's ground is black in
  every palette.
  **Verified live on the dev box**: `/play/tv-series/…` loads with `dockPresent: false`, the video element measures
  390×844 at y=0, decoded 1920 wide; playback advanced (4 s → 13 s → 25 s); the idle class appeared ~3 s after the last
  pointer movement and vanished on the next one; dragging the scrubber to 10:00 moved the playhead to 600 s and the
  server stored 600 with the right revision; Back returned to the detail page with the dock restored and the button
  reading "Resume from 10:00". Geometry checked by measurement, not by eye: top bar 76 px, bottom bar 717–844, scrubber
  6 px at y=733, transport row 768–828, every control inside the viewport, no horizontal overflow. Test position reset
  to 0 afterwards.
  Gate: tsc, eslint, stylelint, `lint:fixtures`, vitest 14/14, Playwright 15/15 ×3, `npm run size` 160.53 kB of
  170 kB, `go test ./...` green.

- **23 Nov 2026 — Video playback in the browser: HLS, resume, and progress write-back.** Kevin asked "when will
  video playback start working too?" — the honest answer was *barely*: the detail screen only played `stream_url`,
  which exists for DirectPlay files only. Measured on his own libraries: **2 of 4 movies and 0 of 40 TV episodes and
  0 of 92 anime** had a direct source, so 134 of 136 video items said "use the classic app instead".
  **The fix** is a real player (`features/library/VideoPlayer.tsx`): DirectPlay hands `stream_url` to `<video>`,
  everything else gets `hls_url` pushed through HLS. The HLS client is the **vendor file the server already ships**
  (`/assets/vendor/hls.js/hls.light.min.js`, already loaded by the legacy player) rather than an npm dependency —
  lib/hls.ts explains why: pulling hls.js into the bundle would cost ~110 kB gzip against a 170 kB budget for a
  feature only video pages use, whereas the vendor script is lazy-loaded, already cached, and already the version the
  transcoder's playlists are tested against. Buffer settings are the legacy player's (30 s forward/back, 60 MB cap).
  **A wrong-looking-safe ordering, caught by testing**: the first version checked `canPlayType("application/vnd.
  apple.mpegurl")` first and used native HLS if it answered "maybe". Chromium *does* answer "maybe" and *cannot*
  decode the playlist — metadata loaded, playback sat at zero. Chromium's `hlsLoaded` was false while `readyState`
  was 4, which is what gave it away. The order is now hls.js/MSE first, native HLS as the iOS fallback.
  **Resume and progress**: the position starts playback from `progress.position_seconds`, and is written on pause,
  on ended, every 15 s, on tab-hide and on unmount, with `expected_media_revision` so a replaced file cannot inherit
  an old timestamp. The server's checkpoint rule is **monotonic on purpose** — a plain Put that moves the position
  backwards is rejected (that was a real 409 while testing a reset) — so a failed checkpoint is retried once as an
  `explicit_seek` with the current revision, which is what makes rewinding stick instead of silently leaving the old
  position behind.
  **Verified live, end to end, on the dev box**: a TV episode (HLS, 2160p source) → hls.js attached MSE (blob src),
  manifest parsed, 24 s buffered, then **played: currentTime advanced to 9.9 s at 1920×1080 decoded**. Paused at
  16.2 s → the server stored `16.17824`. Reloaded the page → playback resumed at 16.2 s. A DirectPlay movie opened
  with its own `/videos/…` source, `readyState 4`, 1920 wide. Test positions reset afterwards (an `explicit_seek`
  took the episode back to 0 s, revision 4 → 5), so nothing phantom is left in Kevin's library.
  Not built, and said so in the code: custom player chrome (seek bar, ±15, subtitle picker), quality selection and
  subtitle tracks. Native controls play and seek honestly; the rest is the plan's 2.3 "player" polish.
  Gate: tsc, eslint, stylelint, `lint:fixtures`, vitest 14/14, Playwright 15/15 ×3, `npm run size` 157.65 kB of
  170 kB, `go test ./...` green.

- **23 Nov 2026 — Settings → Narration: Phase 2.2 finished, Settings is complete.**
  The panel leads with the runtime's own state from `GET /api/narration/status`, because that is the question people
  arrive with: Enabled (the module switch), Available (the runtime is installed) and Loaded (the model is in memory)
  are three separate facts, and a saved configuration alone would happily claim narration works on a server where
  nothing can be read aloud. The dev box reports installed, 30 voices, speech recognition available — matched
  against the real endpoint rather than assumed.
  Editable: offline mode (never fetch a model that isn't downloaded), worker threads, idle shutdown, and the
  Hugging Face token (write-only, same `api/secrets.ts` rule as the other secret panels). `0` means "let the runtime
  decide" for threads and "keep it loaded" for idle — the server's own meaning for both fields, so neither needs a
  second switch that would have to agree with the number underneath it. `python`, `cache` and `voice_directory` are
  **shown, not edited**: they are install details with working server-side defaults, and a hand-typed path that is
  wrong fails much later, at synthesis time, nowhere near this form.
  Verified live with the same save-and-diff discipline: changing idle shutdown 1800 → 1801 changed **exactly that
  one key**, the rest of the document — including many other sections — was identical, and changing it back restored
  the document **byte-identical to the pre-test snapshot**.
  **Phase 2.2 is done.** Settings now has eleven real panels — Appearance, Libraries, Playback, Metadata, Reading
  sync, Narration, Modules, Accounts, Diagnostics and About — with no `StubScreen` left in Settings.
  Gate: tsc, eslint, stylelint, `lint:fixtures`, vitest 14/14, Playwright 15/15 ×3, `npm run size` 156.30 kB of
  170 kB, `go test ./...` green.
  **What Phase 2 still has**: the Reader settings sheet (2.5), Lyana AI (2.6), Notes — wiki/vault/documents/editor
  (2.7), Import/metadata review/pairing/setup (2.8). Library editor depth (rename, kind change, preferred formats,
  page streaming, scan intervals) is still open inside an otherwise-complete Libraries panel.

- **23 Nov 2026 — Settings → Reading sync and Settings → Metadata: the write-only-secret panels.**
  Both sections hold secrets, and the server is explicit about it: GET replaces `kosync.password`,
  `metadata_providers.*_token` (and `narration.token`) with `*_configured` markers, and the matching `preserve*`
  functions in `internal/settings/service.go` put the stored value back when a save arrives without it. So these two
  panels follow one rule, written down once in `api/secrets.ts`: **never render a secret, and only send one when it
  was typed now** — don't send `""` and rely on "empty means keep", which is a property of those preserve functions
  rather than a promise of the API.
  **Reading sync** shows the provider as the real decision it is (This server / Another server / Off) instead of
  adding a separate on/off switch on top of `kosync.enabled` — choosing Off *is* turning it off. The other-server
  fields appear only for `external`, the password field renames itself to "saved — type a new one to replace it" once
  one exists, and the server's own validation sentences are surfaced verbatim rather than re-worded.
  **Metadata** shows whether each token is saved and deliberately offers no "remove" control: a save without the
  field keeps the token, the server has no way to clear one, and a button that cannot work is worse than none. The
  panel says so, and explains that a token only does anything once a library of the matching kind exists (the kind
  picks the provider — Kevin's standing ruling).
  Verified live with the diff-after-save habit this session settled into: toggling *allow registration* and saving
  changed **exactly one key** in `kosync`, and `password_configured` stayed true — the panel never sent the password
  and the saved one survived. Toggling it back restored the document **identical to the pre-test snapshot**. For the
  provider tokens, where typing a value would have overwritten Kevin's real tokens, the same guarantee was checked
  without touching them: a full-document save containing only the `*_configured` markers kept both tokens, and the
  apply report came back `libraries_reused: 13` (nothing reopened or rescanned).
  Gate: tsc, eslint, stylelint, `lint:fixtures`, vitest 14/14, Playwright 15/15 ×3, `npm run size` 154.98 kB of
  170 kB, `go test ./...` green.
  **Phase 2.2 is now down to one panel**: narration (voice runtime path, threads, offline mode and its Hugging Face
  token). Everything else in Settings is real.

- **23 Nov 2026 — Settings → Playback and Settings → Diagnostics; a data-loss bug in the first pass of the
  Playback panel.**
  **Playback** covers the `playback` section: Wi-Fi and mobile quality (the ceiling a player must stay under — the
  panel also shows `GET /api/playback-policy`'s own answer next to the fields, so "what I typed" and "what players
  are told" can be compared rather than assumed), plus audio and subtitle language defaults. The language text says
  *default*, not *always*, because a per-show choice overrides it (`internal/video`'s PreferenceStore).
  **The bug, and how it was caught**: the panel's draft was seeded from `PLAYBACK_DEFAULTS` on the first edit
  instead of from the server's values, so moving the mobile-quality pill silently wrote
  `subtitle_language: "english"` back to `""` — one field's edit wiping another field's stored value. It was found
  by saving one field and diffing the whole document, which is now the habit for every settings panel here.
  Fixed by building the patch on top of the server value; re-verified the same way — with the fix, changing one
  quality changed **exactly one key** and the rest of the document was byte-identical. The wiped value was restored
  through the fixed panel, so the dev box is back to its original document (checked equal to the pre-test snapshot).
  **Diagnostics** is the administrator's read-only view of `GET /api/diagnostics`: uptime, request and failure
  counts, memory, goroutines, library count, any background task that is failing (with its restart count), the
  slowest recent requests and the recent failures — kept as separate cards because a failing background job and a
  slow request are different problems. Refresh is a real refetch (verified: request count went 130 → 131 on the
  refresh, because the refresh is itself a request).
  Both panels are administrator-only, gated on the session's role from `GET /api/me` before any request is made.
  Gate: tsc, eslint, stylelint, `lint:fixtures`, vitest 14/14, Playwright 15/15 ×3, `npm run size` 153.31 kB of
  170 kB, `go test ./...` green.
  **Still open in Phase 2.2**: metadata providers (tokens), narration (runtime + token), reading sync (KoSync), and
  the library-editor fields listed in the Libraries entry.

- **23 Nov 2026 — Settings → Libraries: list, add by walking folders, rescan, remove.**
  Fourth Phase 2.2 panel, and the one that needed a real understanding of what a save *does* rather than just what
  it stores. `PUT /api/settings` is a live apply (`cmd/mochil/live.go`'s `apply`): the config is written to a
  pending file, changed libraries are opened and scanned, the handler is swapped, and the response reports
  `libraries` / `libraries_scanned` / `libraries_reused` / `restart_required`. So adding a library takes effect
  immediately — the panel reports what the server actually did ("Applied — 14 libraries, 1 scanned") instead of
  telling the reader to restart or rescan by hand.
  Adding walks the server's own browsable roots through `GET /api/folders`, with "Use this folder" offered at every
  level *and* on the current folder — a library is often the folder you are already standing in, and forcing a
  descent to say "here" is the usual way these pickers get it wrong. The metadata provider is never asked for: the
  kind decides it (`appconfig.automaticMetadataProvider`), so a new library is written with `metadata_provider: ""`
  and the server derives it — confirmed live, where the new entry stored `""` and `/api/libraries` reported
  `hardcover` for a `books` library.
  Existing library objects are never rebuilt — add appends, remove filters — so fields this panel doesn't model
  (preferred formats, per-library scan interval, Calibre options) survive untouched. Verified rather than assumed:
  snapshotted `/api/settings` before the test, added a throwaway library pointing at an empty folder, and diffed —
  **every key except the new library entry was unchanged**; removing it again produced a document **identical to
  the original**. The folder browser, the add form, the applied-report, Scan now (202 `{job_key, status:"queued"}`)
  and the two-step Remove were all exercised live. Temp folder and temp library removed afterwards.
  Remove is two taps on purpose: it only edits the config and the files stay, but it also discards that library's
  own settings, which this panel cannot yet recreate. The panel says at the bottom what it deliberately doesn't do
  (renaming, changing a kind afterwards, preferred formats, page streaming, scan intervals, Calibre/remote sources)
  rather than offering half-working controls.
  Gate: tsc, eslint, stylelint, `lint:fixtures`, vitest 14/14, Playwright 15/15 ×3, `npm run size` 151.31 kB of
  170 kB, `go test ./...` green. Note the bundle grew 2.2 kB this slice — the panel is the largest screen so far.
  **Still open in Phase 2.2**: metadata providers, playback, narration, diagnostics, reading sync; plus the
  library-editor fields listed above.

- **23 Nov 2026 — Settings → Accounts, and the server gap it exposed: `GET /api/me` now exists.**
  Third Phase 2.2 panel. Lists accounts, creates one (username/password/role), disables or enables, resets a
  password, and deletes — following the server's own rules rather than letting buttons fail: **Delete only
  appears once an account is disabled** (the server refuses otherwise), and the confirm field must match the
  username exactly before the button enables. Destructive actions open *in place*, under the row they belong to,
  instead of in a dialog, so the account being acted on stays visible while you type its name.
  **The real find**: `useSession` read "who am I" from `/api/accounts`, which is **administrator-only**. Signing in
  as an ordinary user to test the role gate showed `No data. Try again` — the gate never got to run, because the
  session read itself had 403'd. That was not a screen bug: an ordinary user had **no endpoint at all** to learn
  their own identity. Fixed on the server — `internal/web/account_me.go`'s `GET /api/me` returns the caller's own
  id/username/role and nothing else, deliberately narrow so it is safe outside the administrator gate — with
  `TestMeAnswersTheCallersOwnIdentityForAnyAccount` pinning both halves (a non-administrator gets their identity;
  the same account still cannot list accounts). The web session hook now calls `/api/me`; `/api/accounts` is only
  ever used by the panel that needs the list.
  Verified live in two separate browser sessions: as administrator, the full create → disable → delete lifecycle
  through the UI (including that Delete is absent while the account is enabled and the confirm button stays
  disabled until the exact username is typed); as the throwaway `user` account, the panel shows "Only an
  administrator can see or change accounts on this server" **and the network log contains `/api/me` and
  `/api/modules` only — never `/api/accounts`**, so no list is fetched or leaked. Both throwaway accounts deleted
  afterwards; the dev box is back to exactly one account.
  Also fixed while running the full Go suite: `internal/changelog/changelog.json` had **two identical
  `web/0.1.73` entries**, which fails `TestEntriesAreWellFormedAndNewestFirst` — so `go test ./...` was red for
  everyone before this slice. Removed the duplicate (kept the better-worded one). All Go tests now pass.
  Gate: tsc, eslint, stylelint, `lint:fixtures`, vitest 14/14, Playwright 15/15 ×3, `npm run size` 149.11 kB of
  170 kB, and `go test ./...` fully green.
  **Still open in Phase 2.2**: libraries (editor + scan), metadata providers, playback, narration, diagnostics,
  reading sync.

- **23 Nov 2026 — Bundle budget made real (raised to 170 kB gz), and Phase 2 starts with Settings → Modules.**
  Kevin: "you can raise it if its ok to do so and proceed".
  **The budget** was a sentence in `docs/rewrite-plan.md` §9 that three consecutive slices re-measured by hand
  and each landed inside 1 kB of. It is now `web/scripts/check-bundle-budget.mjs` (`npm run size`), which
  gzip-measures every emitted JS chunk, prints the heaviest first, and exits non-zero over budget; proven to fail
  by running it with `BUNDLE_BUDGET_KB=100` (145 kB → FAIL, exit 1). Raised 150 → 170 kB in both the script and
  the plan, with the reasoning written down rather than the number quietly changed: 150 was set when the app was
  a shell plus one shelf and had since been doing the work of "don't add anything else".
  **Settings → Modules** is the first real Phase 2.2 panel. It ports `static/modules-settings.js`'s semantics, not
  its markup: a module's state is the server's `enabled` (what actually runs); a module card can own options
  (`group`/`option`), and switching the card off leaves those options' saved choices alone while their switches
  show what really runs (off) and disable themselves, saying "saved but off until its module is on" in the
  accessible name; the restart card only appears once a switch has actually been moved, because a module switched
  off keeps running until the process restarts.
  The important design decision: **the settings document is carried as `unknown` and mutated by key, never
  modelled as a zod schema.** PUT /api/settings replaces the whole document, so a client that only knows some of
  its fields would silently drop the rest on the next save — the worst possible bug in a file the server needs.
  Read-then-write also means a stale tab can't revert a change made in the legacy UI in the meantime.
  Verified live against the dev box with evidence, not by eye: toggled the Hardcover *Ratings* option, then diffed
  the whole `/api/settings` document field by field — **exactly one difference** (`modules.hardcover_ratings:
  true → false`), all 15 top-level keys and every library entry unchanged; toggling it back produced a document
  **identical to the original**, so the round trip is lossless. Turning the Hardcover card off made both child
  switches `disabled` with `aria-checked=false` and the saved-state label, matching the legacy panel exactly.
  Dev box left in its original configuration. New `ui/Switch` primitive (role="switch", token-only CSS,
  transform-animated thumb) added to `ui/index.ts` and `/__gallery`. Settings' index is now a real panel list
  (Appearance / Modules / About) instead of a StubScreen with two bare links.
  Full gate green: tsc, eslint, stylelint, `lint:fixtures`, vitest 14/14, L8 Playwright 15/15 ×3 engines, Go
  build/vet/module-sizes/gofmt, and `npm run size` at 147.42 kB of a 170 kB budget.
  **Still open in Phase 2.2**: accounts, libraries (editor + scan), metadata providers, playback, narration,
  diagnostics, reading sync — the plan's own list, none of them built yet.

- **22 Nov 2026 — Closed out Phase 1's two remaining "still open" items: theme picker UI and last-shelf
  persistence across visits.** Both were flagged in this doc's own Phase 1 checklist as incomplete; Kevin's
  "proceed with the rest, follow the plan" was read as closing these before moving into Phase 2 proper.
  **Theme picker**: `lib/useTheme` was only ever called once, at `App.tsx`'s root, with no storage underneath it
  and no way for any other component to reach it — a theme picker screen literally could not exist without first
  lifting that state somewhere reachable. Added `features/theme/ThemeContext.tsx` (provider + `useThemeContext`,
  mirroring the existing `PlayerContext` pattern) with localStorage persistence, wired into `App.tsx` in place of
  the bare hook call. Built Settings → Appearance (`features/theme/screens/AppearanceScreen.tsx`) — two `PillRow`s
  (the 4 real palettes from `tokenMeta.ts`, dark/light mode) — and linked it from the Settings index. `/__gallery`
  keeps its own independent `useTheme()` call unchanged — it's a dev sandbox outside the app, not a real screen.
  **Last-shelf persistence**: the within-session back/forward fix (URL search params) only ever covered one
  browser session; closing the tab and reopening always landed back on Books. `LibraryScreen` now writes
  `{lib, view, layout}` to localStorage whenever they settle on something real, and a fresh `/library` load with
  no search params at all (the only case this should ever fire — a pill click, back/forward or a shared link all
  set `lib` explicitly and must win) redirects once to the remembered shelf, gated on the real library list having
  loaded so a since-deleted library can't be redirected to.
  Both verified live end to end: switched to Magenta Cream in Appearance, confirmed it applied immediately across
  the whole shell (not just that screen), survived a hard reload (`Page.reload(ignoreCache=true)`, not just a
  client-side nav); switched to Music, reloaded fresh, landed back on `?lib=music&view=tracks` instead of Books.
  Reset back to Tide/dark afterward so the dev box's default look is unchanged for the next person who looks.
  Full gate (tsc/eslint/stylelint/vitest/L8 Playwright ×3 engines/Go) green; deployed.
  **Open concern, now slightly worse**: gzip bundle is 150.27 kB, just over the previously-stated 150 kB budget
  (no CI gate actually enforces this number — it's a tracked observation, not a build failure). Flagging for
  Kevin: either raise the stated budget (there's real Phase 2 work still ahead that will keep adding to this) or
  accept a trimming pass before the next feature lands.

- **22 Nov 2026 — Keyboard-drift dock fix, mini/big player mutual exclusivity + mock-up refinement, swipe
  gestures, and the back-button-to-Books bug (second, actual root cause).**
  Kevin reported three more things from a live phone: (1) the dock misclicks when the on-screen keyboard opens;
  (2) the mini and big player must never show at once, and both need visual refinement to match the mock-ups
  ("2 music player big.jpg", "6 settings page and also the small music player look.jpg"); (3) the phone's back
  button, and now also the big player's own on-screen Back arrow, still land on Books instead of the shelf being
  browsed.
  **(1)**: Android Chrome auto-scrolls the *layout* viewport to keep a focused input clear of the keyboard; a
  plain `position: fixed` element tracks the layout viewport, not the real *visual* one the user sees, so the
  whole shell drifted away from its true position the moment the keyboard opened. Fixed by giving
  `useVisibleViewport` a new `offsetTop` field and having `AppShell.module.css`'s `.shell` compensate with
  `transform: translateY(var(--vv-offset-top))`; `global.css` now sets `html,body{overflow:hidden}` so the
  document itself never fights that compensation by scrolling on its own.
  **(2)**: `MiniPlayer.tsx` now hides itself whenever the current route is the playing track's own Now Playing
  screen (`useParams({strict:false})` compared against the track's ids) — the big player doesn't need to hide
  its own transport, the mini bar hides instead. `MiniPlayerBar` was refined toward the mock-up (raised card,
  square cover, progress line) and then *un*-grown back down after Kevin's correction ("i didnt ask u to make
  mini player bigger vertically") — it stays exactly as tall as the dock-size ruling allows. The big player
  (`AudioDetailScreen`) gained a centred "Now Playing" header, a framed album-art card and a format pill to match
  "2 music player big.jpg".
  **(3), take two**: the first fix (moving shelf state into the URL) only covers the *phone's hardware/gesture*
  back control. The on-screen Back arrows in every detail screen (`Book`/`Video`/`Show`/`AudioDetailScreen`) were
  separately hardcoded to `navigate({ to: "/library" })` — a bare path with no search params, which defaults to
  the Books shelf regardless of where the user actually came from. Replaced all four with `router.history.back()`
  (`useRouter()` from `@tanstack/react-router`), the same "undo the last push" semantics as the hardware button,
  verified live: Music → track → mini bar → big player → Back now returns to `?lib=music&view=tracks`, not Books.
  **New this slice**: swipe gestures, since Kevin asked "make it possible to slide from mini to big player" —
  swiping the mini bar upward opens the big player (in addition to tapping it, `MiniPlayerBar`'s own pointer
  handlers), and swiping the big player's header/cover area downward past 80px dismisses it back
  (`features/player/useSwipeDownToDismiss.ts`, wired into `AudioDetailScreen`'s header via `router.history.back()`
  too, so the same fix covers tap-back and swipe-back identically). Caught and fixed in testing: the hook's first
  version read `dragY` from React state inside `onPointerUp`, which can still be the *previous* render's stale
  value if React hasn't re-rendered between a move and a fast release — moved the live value into a ref so
  `onPointerUp` always sees the real current delta.
  Full gate (tsc/eslint/stylelint/vitest/L8 Playwright ×3 engines/Go) green; deployed; both the back-button fix
  and the swipe gesture were exercised live via synthetic pointer events, not just visually inspected.
  **Open concern**: production JS bundle is 149.78 kB gzip against the 150 kB budget — 220 bytes of headroom
  left. The next feature that touches `web/` should check this before adding anything, or the budget itself needs
  raising.

- **22 Nov 2026 — Music/audiobook grouping, grid/list for audio, direct-play tracks, and a navigation bug fix.**
  Kevin found four real gaps in one pass: (1) no way to browse Music/Audiobooks by album/artist/series/author the
  way Books browses by series/author; (2) grid/list toggle did nothing on the Music shelf; (3) tapping a track
  opened a bare subpage with only a play button instead of playing immediately, the way any music app behaves;
  (4) pressing the phone's back button after opening a track landed on the **Books** shelf instead of the Music
  shelf being browsed.
  **Root cause of (4)**: `LibraryScreen`'s selected shelf/view/layout/drill state lived in `useState`, which
  resets to its default on every mount — a `useState` has no memory of what the back button is trying to return
  to. Fixed by moving that whole state into the URL's search params (`?lib=&view=&layout=&group=&groupName=`,
  `librarySearchSchema` in `router.tsx`): the browser's own history now carries it, so back/forward restores it
  for free, and a shelf is now also a shareable/bookmarkable link.
  **(1) and (2) and (3) together**: the server already has `/api/audio-groups` + `/api/audio-group-tracks`
  (`internal/web/android_audio.go` — built for the Android app, equally real from the web) — music groups by
  `albums`/`artists`, audiobooks by `series`/`authors` (`androidAudioGroupingAllowed` is the one place that says
  which). New `api/audioGroups.ts`, `useAudioGroups.ts`, `AudioGroupList.tsx` (reuses `GroupCard`, now widened
  with a `ratio`/`countLabel` prop so an album's square cover and "N tracks" line don't have to pretend to be a
  book), `AudioGroupTracks.tsx` (the tracklist inside one group — tapping a track plays it immediately, no
  further subpage, deliberately a different component from the groups list: a group and a group's tracks are two
  screens with two different click behaviours). `ShelfItem` gained `streamUrl` (the server always sends one for
  `/api/audio`) so a tap can hand a track straight to the global player without a second fetch — this is also
  what makes the flat Music/Podcasts/Audiobooks shelf (`MediaShelf.tsx`) play-on-tap instead of navigating: shows
  and videos still open a detail page (there's somewhere real to go), audio never did and tapping it was always
  going to be wrong as a "subpage". `MediaShelf`'s music-card branch also actually reads `layout` now — it
  silently always rendered the cover grid before, which is why the list toggle looked broken.
  **Verified live**: `?lib=music&view=albums` → real albums with real covers; opening one → real album name
  (not the opaque group id — a second search param, `groupName`, carries the display name since `group` is the
  server's composite id) and real tracklist; tapping a track → plays immediately in place, mini bar appears,
  shelf stays put; opening the mini bar's "now playing" page then pressing the browser's actual back button →
  returns to the exact album tracklist being browsed, not Books. `?lib=music&view=tracks&layout=list` → list rows
  with format appended to the subtitle. `?lib=audiobooks&view=series` → real 2:3 audiobook covers, piled like a
  book series. One known gap, not hidden: "Artists" lists every track by that artist flat rather than drilling
  into albums-by-that-artist first — the server has a third endpoint for that
  (`/api/audio-artist-albums`), not wired yet.
  All gates green: go build/vet/gofmt/size gate, web typecheck/eslint/stylelint/lint:fixtures/vitest/build,
  e2e 15/15 across three engines. Bundle 489.98 kB → gzip 149.29 kB, now within 1 kB of the 150 kB budget — the
  next slice that adds real weight (not a doc/test-only change) should trim before adding.

- **22 Nov 2026 — Detail screens (the cards' "opening pages doesn't work" bug) + the mock-up's real mini/big
  player, replacing the bare `<audio controls>` from the previous pass.** Every card in the app opened nowhere —
  `BookCard`/`MusicCard`/`MediaList` all had an `onClick` prop and nothing ever passed one. Fixed for all four
  shelf families: `/library/book/$libraryId/$bookId` (real `read_url` → the existing standalone reader page,
  confirmed live), `/library/video/$libraryId/$itemId` (movies and, from a show's episode list, individual
  episodes — same route, since both are rows from `/api/videos`), `/library/show/$libraryId/$itemId` (season
  picker + episode list, `/api/videos?show=&season=`), `/library/audio/$libraryId/$itemId` (music/podcasts/
  audiobooks). New `api/mediaDetail.ts`: the server has no `/api/videos/{id}` or `/api/audio/{id}`, so a single
  item is found by paging its library's list (`findInPages`, bounded by the real `X-Total-Count`, never a guess —
  worst case ~3 requests for a 1388-track library). `/api/books/{id}` turned out to need `{library}/{id}` — the
  first draft assumed a bare id resolved across libraries; it does not (`findBook` requires both), caught live
  (a 404 on first click) and fixed before deploying.
  **Then Kevin corrected the player itself** (a screenshot of a bare `<audio controls>` bar): *"In the mock ups
  there is actually ways to see the mini player bar and also big music player use that instead of this please."*
  Replaced with the real thing: `features/player/PlayerContext.tsx`, one `<audio>` element mounted above the
  router (plan §5.6 "shell slots, not per-screen state") so playback survives navigating away from the track that
  started it. `ui/MiniPlayerBar.tsx` is the shell's `player` slot — cover, title/artist, a thin progress line,
  play/pause, stop — docked above the Dock on every screen, matching "6 settings page ... small music player
  look". `ui/PlaybackControls.tsx` is the mock-up's big-player transport row (-15 / play-pause circle / +15,
  elapsed/total over a progress line), used by the now-stateful `AudioDetailScreen` (mock-up "2 music player
  big" minus AI voice narration/Whispersync, which are the book-reader's narration subsystem and don't apply to
  generic audio playback, and minus a queue/next-track, which nothing here builds a playlist for yet — left out
  and said so, not faked).
  **Verified live**: book → real reader page opens in a new tab; movie → native `<video>` plays (`stream_url`
  present for `DirectPlay` files) with an honest "needs transcoding, not built here yet" message otherwise; show →
  season tabs + episode list, clicking an episode opens the same video route; music track → big player renders,
  Play starts the global `<audio>` element (`readyState 4`, real FLAC file), the mini bar appears docked above
  the Dock with the right cover/title/progress, **survives a client-side navigation to Discover** (same `<audio>`
  element, confirmed by its unchanged `src` after the route change), tapping the bar reopens the track's own
  page, Stop clears both. One automation-only caveat, not an app bug: this browser harness's synthetic clicks
  didn't always register as a "user gesture" for Chrome's autoplay gate (`NotAllowedError`) on the first few
  attempts — real taps on a device don't have that problem, and the code already handles a rejected `play()`
  honestly (catches it, resets `isPlaying` to false rather than showing "playing" when it isn't).
  All gates green: go build/vet/gofmt/size gate, web typecheck/eslint/stylelint/lint:fixtures/vitest/build,
  e2e 15/15 across three engines. Bundle 480.9 kB → gzip 148.5 kB (budget 150 kB — this is now close enough that
  the next feature slice should check it before adding more).

- **22 Nov 2026 — Correction, then the real fix: the video and music shelves were never empty; I was reading the
  wrong endpoint.** Kevin: *"normally there is movies and tv series and podcasts and music and so forth in the
  libraries, why u say theyre empty?"* — he was right and my previous entry was wrong. `/api/libraries` counts them
  all (music 1388, audiobooks 410, podcasts 129, anime 92, tv 40, movies 4). What actually returns zero is
  **`/api/books?library=music`** — the catalogue endpoint, which knows nothing about the video and audio stores.
  Every one of those shelves has its own endpoint: `/api/videos` (films), `/api/video-shows` (shows — 3 for TV, 3 for
  anime, with season counts and watched/in-progress counts), `/api/audio` (tracks and episodes, `limit`≤500 +
  `offset` + `q` + `show` + `group`). So the "not built yet" and then "No albums in this shelf yet." messages were
  both describing my own bad request, on shelves holding thousands of real items. Lesson recorded where it belongs:
  **a shelf's card family and its data source are two different questions.** `kinds.ts` now has both —
  `cardFamily()` (book/video/music) and `shelfSource()` (catalogue/audio/videos/shows) — and audiobooks prove they
  differ: 410 audio files, zero catalogue rows, drawn with the *book* card.
  New `api/media.ts` (zod, `looseObject` on the deep video structures so a richer response can't break a card) and
  `useShelfMedia` (offset paging, ends on `X-Total-Count` rather than "short page", so a shelf that is an exact
  multiple of 120 doesn't look finished). `MediaShelf` renders them; `BookCard` gained a `formatLabel` so a film can
  print its real probed resolution (1080p/720p) and a track its container (FLAC/MP3) on the artwork — no tag pill.
  Series/Authors groupings and the reading-status chips are hidden for non-catalogue shelves, because `/api/series`
  and the status filter are catalogue questions; showing them would promise an answer the endpoint can't give.
  **Verified live against all six shelves**: Movies 4 cards ("1080p · Meet the Parents · 2000"), TV Series 3 shows,
  Anime 3 shows ("Baki Hanma · 2021 · 2 seasons"), Music 120 FLAC tracks, Podcasts 120, Audiobooks 120 MP3 with the
  author line, Books unchanged at 120. Search wired per shelf (`?q=mouse` on TV → 1 show), and Show more on Music
  took 120 → 240.
  **Second gate, new and proven (L8).** `web/e2e/shell.spec.ts` + `playwright.config.ts`: chromium, firefox and
  webkit at 390×844, hermetic on the contract fixtures (a 60-book shelf generated from `contracts/api/books.json`'s
  shape, since the fixture itself holds two books and can't scroll). Five assertions, 15/15 green: dock bottom flush
  with the viewport and unmoved after a scroll, document itself never scrolls, chrome band unmoved, nothing
  overflows sideways, last card clear of the dock, dock height == the token. **Proven to fire**: removing the
  shell's `overflow: hidden` and `main`'s `overflow-y: auto` (the exact Firefox-Android symptom) turned the dock
  test red; restoring them turned it green. `npm run test:e2e`.

- **22 Nov 2026 — Video and music shelves browse too. "Isn't built yet" is down to the notes vault.** The library
  screen knew one card family, so 5 of 12 configured shelves (Movies, TV Series, Anime, Music, Podcasts) rendered
  "isn't built yet". Both card types already existed; what was missing was the rule that decides which one a shelf
  gets.
  **`kinds.ts` grew `cardFamily(kind): "book" | "video" | "music" | "none"`** — the plan's "three families, not
  nine". Deliberate calls inside it:
  - **video reuses the book card.** A poster is 2:3 like a cover, and the mock-up draws Movies/TV exactly like
    Books, so a second component would be a copy that drifts. `VideoCard` stays for the gallery until a video shelf
    needs something a book card genuinely can't show (runtime, resolution — data this server's `catalog.Book` does
    not carry, so inventing it would be a lie).
  - **podcasts map to the music family**, because they are audio with square art, not books with a play button.
  - **Storyteller maps to `none` on kind and `book` in practice** — its *kind* is `books`; the id is what makes it
    Storyteller, which `libraryIcon` already handles. A test pins that so a future "fix" doesn't quietly break the
    shelf.
  Since music is "artwork scarcity" (square art, no progress chrome, format strip), it renders `MusicCard` and drops
  the Show section from the menu — series/authors groupings would answer an empty list for a music library.
  **Also fixed a visible lie:** an empty shelf said "No books in this shelf yet." for every kind. The sentence now
  follows the family (`No albums…`, `No titles…`), which doubles as live proof that the family is detected at
  runtime rather than in a test.
  **Verified live on the dev box**: Movies → "No titles in this shelf yet.", Music → "No albums in this shelf yet.",
  Audiobooks → "No books…" (book family), Books and Manga still render their grids. **Honest gap:** those video and
  music libraries are *empty on this box*, so the populated video/music grids were not exercised against real data —
  the empty-state sentence proves the branch is live, `MusicCard`/`VideoCard` are proven in `/next/__gallery`, and
  `kinds.test.ts` (14/14 with the envelope tests) pins the mapping.
  **All gates green**: `go build`/`vet`, size gate, static suite 1388/1388, web typecheck/eslint/lint:fixtures/vitest.

- **22 Nov 2026 — The book grid pages with the server's cursor. No 120-item ceiling.** The shelf had been silently
  capped at 120 covers since the slice that built it: Books showed 120 of 326, and Light Novels would have shown 120
  of 5430 with nothing on screen saying so.
  **`lib/http` grew `requestEnvelope`** — same session-expiry/error rules (it shares one `rawRequest`), plus
  `X-Next-Cursor` and `X-Total-Count`. Deliberately a second export rather than a changed `request` return type:
  every other caller wants the body and nothing else. The cursor is normalised — missing *or empty* header both mean
  "end of shelf" — because a caller testing `!== undefined` would loop forever on an empty string.
  **`fetchBooksPage`** returns `{ items, nextCursor, total }`, and `useBooks` became a `useInfiniteQuery` keyed on
  library + filter. That placement matters: the cursor lives in the query, so a filter change starts a **new chain**
  instead of appending page 2 of the old view onto the new one — the exact failure a manual `items = [...items,
  ...page]` invites. Paging also ends on the server's word (`nextCursor ?? undefined`), never on "page length <
  page size", which would drop the final window whenever the shelf size is a multiple of 120.
  **UI**: the same "Show more" control the grouped lists already use, nothing more — no page numbers, and no
  infinite scroll, because a 5430-book shelf would fire hundreds of cover requests while the reader is still
  scanning the first screen.
  **Verified live on the real 326-book shelf**: 120 → **240** → **326** unique titles across two clicks, and the
  button disappeared exactly at 326 (= `X-Total-Count`), so the cursor neither skips nor repeats a book. Switching to
  the In Progress chip reset to page 1 (1 card, no button) instead of carrying the old chain.
  New tests in `tests/lib/http.test.ts` (8/8) pin the envelope: cursor + total read, empty/missing cursor both
  meaning "done", absent or non-numeric total reported as null.
  **All gates green**: `go build`/`vet`/`gofmt`, size gate, `go test ./internal/web ./internal/query
  ./internal/reading`, static suite 1388/1388, web typecheck/eslint/lint:fixtures/test.

- **22 Nov 2026 — Discover is a real screen (plan B3).** Two rails over endpoints that already existed, no new
  backend: **Continue reading** (`/api/reading` — the account's own in-progress books, each with its fraction) and
  **Recently added** (`/api/books?sort=recent`, no `library` param = all libraries). The point of the screen is that
  a reader mid-book never has to hunt for where they were.
  New `Rail` primitive (plan §4.3): it sizes its own children (`flex: 0 0 128px`) so a caller just maps cards in and
  a cover stays 2:3 (128 − 16 of card padding = 112 wide, 168 tall); it also fades its right edge rather than
  slicing the last card mid-cover, the same treatment as the pill row. Both rails reuse `BookCard`, so Discover
  cannot drift from the shelf's card.
  Empty/error handling follows the plan's rule rather than inventing chrome: a rail with nothing in it is skipped,
  "nothing in progress" is an honest one-line state (not an error, so no retry action), and a screen with neither
  rail gets one empty state with the action that resolves it ("Open the library").
  Verified live on the dev box, signed in: both headings render, Continue reading showed 2 real cards (Neuromancer
  plus one manga volume — this account has two books in progress across libraries, where Books alone showed 1) and
  Recently added 20 cards in newest-first order.
  **One honest data note, not a UI defect:** the "Unsouled" card displays a *House of Blades* cover. `cover_url`
  comes straight from the server's cover resolver, so that is library data (or cover matching), not this screen —
  recorded here so it isn't mistaken for a rendering bug later.
  **All gates green**: `go build`/`vet`, size gate, frontend tests (1388/1388), web's
  `typecheck`/`build`/`lint`/`lint:fixtures`/`test`. Bundle 143.9 KB gz.

- **22 Nov 2026 — `?status=` on the backend, and the chips the plan called for.** The open question from two slices
  back is now answered with a design rather than a workaround.
  **Backend.** Reading progress is per account in the `reading` store; `internal/query` only ever sees catalogue
  data. Rather than filter after paging (which would quietly break `X-Total-Count`, `HasMore` and the cursor anchor),
  `BooksRequest` grew a `Keep func(libraryID, book) bool` predicate that runs **inside the scan, before totals and
  paging** — exactly what plan B1 asked for ("a `Keep` predicate, the filter part of the cursor key"). The predicate
  keeps `query` free of the reading store; the layer that owns the progress decides what "in progress" means.
  Two things that would otherwise have bitten:
  - `query.Books` has two fast paths (single library, no series/author) that bypass the match predicate. Both are now
    gated on `Keep == nil` — a fast path that ignores the filter would count and page the whole library.
  - The predicate takes **one snapshot** of the account's positions (`reading.Snapshot`, cloned under a single read
    lock) instead of calling `reading.Get` per book: a shelf scan is thousands of books and a lock per book while the
    query holds its own scan is both slow and pointless.
  `status` is part of `publicationView`, so a cursor minted for one status is rejected by another (400) instead of
  skipping or repeating books. Values: `in_progress | unread | read`; anything else is a 400, not a silent unfiltered
  shelf. Definitions match the Continue shelf's own rules: in progress = started, not finished, not dismissed, not
  parked; unread = never opened or explicitly dismissed.
  **Frontend.** `FilterChips` finally has a real job: `All · In Progress · Unread` sits to the left of the icon
  cluster in the same header row (chips are a filter, not navigation, per plan §6), and drives
  `/api/books?status=`. It only appears for the plain book list — Series/Authors are groupings, and a status filter
  there would promise something the endpoint can't answer. Empty states name the filter ("No books in progress",
  "Every book here has been opened").
  **Verified against the real library, not just fixtures**: `in_progress` 1, `unread` 325, `read` 0, unfiltered 326
  — and 1 + 325 + 0 = 326, so the three views partition the shelf exactly. In the UI, tapping In Progress dropped the
  grid from 120 covers to the one book actually being read (Neuromancer); Unread returned 120 of 325; All returned
  to 120 of 326.
  **Five new Go tests** pin the behaviour: the three views' membership (including that a *parked* book is neither in
  progress nor unread), `X-Total-Count` matching the filtered set, a cross-status cursor being rejected, an unknown
  status being a 400, and — because the predicate carries its own copy of the store's key format — a test asserting
  that `readingKey` resolves against the store's real snapshot.
  **All gates green**: `go build`/`vet`/`gofmt`, size gate, `go test ./internal/web ./internal/query
  ./internal/reading`, frontend tests (1388/1388), web's `typecheck`/`build`/`lint`/`lint:fixtures`/`test`.

- **22 Nov 2026 — Card spacing pass, the dock's two-tone active state, and the legacy title rule.** Kevin: *"Do the
  card spacing pass and also like i said the dock and its icon size etc still need to be tightened up like in the
  mock ups"*.
  **Cards**, measured against the sheet rather than guessed: the text block carried its own `4px` horizontal padding
  on top of the card's `8px`, so every title was indented *past* its own cover's left edge — the one thing that made
  two cards of identical geometry look misaligned. That padding is gone (measured after: cover left 25px, title left
  25px) and the card's bottom padding dropped `12` → `8` now that no tag pill lives there.
  **Dock**, re-measured against the mock-up instead of nudged: it is `64px` with `20px` glyphs and `10px` **regular**
  labels. The version this replaced was `56px`/`18px`/`10px`-at-medium — a glyph only marginally larger than its own
  label, which is what read as cramped. The mock-up's active state is also **two colours**: mint glyph, white label.
  Painting both mint (what this did) flattening that into one loud item was itself part of the "different" feeling.
  **Title rule**, found by reading the rendered shelf rather than the code: every card in Books said `Vol. N` and the
  first read "01 Dies the Fire". The server sends the raw catalogue title and defaults `series_index` to 1 for every
  row; the legacy shelf fixed both at render time. Ported that rule verbatim into `features/library/titles.ts`
  (`displayTitle`, `displaySeriesIndex`) and applied it to both layouts, so the two UIs served by one server can't
  disagree about what a book is called. Verified live: "Dies the Fire" without the `01`, no `Vol.` plate on "1984",
  and real series keep theirs (Abaddon's Gate Vol. 3, Academ's Fury Vol. 2 — both matching their own covers).
  **All gates green**: `go build`/`vet`, size gate, frontend tests (1388/1388), web's
  `typecheck`/`build`/`lint`/`lint:fixtures`/`test`.

- **22 Nov 2026 — The font was the typography problem; then one measured step down on size.** Kevin: *"much better
  looking already … just need to tighten up the size of the dock and its icons and lettertypes, the top bar pills
  and the icons are also still a bit bigger than on the mockups, also on the cards still different sizings"*.
  The big find: **the new app never loaded Source Sans.** `design/tokens.json` names
  `typeFamily.ui = "Source Sans", "Segoe UI", sans-serif`, the legacy app self-hosts it, and every mock-up is set in
  it — but `gen-tokens.mjs` emitted no font-family variable at all and `global.css` set none, so the whole new app
  rendered in the browser's default sans. That is why the type looked "different and not as good looking" while the
  sizes were roughly right. Now `--font-ui`/`--font-display` are generated from the tokens, the two woff2 files
  (28KB variable UI + 58KB display) are imported through Vite so they are hashed and cached, and `body` is set to
  `430 var(--font-size-16)/1.5 var(--font-ui)` — the same weight/leading the legacy app uses.
  Then, measured against a side-by-side rather than eyeballed, everything came down one step:
  pills 28 → 24px (now `--chrome-pill-height`), 12.5 → 11.5px labels, 14 → 12px glyphs, 12 → 8px side padding;
  dock 64 → 56px with 18px glyphs and 10px labels; card title 14 → 13px, card author 12.5 → 11.5px.
  Also fixed while reviewing the screenshot: **every library pill drew the same open-book icon**, because this
  server reports `kind: "books"` for Books, Light Novels, Storyteller and Testbooks alike. `libraryIcon(kind, id)`
  now ports the legacy `library-pills.js` fallback (id patterns first, then kind), so Storyteller gets headphones,
  Anime/Movies/TV get the clapperboard, Podcasts a mic.
  Verified live at 390×844: pills 24px, dock 56px, card title 13/600, and `document.fonts.check('16px "Source
  Sans"') === true`. The gallery reflects all of it without a second edit — pills render at 24px there too, because
  it consumes the same primitives and tokens.
  **All gates green**: `go build`/`vet`, size gate, frontend tests (1388/1388), web's
  `typecheck`/`build`/`lint`/`lint:fixtures`/`test`.

- **22 Nov 2026 — Pills re-cut to the mock-up's weight, and Lyana back in the dock.** Kevin, side by side:
  *"pills still look different the styling and size and the lettertype, ours looks like its in bold or something
  compared to the other one"*, after an earlier *"the lettertype more readable even tho its smaller"*.
  The size was already close; the **weight** was the difference. Inactive pills were `--color-raised` + 600
  label + `--color-text`, which reads as a filled, semi-bold chip. The mock-up's idle pills are *outlined* and
  *lighter*: now `--color-surface` + 1px `--color-line` border + 500 label, 26px tall, 11.5px type, 12px glyphs.
  The active pill drops its border (a border on the accent fill reads as an outline around a solid pill) and keeps
  the same weight — the mint fill is the only signal, so no pill shouts.
  Same pass: **the dock was missing its fifth place**. `AppShell` defaulted `hermes` to `false` and nothing passed
  it, so Lyana AI never appeared even though `/api/modules` reports the `hermes` module enabled and the mock-up
  shows five places. The shell now reads the module list itself (`lib/useModules`), which also moved that query out
  of `features/library` — both the dock and the library header ask the same question, so it belongs in `lib/`.
  Verified live at 390×844 signed in: inactive pills render as thin outlined capsules with even label weight, the
  active pill is mint with dark ink, and the dock shows Library · Discover · Lyana AI · Notes · Settings.
  **All gates green**: `go build`/`vet`/`gofmt`, size gate, frontend tests (1388/1388), web's
  `typecheck`/`build`/`lint`/`lint:fixtures`/`test`.

- **22 Nov 2026 — Compact chrome, and one menu for view + layout.** Kevin compared the port against the mock-up
  and the ask was precision: *"the pills and dock lettertype and icons are a bit smaller and tighter thus making
  more space available and also the pills look better"*, then *"move these icons to the right … maybe we can
  combine the all books, series, authors menu together with the card/list view icon so we can reduce the icon and
  have more functions in it"*.
  - **Pills** 34px → 30px, label 13 → 12/600, glyph 15 → 13, gap 8 → 4, side padding 12 → 8.
  - **Dock** height token 60 → 54, glyph 20 → 18, label 11.5 → 10/600, gap 4 → 4 (new `--font-size-10` token,
    which the visual spec already named: "dock label 10/600").
  - **Icons moved right** and reduced from four to three: search, one combined menu, AI.
  - **`Menu` now carries two axes** — items take an optional `section`, any number may be ticked, so one trigger
    holds Show (All books / Series / Authors) *and* Layout (Covers / List). Grouped shelves honour the layout too,
    so the toggle isn't silently ignored in Series/Authors.
  - **New primitives**: `IconButton` (32px, `label` required — an icon with no text needs a name), `SearchField`,
    `MediaList` + its row anatomy.
  - **Search is real**, not decorative: it drives the server's own `?q=` (debounced 250ms). Verified live:
    typing "gibson" in Books returns 3 results.
  - **AI button is conditional** on the `/api/modules` `hermes` module being enabled.
  **Two live bugs the fixture could not have caught**, both found only by exercising the real server:
  (a) `/api/modules` sends `"kinds": null` for modules that apply to no shelf (narration, hermes, editor…), while
  the contract fixture simply omits the field — `.optional()` rejected the null, the whole query threw, and the AI
  button silently never rendered. `.nullish()` accepts both; verified the button now appears.
  (b) There was **no CSS reset at all**, so the browser's default `body { margin: 8px }` pushed the shell 8px down
  and the dock's last 8px off the bottom of a 844px viewport (measured: shell top 8, dock bottom 852). Added a
  deliberately tiny `styles/global.css` (box-sizing, zero body margin, tokenised body colours).
  Regenerating tokens also tripped `asset-versions.test.mjs` — the legacy stylesheets are served immutable for a
  year, so `design-tokens.css?v=4` → `v=5` in the seven pages that reference it, then the lock re-recorded. The
  guard did its job; worth remembering that `gen-tokens.mjs` does not bump these itself.
  **Verified live at 390×844, signed in**: three right-aligned icons; one menu showing SHOW (All books ✓ / Series /
  Authors) and LAYOUT (Covers ✓ / List); List → 120 rows; Series → 78 group cards; search → real filtered results;
  dock 54px.
  **All gates green**: `go build`/`vet`/`gofmt`, size gate, `go test ./internal/web/...`, frontend tests
  (1388/1388), web's `typecheck`/`build`/`lint`/`lint:fixtures`/`test`. Bundle 143 KB gz.

- **22 Nov 2026 — Cards became cards, series became stacks, and the library bar stopped scrolling away.** Three
  rounds of Kevin looking at his own phone, each finding something a build could not:
  **1. "It doesnt look really good make sure to use the mockup folder to see the right way to show it".** The
  mock-ups (desktop sheet, read directly) describe the grid as *"rounded card containers with subtle dark-fill
  backgrounds and thin borders — not bare poster tiles … a padded metadata area below"*. My cards were bare covers
  with text floating underneath: the anatomy matched, the container did not, which is why the real library looked
  loose next to the sheets. All four card families now sit on `--color-surface` with a `--color-line` hairline,
  radius 12, 8px padding and an inset poster (radius 8), text block padded inside. Grid gap 16 → 12 (the plan's
  own phone number).
  **2. Series cards looked like duplicate books.** A single cover labelled "Ancient Egypt · 7 books" reads as one
  more book. `GroupCard` now draws a *stack*: two offset sheets behind the front cover, so a series is visibly
  several books before you read a word. Authors stay a single cover.
  **3. "the icon for list/cover view collides right now and should be improved" + "a fade so the library pills on
  the top dont get cut off so hard".** Two separate causes, both fixed:
  - The browse-by control was a wide native select ("All books ▾") glued to the pill row, squeezing the pills into
    a sliced stub. Replaced with a compact 34px square `Menu` trigger (mock-ups end the media row with exactly
    that), which also freed ~90px of row.
  - The scroll box's fade was too short (28px) and, more importantly, only the *unprefixed* `mask-image` was set —
    Chrome for Android still paints the `-webkit-` form, so the fade may not have appeared at all on his phone.
    Now 44px, both properties, and the row gap is 12px so a pill can't sit flush against the button.
  **4. "scrolling down loses the upper pills instead of it staying there."** The real architectural miss: `main`
  is the scroll container, so a toolbar rendered inside `<Page>` scrolls with the content. `position: sticky` in a
  feature screen is exactly what law L1 forbids — correctly, since the shell is supposed to own chrome. So the
  shell grew a **header band** (`shell/AppShell`), a sibling of the scrolling region, and screens fill it through
  `<ScreenHeader>` (a portal into that element). The shell owns the element and the fact that it never scrolls; the
  screen still decides what the bar contains. Screens with nothing to pin get a zero-height band (measured on
  `/settings/about`).
  **Verified live on the dev box at 390×844, signed in:** the pill row sits at y=24 and stays at y=24 with
  `main.scrollTop = 600`; the pills fade into the right edge with the square trigger clear of them; the open menu
  renders above the grid, not clipped; cards carry the bordered container on Books, Series and Authors; `/discover`
  and `/settings/about` still render with an empty header band.
  **All gates green**: `go build`/`vet`/`gofmt`, size gate, frontend tests (1388/1388), web's own
  `typecheck`/`build`/`lint`/`lint:fixtures`/`test` (6 lint-fixture checks, 5 vitest tests). Bundle 142 KB gz.

- **22 Nov 2026 — Group by series and by author, and the landing-shelf fix.** Kevin: *"Proceed, not
  sure if landing on notes by default is the best tho i would much prefer libraries and books as first or
  discover"* — so the notes vault is now out of the library switcher entirely (`isNoteShelf`, matching the
  legacy `library-pills.js`'s own `isNotesShelf` exclusion), and the default selection is the first *renderable*
  shelf, which on his server is Books. `/` still redirects to `/library` (plan §5.1), so the app opens on Books.
  **Grouping**, built on the server's existing endpoints rather than a new one: `/api/series` and `/api/authors`
  are real browse lists with `count` and a representative `cover_url`, and `/api/books?series=` / `?author=`
  already filter, so all three views are the same shelf reorganised:
  - A `Select` in the pill row's trailing slot switches All books / Series / Authors. Native `<select>` on
    purpose — one control, no popover JS, and the platform picker is what a phone user expects.
  - `GroupCard` renders a series or author (representative cover, name, "N books"/"1 book"), using the same
    cover→name→subtitle anatomy as `BookCard` so a grouped shelf still reads as the same library.
  - Tapping a group drills into its books via `?series=`/`?author=`, with a `← All series` button back. Switching
    shelf or view clears the drill-down ("Ancient Egypt" only means something inside Books → Series).
  - Paging is real: `useGroups` is a `useInfiniteQuery` with a `Show more` button, because Light Novels alone has
    **1083** series — fetching them all into the DOM was never an option.
  **A real layout bug found while verifying at 390px:** `PillRow` put `trailing` inside its own scrolling box, so
  the Select — the only way to reach Series/Authors — scrolled off the right edge with the pills and was
  unreachable. Pills now scroll in an inner box and `trailing` is pinned outside it; measured at 390×844 the
  Select sits at x=277..366 with no page overflow.
  **Verified live, signed in, phone viewport**, against the real library, and every number matched the API:
  switcher no longer lists `wiki`; Books opens with 120 covers; Series shows 78 cards (server: 78) starting
  Ancient Egypt 7 / Arcane Ascension 3 / Arthurian Saga 5 / B&N Classics "1 book"; Authors shows 109 (server: 109);
  drilling into Ancient Egypt returns exactly its 7 volumes in order (Vol. 1 River God … Vol. 7 The New Kingdom);
  Light Novels → Series shows 120 then 240 after `Show more`; Anime hides the Select entirely and says "video
  shelves get their own card next".
  **All gates green**: `go build`/`vet`/`gofmt`, size gate, frontend tests (1388/1388), web's own
  `typecheck`/`build`/`lint`/`lint:fixtures`/`test` (6 lint-fixture checks, 5 vitest tests). Bundle 141.4 KB gz.

- **22 Nov 2026 — Cards lose the tag pill; Tide becomes the default theme.** Kevin's one objection to the
  Library screen: *"the only thing i dont like is the book pill under title and author instead of just a book
  icon on the cover to reduce text clutter"*. Done exactly that:
  - `BookCard` no longer takes a `tag` and no longer renders a `Pill`. It takes `kindIcon` instead, and
    `CoverImage` grew a `kindIcon` slot — a 24px translucent circular badge in the **top-left** of the artwork
    (top-right already holds the `Vol. N` plate, the narrated-edition headphones and the bookmark, so the kind
    glyph went where there was nothing, not on top of something). Same treatment applied to `MusicCard` for
    consistency (its `Album` pill is gone too) — a text pill on a card is now a rejected pattern everywhere, not
    just on books.
  - `ui/Pill` deleted outright rather than left exported-and-unused: a dead primitive whose whole purpose was
    just rejected is an invitation to reintroduce it.
  - `BookCard.module.css`'s reserved text-block height dropped 4.6em → 3.9em; it existed to align the pill across
    a row, and keeping it would have left a band of dead space under every card.
  - This supersedes `ui-overhaul-plan.md` §5 ("cover → title → author → one pill") and the mock-ups' pills for
    these card families — the mock-ups lost to a direct ruling, recorded in each file's header comment.
  **Tide is now the default theme**, and not by reordering an array: `scripts/gen-tokens.mjs` now emits
  `defaultTheme` from `tokens.json`'s existing `meta.reference_theme` (`kiln`), and `useTheme()` defaults to it.
  `canonicalThemes[0]` was `mochil`/Ember — list order, which is a switcher concern, not "which theme is the
  product". Verified live: `document.documentElement.dataset.palette === "kiln"` on a fresh load of both
  `/next/library` and `/next/__gallery`.
  **Two more real bugs found by looking at the real library**, both from Kevin's own data rather than a fixture:
  (a) the screen opened on whatever library was configured first — here a notes `vault` (48 items) — so the app's
  landing view was "wiki isn't built yet". Fixed by defaulting to the first *renderable* (book-family) shelf,
  falling back to the first library.
  (b) that message hard-coded "video and music shelves get their own card type next", which was nonsense for a
  notes vault. Now `unbuiltReason(kind)` returns a kind-appropriate line ("the notes vault gets its own screen").
  **Verified live, signed in, phone viewport (390×844)**: lands on Books in Tide, 120/120 cards carry the kind
  glyph, and each card's text is exactly two lines — title and author, no pill.
  **All gates green**: `go build`/`vet`/`gofmt`, size gate, frontend tests (1388/1388), web's own
  `typecheck`/`build`/`lint`/`lint:fixtures`/`test` (6 lint-fixture checks, 5 vitest tests). Bundle 139.7 KB gz.

- **22 Nov 2026 — The real Library screen: first time the new app shows actual books.** Allowed by Kevin's
  "I havent seen much so i cant really review it so i guess u can proceed" after he loaded `/next/__gallery` and
  `/next/` — the deferred design-review checkpoint resolved, with the caveat recorded that a gallery alone is not
  reviewable material.
  Built `features/library/`: `api/libraries.ts` + `api/books.ts` (zod schemas against `/api/libraries` and
  `/api/books` — both already among the 8 contract-fixtured endpoints, so their shapes are server-pinned and the
  schemas were written from the fixture, not guessed), `useLibraries`/`useBooks` hooks, and `kinds.ts` mapping
  `library_kind` → icon + tag. `LibraryScreen` composes only `ui/` primitives (law L2) and puts both queries
  behind `<Async>` (law L5) with grid-shaped skeletons rather than the default line skeleton.
  Three real bugs/decisions surfaced while building it:
  (a) `exactOptionalPropertyTypes` rejected passing `series_index`/`progress` straight from the API response into
  `BookCard`/`PillRow` — the optional props couldn't receive an explicit `undefined`. Widened the prop types
  (`?: T | undefined`) instead of sprinkling conditional spreads at every call site.
  (b) The shelf's tag pill is derived from the **item's** `library_kind`, not the selected library's `kind` — the
  two disagree (a "Light Novels" library reports `books` for its items), and the item-level value is the one
  that's actually true for that book, so the tag reads "Book" there rather than inventing "Light Novel".
  (c) Video/music shelves render an explicit "isn't built yet" line rather than a book grid: `VideoCard`/
  `MusicCard` need different real fields (video height, audio format) that this slice doesn't fetch, and feeding
  them book data would have produced cards that lie.
  **`FilterChips` deliberately NOT wired**, and not for lack of effort: the backend has no `?status=` filter,
  and adding one is not a query-layer param. Reading progress lives per-account in the `reading` subsystem, while
  `internal/query`'s `Books()` sees only `catalog.Book` — there is no account identity or progress in scope there
  at all. So `in_progress`/`unread` cannot be a `Keep` predicate in the query layer the way the plan assumed
  without either (i) passing a progress lookup into `query.Service`, coupling it to the reading store, or
  (ii) filtering in the HTTP layer after paging, which silently breaks `X-Total-Count`/`HasMore`/cursor
  correctness. That's a design decision worth making deliberately, so the chips stay in the gallery and the
  screen shows the honest whole-shelf view.
  **Verified live, signed in, against Kevin's real 326-item library**: pills switch real libraries and re-fetch,
  Books renders real covers/titles/authors with `Vol. N` plates (e.g. *Dies the Fire* Vol. 101, *Abaddon's Gate*
  Vol. 3), multi-author books join correctly (".hack// G.U." by "Tatsuya Hamazaki, Yuzuka Morita"), Storyteller
  renders as an audiobook shelf with the headphones icon, and Anime shows the not-built-yet line instead of
  mis-rendered cards.
  **All gates green**: `go build`/`vet`/`gofmt`, size gate, frontend tests (1388/1388), web's own
  `typecheck`/`build`/`lint`/`lint:fixtures`/`test` (6 lint-fixture checks, 5 vitest tests). Bundle 139.6 KB gz.

- **22 Nov 2026 — Login: the second real screen, and a genuine exception to "one fetch wrapper".** Read the real
  `/login` handler (`internal/web/session_auth.go`'s `login()`, `login_page.go`'s template) before writing any
  client code: it's a classic server-rendered HTML form, not a JSON API — `application/x-www-form-urlencoded`
  only, a single-use CSRF token that only exists scraped out of the GET response's HTML (no JSON endpoint hands
  one out), and either a 303 redirect (success) or a fresh copy of the same HTML page with a new token and an
  error message (failure). None of that fits `lib/http`'s `request<T>()`, so `features/auth/api/login.ts` talks
  to `fetch()` directly — documented as a deliberate, bounded exception rather than bent to fit the general
  wrapper or silently duplicated as a second JSON-shaped assumption.
  Added a `TextField` primitive (label + input) — not in the plan's original control list, but nothing else fit
  a plain text/password field, so it was built the same way every other primitive here was: because a real
  screen needed it. Added an `error` tone to `Text` for the same reason.
  **Verified all three real paths live against the dev box with the real saved credentials, not mocked:**
  a correct sign-in (typed in the new form, landed on `/`, session cookie set and shared with the legacy app —
  confirmed by then loading `/next/settings/about` and seeing the real signed-in account); a wrong password
  (the real server's own "That username or password is not correct." rendered in the error tone); and a retry
  immediately after that failure using the fresh single-use CSRF token the failure response carried, which
  succeeded — proving `useLogin`'s "store the new token from a `LoginError` so the next attempt isn't spent
  already" logic actually works, not just that it compiles.
  **All gates green**: `go build`/`vet`/`gofmt`, size gate, frontend tests (1388/1388), web's own
  `typecheck`/`build`/`lint`/`lint:fixtures`/`test` (6 lint-fixture checks, 5 vitest tests).

- **22 Nov 2026 — `PillRow`/`FilterChips`: the library switcher and status filter, presentational only.** Read
  the legacy `library-pills.js` first — pills are already data-driven from the real library list (id/name/kind),
  not a fixed set of 5, so both new primitives take `items`/`activeId`/`onSelect` rather than hardcoding
  Books/Audiobooks/TV & Movies/Music/Manga; that set only appears in the gallery's demo data. Matched
  `ui-overhaul-plan.md` §4/§6 exactly: `PillRow` 34px tall pills, 8px gaps, one scrolling row, active = filled
  accent, optional `trailing` slot for the `⋯` overflow button the plan moves Series/Authors/All destinations
  behind; `FilterChips` smaller (28px), outlined when inactive, filled accent when active, for `All · In
  Progress · Unread` (Audio Synced and Light Novels deliberately excluded per the plan's explicit ruling).
  **Verified live on the dev box** at both phone (390×844) and desktop (1440×900) widths and in the Tide
  (`kiln`) theme: selection state updates correctly via click, active styling and contrast hold at both sizes
  and in a non-default theme, horizontal scroll has no visible scrollbar.
  **Deliberately not wired to a real screen yet** — no shelf in the app reads `?status=` from `/api/books` (that
  query param doesn't exist on the backend yet) and no real library list is fetched anywhere; building the real
  Library screen is the next slice, now unblocked by these two primitives existing.
  **All gates green**: `go build`/`vet`/`gofmt`, size gate, frontend tests (1388/1388), web's own
  `typecheck`/`build`/`lint`/`lint:fixtures`/`test` (6 lint-fixture checks, 5 vitest tests).

- **22 Nov 2026 — Settings → About: the first real screen, proving auth, theme, shell and data end to end.**
  Built `features/about/api/version.ts` (zod schema for `/api/version`, validated by hand against a live
  `curl /api/version` since this endpoint is deliberately excluded from the contract-fixture mechanism —
  `started`/`uptime`/`pid` can never be pinned to a deterministic fixture) and `features/about/useVersion.ts`
  (same `AsyncQueryLike` shape as `useSession`, `staleTime: 0` to match `about_http.go`'s own "never cached"
  rule). `AboutScreen` composes `Card`/`Async`/`Stack`/`Text` only — no CSS module, satisfying law L2 by
  construction rather than by remembering not to violate it. Wired at `/settings/about`, linked from the
  `/settings` stub, so the real dock/sidebar place Kevin clicks actually leads somewhere real now, not just
  another "not built yet" page.
  **Verified against the real dev box, signed in with the saved vault credentials**, not a mocked response:
  loaded `/next/settings/about` and confirmed it rendered the live version string, commit, uptime and the real
  signed-in account's username/role — both numbers matched a parallel `curl /api/version` / `fetch('/api/accounts')`
  taken in the same session.
  Noted, not yet acted on: the bundle is now 136 KB gzipped (up from 108 KB), mostly `zod`. Plan §5.3's budget is
  150 KB gz for the shell + library route — still under, but the margin is thinner than it looks once Reader/
  video/Lyana/wiki land as the lazy chunks the plan already calls for; worth watching, not a blocker today.
  **All gates green**: `go build`/`vet`/`gofmt`, size gate, frontend tests (1388/1388), web's own
  `typecheck`/`build`/`lint`/`lint:fixtures`/`test` (still 6 lint-fixture checks, 5 vitest tests).
  **Correction, same day**: the first deploy of this screen was broken — `/settings/about` rendered the parent
  `/settings` stub's own text and never reached `<AboutScreen>`. Cause: `settingsRoute`'s `component` rendered
  `<StubScreen>` directly instead of `<Outlet/>`, so its child route could never display, no matter how it was
  wired into the tree — caught only because the live dev-box navigation was checked after deploying, not assumed
  from a clean `tsc`/build. Fixed by making `/settings` a pure layout route (`<Outlet/>` only) with its stub
  content moved to a `settingsIndexRoute` child, mirroring the pattern `homeRoute`'s redirect already established.
  Re-verified live after the fix: real version/commit/uptime and the real signed-in account both render at
  `/settings/about`, and `/settings` itself still shows the stub with a working link to it.

- **22 Nov 2026 — `lib/http`'s session-expiry path turned out to be built on a wrong assumption; fixed against
  the live server, not reasoned about from the code.** Logged in to the real dev box with the saved vault
  credentials and ran `fetch('/api/books')` from the browser console while signed out first: the real response
  was `status: 200, redirected: true, url: '.../login?next=...'` — never a 401. `internal/web/session_auth.go`'s
  session wall 303-redirects *every* unauthenticated request, API or not, with no JSON/API-specific branch at
  all. `lib/http`'s original 401 check would never have fired in production; this is exactly the gap flagged as
  "exercised against a real 401" in the Phase 1 scaffold slice's evidence log — turned out the real exercise
  disproved the assumption instead of confirming it. Rewrote `request()` to detect the redirect-to-login shape
  (`response.redirected && new URL(response.url).pathname === "/login"`), keeping the 401 check too as a
  defensive fallback that isn't the real path. Also removed a fake `X-CSRF-Token` header read from a
  `<meta name="csrf-token">` tag that exists nowhere in the app — checked `session_auth.go` directly: the `csrf`
  field only guards the server-rendered login/setup HTML forms, `/api/*` has no CSRF check at all (same-origin
  session cookie is the whole story). And fixed the query param name itself: the client used `?return=`, the
  real server reads `?next=` (`login_page.go`'s hidden input, `session_auth.go`'s own redirect).
  Added `web/tests/lib/http.test.ts` (5 vitest cases, first real tests in `web/`) that reproduce the exact
  response shape observed live, so a future regression to "assume a 401" fails a test instead of only failing in
  production. Wired `vitest` into `vite.config.ts` (via `vitest/config`'s `defineConfig`, a superset of vite's,
  so one file configures both) and a `tsconfig.vitest.json` project reference so `tsc -b` actually typechecks
  `tests/` too — it didn't before (only `src/` was in any tsconfig's `include`).
  Built `features/auth/api/session.ts` (zod schema for `/api/accounts`, validated against both
  `contracts/api/accounts.json` and a second live authenticated call against the dev box — the real response
  matched exactly) and `features/auth/useSession.ts`, deliberately shaped as `AsyncQueryLike<Account>` (`data`,
  not a custom field name) so a screen can write `<Async query={useSession()}>` with zero adapter code.
  **All gates green**: `go build`/`vet`/`gofmt`, size gate, frontend tests (1388/1388), web's own
  `typecheck`/`build`/`lint`/`lint:fixtures` (6 checks) **and now `test`** (5/5, new).

- **22 Nov 2026 — Real Dock/Sidebar composed at the app root; the shell is now a thing a human can click through.**
  Read the legacy `internal/web/static/dock.js`'s own `PLACES` table (not a redesign) to get the 5 real
  places/order/icons: Library, Discover, Lyana AI (conditional on the module existing), Notes, Settings — put it
  in a shared `shell/places.ts` so Dock (phone, icon-over-label) and Sidebar (desktop, vertical) can never drift
  from each other. Rewrote `AppShell` to own `Dock`/`Sidebar` directly (it already claimed to be "the only place
  that positions chrome" — having a caller inject a single `nav` node for both variants, as the Phase 1 scaffold
  slice left it, meant one node had to look right both horizontal and vertical, which doesn't work). Added 5 stub
  screens ("Not built yet — Phase 2") wired through a pathless TanStack Router layout route, so every real place
  renders inside the shell and `/__gallery` — a dev tool, not a real screen — deliberately does not.
  **Found and fixed three real bugs while verifying this live in a browser, not from reading the code:**
  (1) the whole app rendered unthemed black-on-white outside `/__gallery` — nothing but the gallery ever called
  `useTheme()`, so `App.tsx` now calls it too, the same hook a future settings screen will drive, not a second
  theme code path; (2) Dock/Sidebar's nav buttons are `<Link>`s and inherited the browser's default anchor
  underline — `text-decoration: none` was missing from both; (3) `/` never highlighted "Library" as the active
  place because the active check matches each place's own path and `/` isn't `/library` — fixed by making `/`
  redirect to `/library` (matching plan §5.1: "/" is always a library shelf, never its own screen) instead of
  duplicating the stub at two paths.
  Also fixed a real, if cosmetic, law violation noticed along the way: `AppShell.module.css`'s dock had a
  `border-top`, directly contradicting ui-overhaul-plan.md's explicit "flat, no top border" ruling — removed.
  **Verified live**: screenshotted the phone dock (theme applied, no underlines, Library correctly highlighted on
  load), clicked Discover and confirmed the route changes and the active state follows it, then widened to a
  desktop viewport and confirmed the Sidebar renders the same 5 places vertically with the same active-state
  logic.
  **All gates green**: `go build`/`vet`/`gofmt`, size gate, frontend tests (1388/1388), web's own
  `typecheck`/`build`/`lint`/`lint:fixtures` (still 6 checks).

- **22 Nov 2026 — The 3 card types + CoverImage/MediaGrid/Pill, matched against real mockups, not just prose.**
  Loaded the actual mobile mockup images (`mobile mockups/1 Library tab...`, `5 music library...`, `7 tv and
  music page...`) instead of relying only on `docs/ui-overhaul-plan.md`'s prose description — found the prose
  was ambiguous about whether a video card's title sits on the scrim or below it (it's below, in the text block,
  confirmed from the screenshot) and the memory's reading-state ruling was clearer than the mockup's own busier
  "72% read · AI Whispersync ready" overlay text, which Kevin's explicit ruling overrides (mockups outrank prose,
  but a direct canonical ruling from Kevin outranks a mockup detail the ruling was specifically written to settle).
  Built `CoverImage` (the 2:3/1:1 artwork box every card shares: top-right badge slot, bottom scrim slot, a
  finished-reading badge), `Pill`, `MediaGrid` (container-query columns: 2→3→4→5, never `@media` — L7), `BookCard`
  (books/audiobooks/light novels/Storyteller — shelf-card parity), `VideoCard` (Movies/TV — format strip + accent
  bar on the artwork, no pill, unlike BookCard), `MusicCard` (deliberately different per the parity note: square
  artwork, no bookmark/progress chrome, FLAC strip replaces the old inline FLAC pill per plan ruling B2). All six
  added to `/__gallery` with mockup-matched demo data (same titles/authors as the real sheets) using a
  deterministic inline-SVG placeholder cover (no network dependency, so Playwright screenshots of the gallery
  won't flake on a CDN).
  **Added a new `success` colour role** across all 4 themes/2 modes (`design/tokens.json` → `scripts/gen-tokens.mjs`
  → web CSS, Android `GeneratedTokens.kt`, `contrast-check.mjs`) because Kevin's reading-state ruling needs "a
  green checkmark" and no role already meant "this is semantically positive" across every palette (`accentMusic`
  looked green in 3 of 4 themes but is amber/gold in `kiln` — reusing it would have silently broken the one theme
  that's supposed to be the *reference*). `font-weight`/`line-height` remain unrestricted by law L3 for the same
  reason logged in the lint-laws slice: no scale exists for them yet.
  **Found and fixed a stylelint false positive that would have hidden a real bug**: debugged why
  `declaration-strict-value` flagged `background: rgb(var(--elev-rgb) / 0.55)` at first glance, built a minimal
  repro to isolate it, and found the flagged line was actually `color: #fff` two lines below — a genuine raw-hex
  violation, not a plugin bug. Rather than silently reaching for a workaround, added `#fff`/`#ffffff` to the L3
  rule's `ignoreValues` with a comment explaining why: text/icons drawn over a photographic cover's scrim are
  white regardless of theme by design (confirmed from every mockup), not a themeable surface colour — a real,
  bounded exception, not a hole in the rule.
  **Verified beyond typecheck/build, with a real browser, across both viewport extremes**: screenshotted all
  three MediaGrid sections at a narrow phone width and widened the viewport to 1100px to confirm the container
  queries actually reflow (2→3→4 columns observed live, not just read from the CSS), then re-ran the same pass
  under the e-ink theme to confirm the finished-badge's `success`-on-`bg` contrast holds at that theme's stark
  black/white extreme.
  **All gates green**: `go build`/`vet`/`gofmt`, size gate, `tokens:check` (now emits the `success` role
  everywhere `roleOrder` is read), `tokens:contrast` (64/64, up from 56 — one new pair: "success on bg"), frontend
  tests (1388/1388), web's own `typecheck`/`build`/`lint`/`lint:fixtures` (still 6 checks, all passing after the
  new `#fff` allowlist entry).
  **Toolchain note**: found the Hermes installation already bundles Node 26 at
  `/root/.hermes/tools/node-26.12.1-linux-x64/bin/` — prepending that to `PATH` runs eslint/stylelint/`vite
  preview` directly with no wrapper and no system-package risk, replacing the previous slice's `npx node@22 ...`
  workaround. Recorded in `~/.bashrc` for future sessions in this sandbox.

- **22 Nov 2026 — Primitive set v1 built, themed, and verified in a real browser.** Built `Page`, `Stack`,
  `Inline`, `Text`/`Heading`, `Button`, `Card`, `Skeleton`, `EmptyState`, `ErrorState`, `Async` under `web/src/ui/`
  (barrel export at `ui/index.ts`), each backed by a tokens-only CSS module (law L3, now enforced — see below) and
  added to `/__gallery` in the same commit. `Async<T>` is the component law L5's eslint rule exists to make
  mandatory: takes an `AsyncQueryLike<T>` (a narrow shape matching TanStack Query's result, not coupled to the
  library) and renders a real skeleton while loading, `<ErrorState onRetry>` on error, `<EmptyState>` when a
  caller-supplied `empty()` predicate is true, or the children render-prop with real data — the gallery's own
  Async demo lets all four states be toggled live to prove the component actually switches between them, not just
  that each state renders once in isolation.
  **Extended the token generator**, not hand-authored new scale values: `tokenMeta.ts` now also exports
  `spaceKeys`/`radiusKeys` (so `Stack`/`Inline`'s `gap` prop and the gallery's radius-scale section can't drift
  from `design/tokens.json`); `webTokensCSS()` now also emits the elevation/shadow variables
  (`--shadow-1..4`, `--elev-rgb`, `--elev-a`) — these were missing entirely from the Phase 1 scaffold slice (only
  radius/font-size/space/chrome/colour had been ported from the legacy generator), found because `Card`'s
  `box-shadow: var(--shadow-1)` would otherwise have silently resolved to nothing. Also deleted a leftover empty
  placeholder CSS rule from the generator while in there (the root cause of a stylelint complaint papered over
  with an `ignoreFiles` entry in the previous slice — now actually fixed at the source).
  **Law L3 (colour/spacing/radius/font-size/shadow/duration from tokens only) is now enforced**, not just planned:
  installed `stylelint-declaration-strict-value`, configured `scale-unlimited/declaration-strict-value` for
  `color`/`background*`/`border-radius`/`box-shadow`/`font-size`/`gap`/`padding`/`margin`/the duration properties
  in `features/**`/`ui/**`, with a keyword allowlist (`inherit`/`auto`/`transparent`/`0`/etc.) for values that
  aren't really "a number that should be a token". `font-weight`/`line-height` were deliberately left out of the
  restricted list: `design/tokens.json` doesn't actually define a weight or line-height scale yet (the plan's
  prose mentions one, Phase 0's token extraction didn't capture it) — banning raw values for a token that doesn't
  exist would just break every heading, so this is logged as a real gap rather than quietly worked around.
  `src/features/__lint_fixtures__/L3Violation.module.css` (hex colour + raw px padding + raw px radius) extends
  the existing fixture-proof script; all 6 law checks (3 eslint, 3 stylelint) still pass.
  **Theme switching fixed at its root, not just made to work for the gallery:** the gallery's first draft put
  `data-palette`/`data-theme` on a wrapper `<div>`; `tokens.css`'s `:root[data-palette=…]` selectors only match the
  actual root element, so every colour silently resolved to nothing (verified broken with a real screenshot:
  black-on-white, no swatch colours, before the fix). Root-caused and fixed properly with a reusable
  `lib/useTheme.ts` hook that applies both attributes to `document.documentElement` — this is also most of the
  "Theme switcher driven by tokens" Phase 1 checklist item, not just a gallery-only patch.
  **Found and fixed a second real routing bug the same way:** `vite.config.ts`'s `base: "/next/"` rewrites asset
  URLs but not the pathname `@tanstack/react-router` sees, so every real navigation (e.g. `/next/__gallery`)
  rendered the router's default "Not Found" even though the HTML shell and both built assets loaded as real 200s
  (verified via curl before touching the router, to separate "server problem" from "client problem"). Fixed by
  passing `basepath: "/next"` to `createRouter`.
  **Verified beyond typecheck/build, with a real browser, not assumed from reading the code:** ran `vite preview`
  bound to `0.0.0.0` (not just loopback — the browser tool runs in a context that could only reach the LAN
  address, another thing discovered by debugging a first "Not Found" screenshot down to a networking dead end
  before finding the real router bug), then screenshotted `/__gallery` in all 4 themes and stepped the `Async`
  demo through all 4 states live — every primitive confirmed rendering correctly, not just compiling.
  **All gates green:** `go build`/`vet`/`gofmt`, size gate, `tokens:check`, `tokens:contrast` (56/56), frontend
  tests (1388/1388), web's own `typecheck`/`build`, `lint`, and `lint:fixtures` (now 6 checks, all via the Node 22
  wrapper this sandbox needs — see the lint-laws slice's toolchain note).

- **22 Nov 2026 — Lint laws L1/L2/L5/L7 enforced, with fixtures that prove each rule fires.** Added
  `web/eslint.config.js` (flat config, eslint 10 + typescript-eslint) and `web/.stylelintrc.json`
  (stylelint-config-standard + overrides). L1 (only `shell/` reads viewport size): eslint bans
  `window.innerHeight`/`window.visualViewport`/`matchMedia` outside `shell/` and `lib/useVisibleViewport.ts`;
  stylelint bans `position:fixed/sticky` and `vh/dvh/svh/lvh` units in `features/**`/`ui/**`. L2 (screens own no
  layout): eslint's `no-restricted-imports` bans `*.module.css` imports under `features/**/screens/**`. L5 (every
  async view uses `<Async>`): eslint bans a bare `something.isLoading ? … : …` ternary in a screen. L7 (no
  per-screen `@media`): stylelint bans the `@media` at-rule in `features/**`/`ui/**`.
  **Proven, not just configured:** `src/features/__lint_fixtures__/` holds one deliberately-violating snippet per
  rule (globally ignored by both configs so they never fail the app's own `npm run lint`); new
  `scripts/check-lint-fixtures.mjs` (`npm run lint:fixtures`) lints each one with that one ignore overridden and
  fails loudly if a fixture does *not* produce the exact rule id it's supposed to. All 5 checks (3 eslint, 2
  stylelint) pass.
  **Two real bugs found and fixed while building this, not just in the laws being tested:** (1) the L5 selector
  `ConditionalExpression > MemberExpression[...]` silently never matched anything — esquery's child combinator
  doesn't work the way that read; fixed by selecting on the explicit `test.type`/`test.property.name` path
  instead, and the fixture-proof script is exactly what caught this before it shipped as a rule that looked
  configured but did nothing. (2) `scripts/gen-tokens.mjs`'s generated `web/src/styles/tokens.css` itself failed
  stylelint-config-standard's generic rules (an empty placeholder block, a duplicate selector, hex-length
  shorthand) — rather than hand-editing generated output (never allowed) or loosening the laws that matter,
  excluded that one generated file via `ignoreFiles` (it already has its own source-of-truth gate, `tokens:check`)
  and dropped the one cosmetic rule (`color-hex-length`) project-wide since it isn't one of the plan's actual laws.
  **Toolchain note for whoever resumes this:** this sandbox runs Node 20; `typescript-eslint` hard-refuses to run
  under TypeScript 7 ("typescript-eslint does not support TS 7.0") and `stylelint` 18.x calls `Set.prototype.union`
  (Node ≥22 only) internally — both are upstream-tool limitations, not bugs in this repo. Pinned `web/`'s
  `typescript` devDependency to `6.0.3` (still strict-mode clean, builds identically) so eslint can parse the
  project at all; stylelint itself still needs Node ≥22 to run, which this sandbox doesn't have, so local
  verification here used `npx node@22 <binary>` as a one-off wrapper — **CI and the Containerfile's `webbuild`
  stage already run Node 22 natively, so neither problem exists there.** `npm install` in this sandbox needs
  `--legacy-peer-deps` for anything touching `typescript-eslint` until it or TypeScript 7 catches up; CI's `npm ci`
  reads the already-resolved `package-lock.json`, so this does not block CI either.
  New CI steps: `npm run lint` and `npm run lint:fixtures` added to the `web` job, right after `typecheck`.
  **All gates still green:** `go build`/`vet`/`gofmt`, size gate, `tokens:check`, web's own `typecheck`/`build`
  (both re-verified after the TypeScript downgrade).

- **22 Nov 2026 — Phase 1 begins: `web/` scaffold, shell skeleton, served at `/next/`.** Scaffolded `web/` with
  Vite + React 19 + TypeScript strict (`noUncheckedIndexedAccess`, `exactOptionalPropertyTypes` also on) via
  `npm create vite@latest`, then added the rest of the plan's stack: TanStack Router/Query/Virtual, Zustand, Radix
  UI, Lucide, zod, vitest/testing-library/jsdom, Playwright, stylelint. `npx tsc -b --noEmit` is clean.
  **Tokens pipeline extended, not duplicated:** `scripts/gen-tokens.mjs` now also writes `web/src/styles/tokens.css`
  (the full scale + chrome sizes + all 4 themes × 2 modes as `[data-palette][data-theme]`-scoped CSS vars — the
  legacy `design-tokens.css` only ever had the scale, colours stayed hand-written) and `web/src/lib/tokenMeta.ts`
  (theme ids + font-size keys, so the gallery can't list a theme or size that doesn't exist, without importing
  `design/tokens.json` across the Vite project root, which the dev server refuses by default). Caught and fixed two
  real bugs in the generator before trusting it: the chrome-sizing loop appended `px` to a prose comment string
  (`tokens.chrome.note`) that isn't a dimension, and colour variable names kept their JSON camelCase
  (`--color-accentInk`) instead of being kebab-cased like every other var. `--check` passes clean.
  **Shell skeleton:** `useVisibleViewport` (the hook version of the `dock.js` fix from 0.1.86 — same
  `visualViewport`-vs-`innerHeight` logic, now the one place in `web/` allowed to read either), `ShellVariantProvider`
  (phone <1100px / desktop ≥1100px, the plan's one responsive switch), and `AppShell` (phone: main + player + dock;
  desktop: fixed sidebar + main + player). `Dock`/`Sidebar`/`PlayerSlot` are accepted as opaque `nav`/`player` props
  for now — building their real content is next, not this slice.
  **`lib/http`** (CSRF header on mutations, 401 → `/login?return=`) and **`lib/router.tsx`** (code-based TanStack
  Router, not file-based — avoids needing the codegen Vite plugin for two routes) wired into `app/App.tsx`
  (QueryClientProvider → ShellVariantProvider → RouterProvider).
  **`/__gallery`** exists and renders the colour-role swatches and type scale for whichever theme/mode is selected
  — intentionally thin; every primitive gets added here in the same commit that builds it.
  **Served for real, not just built:** `vite.config.ts` sets `base: "/next/"` and `outDir:
  "../internal/web/static/next"` (gitignored, picked up by the existing `//go:embed static`). New
  `internal/web/next_app.go` (a dedicated file, not reusing legacy `serveStatic`'s bundle-fallback/sw-renaming
  logic that doesn't apply here) serves built files as-is and falls back to `index.html` for any other path under
  `/next/` (SPA routing), with `Cache-Control: immutable` on content-hashed assets and `no-store` on `index.html`.
  Added `/next/` to the session wall's public-path allowlist in `multi.go` — discovered along the way that the new
  app's login screen lives inside the same bundle as everything else (unlike legacy's server-rendered `/login`), so
  the shell itself must load before any auth decision is made. `internal/web/next_app_test.go` pins SPA fallback,
  asset cache headers, and reachability with no session; skips cleanly (with a stated reason) on a checkout where
  `web/` hasn't been built, and `TestNextAppFallsBackToIndexWhenUnbuilt` is specifically exercised by temporarily
  moving the built directory aside to prove that skip path is real, not just always-true.
  **Verified end to end, not just unit-tested:** built the real multi-stage `Containerfile` (new `webbuild` stage,
  `node:22-alpine`, `npm ci && npm run build`, `COPY --from=webbuild` into the Go build stage) and it succeeded;
  booted the resulting image and `curl`'d it for real — `/next/`, `/next/__gallery`, and an arbitrary
  `/next/library/books` (client-side route) all returned 200 with the real `index.html`, legacy `/` was unaffected
  (still 303 first-run redirect, same as before this slice). Ported the same two Containerfile changes to
  `Containerfile.narration` and `Containerfile.calibre` (not independently docker-built this slice — same two-line
  shape as the verified one).
  **Found and fixed a real module-size-gate false positive:** the gate was scanning the gitignored, Vite-built
  `internal/web/static/next/assets/*.js` bundle (322 KB, obviously over any hand-written-module budget) because it
  had never needed to exclude a `static/next` the way it already excluded `static/dist`; added both exclusions.
  **All gates green:** `go build`/`vet`/`gofmt`, `go test -race ./internal/web/...` (92.4s), size gate,
  `tokens:check`, `tokens:contrast` (56/56), `test:frontend` (1388/1388), `web`'s own `tsc -b --noEmit` and
  `npm run build` (bundle: 102.56 KB gz — under the plan's 150 KB shell+library budget, though this is shell +
  router + query + gallery only, not yet a real library screen, so that number will move). New CI job `web`
  (typecheck + build) added, reproduced locally in the same shape it will run in (`cd web && npm ci && npm run
  typecheck && npm run build`) but not yet run inside real GitHub Actions.
  **Deliberately not done this slice, so Phase 1's checklist stays honest:** lint laws L1–L7 (nothing stops a
  screen from importing a `.module.css` today — the single biggest gap); the primitive set beyond the gallery's own
  inline swatches; `Dock`/`Sidebar`/`PlayerSlot` real content; gallery baseline screenshots; the two first real
  screens (login, Settings → About); `docs/rewrite-parity.md`.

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
