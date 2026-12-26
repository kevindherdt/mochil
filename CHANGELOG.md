# Changelog

Written for someone upgrading, not for someone reading the diff. The detailed engineering history
lives in `internal/changelog/changelog.json`; this file is what a user needs to know.


## 2026-12-26 — 0.2.26

### Server
- Jellyfin as a server-side source: connect a Jellyfin server with a password or Quick Connect, and its films and shows appear next to your own libraries, with artwork, favorites, watched state and resume kept in step with that server.
- Subtitles stored inside Jellyfin videos are extracted by Mochil and loaded in small pieces around the playing position, so the first line no longer waits for the whole file.
- Audio and subtitle languages are remembered per account, with a separate choice per show or film.
- Recently added shows what was really added in the last 30 days, across all media.
- Watched, unwatched and progress updates are applied in order, and marking a video unwatched also clears a nearly finished position.
- KOReader: a saved progress update returns the time that was stored, and book-sync updates that arrive during a sync pass are no longer left waiting.
- Read-along narration on one server no longer stops or answers another server's prepared audio.
- Video conversion checks only for the next segment instead of rescanning the whole folder.

### Web app
- Redesigned web app: artwork-first cards with titles underneath, a new Discover page with one row for everything in progress, new detail pages, a full-width dock on phones, and icons in place of long button labels.
- Every theme has its own distinct colours.
- Libraries load more by themselves as you scroll.
- Connected Jellyfin servers get their own page with sections, favorites and an All or Unwatched filter. Videos can be marked watched or unwatched.
- Choose the version, audio track and subtitles before you press Play. Settings, Playback has your own default languages and the choices remembered per show.
- iPhone: fullscreen uses the native player, subtitles stay visible there, and playback resumes after a pause.
- Video starts when you press Play, recovers once by itself after a stream error and then offers Retry, and player menus stay open while you use them.
- Library filters, counts, Back buttons and favorite and watched buttons no longer show old state.

### Android phone + TV
- Jellyfin servers connected in Mochil appear as one grouped entry with their own sections on phone and TV.
- Every theme has its own distinct colours, matching the web app.
- TV: focus and screen state are kept more reliably, and opening a connected library no longer shows videos from the previous one.
- Video progress recovers when another device has saved a newer position, and saving no longer blocks the screen.

## 2026-12-21 — 0.2.25

### Server
- Faster shelf and reading-history queries on large libraries: cached filtered series and merged multi-library title order, bounded reading-history scans, cached audio group projections, and publication cache entries are touched at most once an hour.
- The Readium API now serves CBZ comics as fixed-layout publications.

### Web app
- The web reader is now the Readium reader only. EPUB books and CBZ comics and manga open there (manga shelves turn right to left), and the classic reader is gone. PDF, MOBI, AZW3 and FB2 books are no longer opened in the browser reader; they say so and point to the download instead.
- Readium gained the features the classic reader had: Mark as finished, full screen, a newer-reading-place prompt when another device or KOReader has a newer position (with Check for updates), and Recent positions that can be restored.
- The item that is playing is marked on its own card or row across podcasts, audiobooks and music (shelves, group lists and Continue listening). The badge stays visible while paused, and its button pauses or resumes without opening the card.
- Audio playback position is remembered: pausing, stopping or leaving a podcast episode, audiobook chapter or track and starting it again resumes where you were, from the shelf as well as from Continue listening.
- Reader and library fixes: Safari/WebKit no longer hangs on chapter frames, WebP comic pages get the image/webp type, percent-escaped EPUB links in book statistics are decoded, and finished or dismissed books no longer appear under Unread.

### Android phone + TV
- Jellyfin collections can be browsed: collection folders open their member grids and a Collections section is drawn on phone and TV.

## 2026-12-16 — 0.2.24

### Server
- Disabling an account now revokes its browser sessions, device tokens and KOReader pairing; re-enabling it no longer revives old credentials. Sign-in throttling can no longer be reset by signing in to another account, and book-sync suggestions no longer leak the owner's reading position to other local accounts.
- Library transfer undo only touches the publications it transferred; ingest and transfer state updates are atomic, and symlinked folders outside the library are no longer followed.
- Persisted state (settings, artwork caches, collections, podcast downloads, narration, play history, sessions) is now written atomically.
- Sync workers keep Hardcover, KoSync, podcast and KOReader updates ordered; retries no longer drop due updates, stale KoSync updates cannot overwrite newer ones, and the plugin device cap behaves as documented.
- Streaming replies (podcasts, Hermes, publications, subtitles, exports, narration) carry write deadlines, seeked HLS segments wait for the timeline shift, and the transcode watcher no longer rescans the segment directory continuously.
- Concurrent settings saves can no longer overwrite each other, and the app shell renders the signed-in account's theme.

