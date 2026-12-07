# Rewrite parity — where every legacy feature lives now

Rewritten 26 November 2026 (0.2.1). The previous version was written on 22 November, before the reader, the players, Lyana,
Notes, the settings panels and the editor existed, so most of it described gaps that have since closed — a stale parity
table is worse than none, because it looks like an inventory of missing work.

One table, one home per fact. "Legacy still there" means a file that must keep shipping; anything else is either in the app
or dropped on purpose.

## In the app (`web/src/app/router.tsx`)

| Area | Route | Notes |
|---|---|---|
| Home, Discover | `/`, `/discover` | Rails: continue reading/listening/watching, recently added |
| Library | `/library` | Shelf pills, status chips (`?status=`), search, grid/list, series/author/collection drill-down |
| Detail | `/library/book/…`, `/library/video/…`, `/library/show/…`, `/library/audio/…` | One route per family |
| Playback | `/play/:libraryId/:itemId`, `/playlists`, `/playlists/:name` | Queue, scrubber, mini player, chapters |
| Reader | `/reader/…` | **Legacy page, by ruling** (23 Nov): it is the reader, not a leftover — see the sync note below |
| Metadata editor | `/editor` | Replaces the legacy spreadsheet grid |
| AI | `/ai` (was `/lyana`, which now 308s here) | Supersedes `/legacy/hermes` |
| Notes | `/notes` | Wiki, vault documents, editor |
| Settings | `/settings` + `/about`, `/appearance`, `/modules`, `/accounts`, `/libraries`, `/playback`, `/diagnostics`, `/sync`, `/metadata`, `/narration`, `/assistant`, `/metadata/review`, `/activity` | Libraries panel edits name, kind, scan interval, page streaming, metadata writes and preferred formats |
| Login, 404, gallery | `/login`, `$`, `/__gallery` | |

`/next/…` serves nothing: every such path 308s to the same path without the prefix (`router.go`), so old bookmarks and a
stale APK still land on a real screen. The app has owned `/` since `e1422178` (23 Nov), with the legacy shell at `/legacy`.

## Still in legacy (`legacyApp`, three pages)

| Path | Why | What removes it |
|---|---|---|
| `/legacy/editor` | The spreadsheet grid. Superseded by `/editor`; kept only because deleting it was a separate decision. | Deleting the file |
| `/legacy/editor/import` | **Ported**: `/import` lists the drop folder, corrects a book's four fields with the saved name recomputed, reviews what a copy would do, copies through a polled transaction, and offers `metadata.opf` or an embed afterwards | Nothing — the page can be deleted |
| `/legacy/hermes` | Old chat page, superseded by `/ai` | Deleting the file |

Also still legacy and staying: `/reader/…` (the reader), `/pair` (TV pairing code), `/login`, the 404 page and `/sw.js`
(which unregisters itself and caches nothing — the kill-switch for the old shell's service worker).

## Why the reader stayed legacy (verified 27 Nov 2026)

The replacement was dropped because its progress and sync were never right, not because porting it was hard. What the legacy
reader does, and what the server showed when asked:

- `/api/reading/<library>/<book>` returns `revision`, `device_id`, `device_name`, `kosync_document`, `kosync_documents`,
  `koreader_locator` and `web_anchor` beside the fraction. A live record (revision 46, device "Linux armv81") proves the
  three parties — web reader, KOReader plugin, Android app — write to one ledger and read each other's position.
- `reader-*.js` (position sync, locator, history, KOReader offers) is the client half of that. It lives beside the reader page,
  not inside the legacy shell, so it is *not* part of the deletion below.

Deleting the legacy tree must therefore keep `/reader`, its scripts and the `/api/reading/*` endpoints. Anything that removes
them removes the sync the phone and the e-reader depend on.

### The gate a ported reader would have to pass

"Sync did not work right" was never measurable, which is why the port stalled. `scripts/reader-sync-contract.mjs` makes it four
assertions against a real browser:

1. the reader writes its position to `/api/reading/<library>/<book>`;
2. the record carries a locator (and a KoSync document once linked), without which no other client can resume;
3. a second, independent session opens at that shared position;
4. the position survives a reload.

It restores the position it found, so it is safe against a real library, and it needs `MOCHIL_COOKIE` or
`MOCHIL_E2E_USER`/`MOCHIL_E2E_PASS` — with neither it says so and exits 0 rather than passing quietly. Wire it into the
nightly job with a credential and a reader port has a target to hit instead of a complaint to answer.

## Dropped, with the reason on record

| Legacy feature | Why |
|---|---|
| Book card tag pill ("Narrated", "To Read", "Light Novel") | Kevin, 22 Nov: the kind belongs on the cover as a glyph, not as a pill under the title |
| Palette list in Settings | Four swatches + a mode replace it (ruling, 21 Nov) |
| `/next` prefix | The app owns `/` |
| AI "Sorted" and genre lines on cards | Not in the mock-ups |

## What deleting the legacy tree needs

1. ~~Port Import into the app~~ — done, 27 Nov: the screen at `/import` covers listing, correcting, reviewing, copying and the
   two follow-ups.
2. Delete `/legacy/editor` and `/legacy/hermes`, their static JS/CSS, the `assetbuild` entries and the `?v=` machinery, and
   point `/editor/import` at `/import` instead of `/legacy/editor/import`.
3. Keep the reader, `/pair`, `/login`, the 404 page and the kill-switch service worker.

Nothing functional stands in the way now; what remains is the deletion itself and one redirect.
