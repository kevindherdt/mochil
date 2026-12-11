# Changelog

Written for someone upgrading, not for someone reading the diff. The detailed engineering history
lives in `internal/changelog/changelog.json`; this file is what a user needs to know.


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
