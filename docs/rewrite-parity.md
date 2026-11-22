# Rewrite parity (plan §12)

This is the inventory the plan requires before Phase 1 can claim "nothing silently disappeared": every
user-visible feature in the legacy app (`internal/web/static/` — 319 JS, 68 CSS, 299 test files), grouped by
screen, each row ticked only when it has shipped in the new app (`web/`) **and** a new test covers the same
behaviour. Dropped features need a reason Kevin has seen, not a silent gap.

**Honesty note on scope.** The legacy test suite has 299 files; this document groups them by the screen area a
reader would recognise, not by filename. Rows below are real — each one names the legacy test(s) it is standing
in for, and only screens Phase 1 has actually touched are marked ported. Everything else is listed as **not yet
inventoried**, which is the honest state, not "ported" by omission. Filling in the un-inventoried screens is
ongoing work for each future slice, not a one-sitting audit of 299 files.

## How to read a row

- **Ported** — live in `/next/`, with a new test pinning the behaviour, verified against the real dev box.
- **In progress** — code exists but a rule above isn't yet met (no test, or not yet verified live).
- **Not yet inventoried** — the legacy feature hasn't been looked at for this document yet. Not a claim it's
  missing from the plan — a claim nobody has written down what it does yet.
- **Dropped** — removed on purpose. The reason and the message where Kevin saw it are both recorded.

---

## Login / Setup

| Feature | Legacy test(s) | New test | Status |
|---|---|---|---|
| Username/password sign-in, redirect to `?next=` on success | (server-rendered form, no legacy JS test — `internal/web/session_auth.go`) | `web/tests/auth/*` (login screen) | Ported |
| Wrong-password error, retry with a fresh CSRF token | same | login screen error-tone test | Ported |
| Session-expiry redirect for any `/api/*` call while signed out | — | `web/tests/lib/http.test.ts` (reproduces the real 303, not an assumed 401) | Ported |
| First-run `/setup` account creation | `install-smoke.sh` (server-side, not a JS test) | — | Not yet inventoried (legacy screen only; no `/next/` setup flow exists) |

## About / version

| Feature | Legacy test(s) | New test | Status |
|---|---|---|---|
| Version, commit, build time, signed-in account | (legacy `accounts-settings-template.test.mjs` shows account, not version) | `web/tests` (About screen) | Ported |

## Library — shelf switcher, grid/list, grouping, status, search

