# Bug hunt — 2026-11-17 (branch `bughunt/2026-11-17`)

Scope: nightly fix loop. Every finding the proposals still carried as open was re-verified
against the commit that fixed it, the files below were audited, and one regression introduced by
the previous night's collection paging was reproduced and fixed (web 2026.11.114).

## A Covers/List switch inside a collection threw away the loaded pages

`internal/web/static/collections.js` `reflow()` called `openCollection(id)`, which refetches
`.../books?limit=120&offset=0`. Before `482a862` that was harmless — the request returned the whole
collection and the detail was redrawn complete — but once the detail became a window, the same call
discarded every page the reader had scrolled through and dropped them back to the first 120 books.
The toolbar's layout switch (`catalogue-toolbar.js` `chooseLayout` → `reflowCollection()`) is the
production path, and it returns before `restorePlace`, so the scroll position is not restored
either.

Fix: `mountDetail()` now draws a detail from books already in hand and both the first open and a
layout switch use it; `reflow()` re-mounts from `detail.books`/`detail.startOffset` instead of
refetching, so a trimmed window still resumes at the right offset. `collections.js?v=21`.

RED (`node --test internal/web/static_test/collections-paging.test.mjs`), before the fix:

    changing the layout keeps the pages already loaded: 4 !== 3   (an extra request for offset 0)
    a layout switch keeps a trimmed window starting where it was: 4 !== 3

GREEN after. The previous test `changing the layout reopens the detail from the first page` asserted
the behaviour being replaced, so it was rewritten to assert the loaded window survives; that is the
one piece of this run that changes a decision rather than restating it.

## Step 1 — every open marker in the proposals was re-checked against the code

`bughunt-2026-11-13-document-kosync.md` was the only file still claiming open work. Each claim
now names the commit that fixed it and the test that pins it:

| Finding | State | Evidence |
|---|---|---|
| RTF ignores `\ansicpg` | FIXED `e4e2e8f` | `TestDecodeRTFHonoursTheDeclaredCodePage` (RED: `Ïðèâåò`) |
| RTF `\binN` payload breaks the group | FIXED `e4e2e8f` | `TestDecodeRTFSkipsBinaryPayloads` |
| Digest cache keeps removed books | FIXED `3f4ba56` | prune only on a complete, prunable pass |
| Waiting KoSync updates keyed by document | FIXED `e4e2e8f` | `waitingKoSyncKey(username, document)` |
| Encoded-hash EPUB chapter rejected | FIXED `3f4ba56` | `TestBuildKeepsAnEncodedHashInAChapterName` |
| Backlinks race answers a version behind | FIXED `13f5150` | build retried against the newer snapshot |
| KoSync accepts an older save, then answers 200 | FIXED `125f4c5` | `setProgress` stamps arrival order |
| KoSync enqueue race strands an update | FIXED `1366124` | generation + `attempted` |

The `INDEX.md` row that still read "not fixed" for the KoSync digest and editor-undo group was
corrected to the three shas that closed it.

Still unproven, and deliberately not patched blind:

- DOCX `mc:AlternateContent` needs a full `Store.ReadText` fixture before anyone calls it a defect.
- Editor undo under injected persistence failure (`library_editor.go`), which needs per-store
  failure injection rather than a guess.
- Image-only EPUB spine fragments all mapping to the first generated page — `webpub_test.go`
  asserts the current behaviour, so changing it is a product decision.

## Step 2 — files read line by line this run

`internal/reading/persist.go` and `internal/reading/store.go`'s write paths, `internal/web/catalog_view.go`,
`internal/web/page_window.go`, `internal/web/wiki_http.go`, `internal/web/modules_http.go`,
`internal/web/jellyfin_lockout.go`, `internal/web/library_transfer_journal.go`.

Checked specifically, all clean:

- **The new coalescing writer** (`persist.go`, from `482a862`). Generation/written are bumped under
  the store lock and compared under the persist mutex, so a flush can never write an older
  snapshot over a newer one; a mutation during a write leaves `written < generation` and the next
  pass covers it. `Delete`, `DeleteAccount` and `Transfer` still save synchronously and restore the
  in-memory state when that save fails. `Close` is idempotent (`stopOnce`) and flushes after the
  writer stops.
- **Snapshot safety.** `stateForWrite` copies Position values shallowly, which is only safe because
  every path that touches `Locators`, `KoSyncDocuments` or `WebAnchor` either clones the stored
  position first (`AcceptKoSync`, `LinkKoSync`, `RecordKoSync`) or builds a fresh map (`Put`'s
  `mergedLocators`). No shared map is written in place, so the encoder cannot race a mutation.
- **Paging arithmetic.** `pageWindow` clamps before adding, `collectionPage`/`documentPage` clamp
  `offset` to `total` before slicing, `ingest.PublicationPreview.Page` returns early when
  `offset >= len(items)`. No `offset+limit` overflow is reachable from a query string.
- **Module gating** (`moduleForPath`) covers every route prefix the router actually serves for
  vaults/wiki/documents/audio/video/narration/hermes/avatar, including the `/api/android/v1/`
  alias through `sharedPath`.
- **Version pairs.** `BoboBooks.release` = `koReaderPluginVersion` = `1.24.0`; `androidAppVersion`/
  `VersionCode` = `2026.11.142`/`425` = `build.gradle.kts`.

Whole-tree gate on the branch point: `go build ./...`, `go vet ./...`, `go test ./... -count=1`
all pass. No asset changed, so the node suite was not needed.
