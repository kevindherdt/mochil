# Changelog

Written for someone upgrading, not for someone reading the diff. The detailed engineering history
lives in `internal/changelog/changelog.json`; this file is what a user needs to know.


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