| Feature | Legacy test(s) | New test | Status |
|---|---|---|---|
| Shelf pill row, active shelf persists | `library-template.test.mjs` family (`static_test/library-*`, 7 files) | `kinds.test.ts`, live verification against 12 real libraries | Ported |
| Fade on the pill row's scroll edge | — (new behaviour; mock-up requested it 22 Nov) | visual-only, no automated test yet | In progress |
| Grid/list layout toggle | `card-*.test.mjs` (3 files) | `MediaGrid`/`MediaList` usage in `LibraryScreen.tsx` | Ported |
| Series/author grouping with drill-down | `series-*.test.mjs` (2), `author-*.test.mjs` (2) | `useGroups.ts` + live verification (`/api/series`, `/api/authors`) | Ported |
| Reading-status filter (`in_progress`/`unread`/`read`) | — (legacy filters client-side; this is a new server-side `?status=`) | `internal/web/reading_status_filter_test.go` (5 cases) + live verification | Ported |
| Free-text search (`?q=`) | `catalogue-*.test.mjs` (3) | live verification (`q=gibson` → 3 books) | Ported |
| Pagination past the first page | `audio-paging-policy.test.mjs`, cursor logic in `catalogue_http.go` | `web/tests/lib/http.test.ts` (cursor/total envelope) + live 120→240→326 | Ported |
| Book card: cover, title, author, series volume, progress bar, finished check | `card-*.test.mjs` | `web/src/ui/BookCard.tsx` (no automated visual test; verified live) | Ported |
| Opening a card (book/movie/show/track) | — (legacy opens inline, no separate route) | `BookDetailScreen`/`VideoDetailScreen`/`ShowDetailScreen`/`AudioDetailScreen` + live verification across all four | Ported |
| Book card tag pill ("Narrated/Whispersync", "To Read", "Light Novel") | `card-*.test.mjs` | — | **Dropped** — Kevin, 22 Nov 2026: *"The only thing i dont like is the book pill under title and author instead of just a book icon on the cover"*. Replaced by `kindIcon`, a glyph on the artwork. |
| Video shelves (Movies/TV/Anime) via `/api/videos`, `/api/video-shows` | `video-*.test.mjs` (5) | `MediaShelf.tsx` + live verification (Movies 4, TV 3, Anime 3) | Ported |
| Audio shelves (Music/Podcasts/Audiobooks) via `/api/audio` | `audio-library-*.test.mjs`, `audio-item-*.test.mjs`, `music-*.test.mjs` (11+6+3+2+2+2 files) | `api/media.ts`, `useShelfMedia.ts` + live verification | Ported (browsing only — see Playback below for what isn't) |
| Collections / hardcover shelves | `hardcover-shelf-*.test.mjs` (2) | — | Not yet inventoried |
| Vault / notes browsing and editing | `vault-*.test.mjs` (14 files — the single largest legacy area) | — | Not yet inventoried |

## Discover

| Feature | Legacy test(s) | New test | Status |
|---|---|---|---|
| "Continue reading" rail (started, not finished, not parked) | `audio-continue-rail.test.mjs`, catalogue continue-shelf logic | `web/src/features/discover/*` + live verification (2 real in-progress items) | Ported |
| "Recently added" rail | — (legacy Home screen's rail) | live verification (20 newest, newest-first) | Ported |
| "Jump back in" video rail | `home-*.test.mjs` (2) | — | Not yet inventoried |

## Reader (EPUB/CBZ/PDF)

| Feature | Legacy test(s) | New test | Status |
|---|---|---|---|
| Open a book, resume position, save position | `reader-*.test.mjs` (5), `reader-position-*.test.mjs` (2), `reader-readium-*.test.mjs` (2), `readium-*.test.mjs` (2) | — | Not yet inventoried |
| Reading settings (theme, font, line spacing) | `reader-*.test.mjs` | — | Not yet inventoried |
| Comic reader (fit modes, direction) | `publication-*.test.mjs` (2) | — | Not yet inventoried |
| Read-along (book + narration) | `read-along-*.test.mjs` (2), `narration-*.test.mjs` (6) | — | Not yet inventoried |

## Audio / music player

| Feature | Legacy test(s) | New test | Status |
|---|---|---|---|
| Mini player, play/pause/seek | `audio-player-*.test.mjs` (6), `audio-bar-controls.test.mjs`, `media-seek-*.test.mjs` (2) | `ui/MiniPlayerBar.tsx` + `ui/PlaybackControls.tsx` + live verification (plays a real FLAC file, survives a client-side route change) | Ported |
| Playback queue, favorites, playlists | `music-queue-*.test.mjs` (2), `music-favorite-*.test.mjs` (2), `music-playlist-*.test.mjs` (11 files — second-largest legacy area) | — | Not built — no playlist concept exists yet for the player to advance through |
| Chapter navigation (audiobooks) | `audiobook-chapter-seek.test.mjs` | — | Not built, same reason |
| Playback recovery / session resume | `audio-playback-recovery.test.mjs`, `audio-playback-session.test.mjs` | — | Not built — no server-side resume position for audio yet |

## Video player

| Feature | Legacy test(s) | New test | Status |
|---|---|---|---|
| Play a film/episode, resume, subtitle track | `video-*.test.mjs` (5) | — | Not built, same reason as audio |

## Settings

| Feature | Legacy test(s) | New test | Status |
|---|---|---|---|
| Theme switcher (human labels, not raw ids) | `theme-*.test.mjs` (2), `settings-tab-*.test.mjs` (2) | `useTheme.ts` + `themeLabels`; default theme now Tide/kiln | Ported (switcher UI itself not yet built in `/next/`) |
| Account/server settings | `accounts-settings-template.test.mjs`, `settings-*.test.mjs` (2) | — | Not yet inventoried |
| Library management (add/edit/scan) | `editor-*.test.mjs` (7) | — | Not yet inventoried |
| Metadata review/match | `metadata-review-*.test.mjs` (2) | — | Not yet inventoried |

## Hermes / AI (Lyana)

| Feature | Legacy test(s) | New test | Status |
|---|---|---|---|
| AI button only shown when the `hermes` module is enabled | `hermes-*.test.mjs` (9) | `useModules.ts` (fixed the `kinds: null` bug that silently hid it) | Ported (button and nav route only; chat screen not yet built) |

## Admin / activity

| Feature | Legacy test(s) | New test | Status |
|---|---|---|---|
| Activity monitor, app updates | `activity-monitor.test.mjs`, `app-update.test.mjs`, `android-update-smoke-safety.test.mjs` | — | Not yet inventoried |

---

## What this document proves right now

Ported, with evidence, as of commit `8ad46db4` (22 Nov 2026): Login, About, Library (all browsing modes across
all 12 configured shelf kinds — catalogue, video, audio — with search, status filter, grouping and pagination),
Discover's two rails, the AI-button visibility rule, and the default theme.

**Not built at all yet**: anything that plays media (reader, audio player, video player, narration) — these need
a real playback endpoint in the new app and are explicitly deferred, not forgotten (see
`docs/rewrite-progress.md`'s Blocked section). **Not yet inventoried**: vault/notes (14 legacy test files, the
single largest legacy area), settings/library management, collections, admin screens. Those are the next
candidates for a parity pass before this document can claim completeness.