### Web app
- Video resume and progress: a failed checkpoint no longer overwrites newer progress from another device, DirectPlay videos resume from the saved position, and retried HLS loads no longer stack script tags.
- Library: search works in Series and Authors views, failed library loads offer an error and retry, paging follows the server cursor, podcast status tabs filter the list, and replaying a track resets its displayed position.
- Imports, editor and notes: mixed previews copy every ready item, dismissed review results stay dismissed until Restore, a save finishing after switching notes no longer touches the new note, unsafe links are rejected, and malformed image paths no longer crash a note.
- Theme and settings: a theme picked while a request is in flight is no longer overwritten, and the assistant settings screen saves the values currently shown.

### Android phone + TV
- Jellyfin and debrid playback keep credentials on their own server: the Mochil device token is never sent to third-party stream hosts, fallback transcode requests carry the Jellyfin authorization, and relative stream paths resolve against the server.
- TV: Search from an open detail page no longer crashes the app, duplicate series names no longer crash the library grid, returning from a title keeps shelf scroll and focus, season switching keeps focus on the season pill, a shelves-only Home focuses its first tile, and the Jellyfin search field keeps every keystroke.
- Offline downloads, readers and diagnostics: interrupted downloads no longer resume old bytes, local publication identities no longer collide, custom font import is atomic, and diagnostics uploads keep the server's base path.
- Podcasts, narration and WebDAV: retention keeps the newest episodes, recoverable narration errors no longer clear the active book, read-along highlighting clears in recording gaps, and WebDAV connections close properly.
- Jellyfin connections and theme sync no longer lose or resurrect connections under concurrent refresh/sign-in, and no longer apply a stale theme over your pick.
- KOReader plugin: a passive open cannot push 0% over real progress, stale pushes are prevented, and failed progress, highlight or note writes are reported instead of truncating files.

## 2026-12-11 — 0.2.23

### Android phone + TV
- Cover art shows again on Jellyfin libraries. The connection's poster page was asking the wrong backend for its artwork and its sign-in header, so every poster came back blank; it now asks the server it belongs to.
- The version chooser is back on the Jellyfin poster page. Opening a title from a row resolved to the wrong backend, so the app thought the title had no other copies and offered only Resume. Every copy the server lists is reachable again.
- TV: the now-playing bar now runs the full width along the bottom edge. It was a small pill in the corner, which a remote had to hunt for; Down from any row lands on it.
- TV Settings: subtitle text size and background are now chooseable chips instead of a slider. The slider held the remote's focus on Up and Down, so the settings below it could not be reached at all.
- TV: a title page no longer draws over the poster rows it was opened from. Opening a title left the grid composed underneath, so posters and their captions showed through the synopsis and the cast, and the title's own artwork stayed hidden behind a flat fill. The grid now leaves while a title is open and comes back where it was.

## 2026-12-11 — 0.2.22

### Android phone
- Version chooser no longer shows "Versions (0)" on Jellyfin titles. The dialog first asks for all copies; if the server returns an error or no playable versions, it falls back to the plain request, so titles with many debrid copies list them again. Empty state shows the server's reason and a Retry button. Tier chips (4K, 1080p, 720p) each show the top 25 by resolution then size; per-tier count is configurable (10/25/50/100).

### Android phone + TV
- Jellyfin library page is now Netflix-style poster rows on both phone and TV. A Movies/Series segmented switch hides the tab with no catalogs. Continue Playing sits on top with resume bars. One horizontal row per catalog (~20 2:3 poster cards, episode caption S1E2 · Title, press resumes from stop point). "See all" opens a paged grid; Filters consolidates genre, year and language. D-pad navigation on TV. Row visibility and order are per-profile: show/hide/reorder catalog rows, filter-only catalogs are hidden by default.

## 2026-12-10 — 0.2.21

### Android phone
- Version chooser now lists every available copy, hides uncached by default ("Ready only" chip shows +N hidden), filters by 4K/1080p/720p tiers, and ranks by resolution then size so the best and safest versions appear first.
- Audio player is a full-width bottom bar: 56 dp accent play/pause, separate 48 dp "Stop and close", grab handle, swipe-up or tap to open the full player.
- Video player: 15 s skip forward/back, single bottom bar (Subtitles | Audio tracks | Rotate | Settings), no redundant Close (Back exits), more reachable Rotate. TV also loses its Close and second gear.

### Android TV
- Jellyfin browse replaces the chip wall with Movies/Series tabs. Inside: Continue Playing shelf (16:9 cards with progress, episode caption S1E2 · Title, press resumes from stop point) then one horizontal shelf per configured catalog (Popular, Year, Language, Trending, Netflix, etc.).

## 0.1.0

First public release.

- One container image, three folders, one command to install. No database: a Go server serves the
  catalogue and the web app from a single binary.
- Books, comics, manga, light novels, audiobooks, podcasts, music, films and TV series in one
  library, from folders you already have.
- Web reader for EPUB and PDF, comic reader, video and audio players, on the same pages it browses.
- Android phone and TV app, and a KOReader plugin, both pairing with the server rather than storing
  your library credentials on the device.
- Optional pieces stay off until you ask for them: online metadata, narration, memory, the wiki.
- AGPL-3.0: free to run, change and share, with the changes staying open if you serve it to others.
