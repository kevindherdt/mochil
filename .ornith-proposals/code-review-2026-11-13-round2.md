# Code review round 2 — 2026-11-13

Three read-only reviewers (parsers, frontend, handlers) audited the code after today's fixes. Eight findings are fixed in `2926c81` (web 2026.11.83); the four below are open and deliberately not patched blind.

## Fixed

- `internal/document/store.go:219,244` — a vanished or unreadable entry aborted the whole walk, so a save racing a synced-vault rename failed the refresh and left the library empty (reviewer reproduced: `err=lstat …/n0000.md, items=0`). Both points count an error and continue.
- `internal/document/store.go:87` — backlinks matched only `Format == "md"`, ignoring `markdownFormat()`. Red: `backlinks = [Other.md], want both notes that link to Home`.
- `internal/web/catalogue_http.go:341-348` — the "continue on your device" offer used the owner's KoSync account and `latestProgress()`, which returns the newest position for ANY document, so a reader could be offered another book's position and the frontend could link the wrong hash. Now resolved per caller and scoped to the book's own documents (`koSyncStore.latestProgressAmong`).
- `internal/web/editor_match_cache.go:13` — `editorMatchInputs` lacked `identifiers`, so an ISBN edit slipped past the Calibre 409 guard and left a stale match cache (reviewer: 200 where 409 was intended).
- `static/vault-graph.js` — a mode switch kept the old hover index, so `neighbours[hover]` was undefined, `draw()` threw before `clearRect`, and the canvas kept the previous graph (reviewer reproduced).
- `static/vault-tags.js` — `openTagPage` wrote the pane only after awaiting `/tags`, so a slow list replaced a note opened meanwhile, and a failure was silent (reviewer reproduced).
- `static/document-library.js:214` — set `dataset.sidebar` directly instead of `setVaultSidebar`, leaving the menu button's `aria-expanded` stale and letting the drawer reopen on the next render.
- `static/video-library.js:229` — the `loaded` flag was set before the request and never cleared on failure, so a season that failed could not be reopened.

## Open

### RTF over 2 MiB is refused even though its text is tiny — FIXED in cbef7a4
`internal/document/text.go:34-36,50-56` and `search.go:275` gate on the encoded file size. RTF is uncompressed, so one embedded photo pushes a small document past 2 MiB; DOCX/ODT are exempt because their containers are compressed. Reviewer reproduced: a 2,097,197-byte RTF decoding to `"tiny text"` returns `ErrTextTooLarge` and is never indexed.
Fix sketch: exempt `rtf` from the encoded-size gate, read it under `maximumOfficeContainer` like docx/odt, let the decoder's own output budget enforce the limit, and include `rtf` in the `ensure()` eligibility test. Fixed in `cbef7a4`: `ReadText` exempts rtf from the encoded-size gate, reads under `maximumOfficeContainer`, and lets the decoder budget enforce the limit; `ensure()` queues rtf through `manageableTextSize`. Red: `document text exceeds the read limit` on a 2 MiB RTF whose text is `tiny text`.

### `webpub.Build` inflates every spine document with no total budget — FIXED in cbef7a4
`internal/webpub/webpub.go:167-176`: `splitImageDocument` inflates up to 2 MiB per spine item purely to test whether the document is image-only, and `maximumItems` allows 20 000 items. `internal/web/readium_http.go:73-78` calls `Build` on every `_bobo/page/*` request, so a crafted EPUB costs about a minute of CPU per request (reviewer measured 1.9 GiB inflated for a 1000-chapter book).
Fixed in `cbef7a4`: `splitImageDocument` charges each inflated body against a 16 MiB `maximumSpineProbe` budget and stops probing when it runs out. Red: `pages = 1600` with an unbounded budget (all 200 chapters of ~256 KiB inflated).

### Editor transfer answers 200 after partially failed bookkeeping — FIXED in 499ac40 (durable journal)

Long-run answer: none of the three quick options. Move the transfer onto a durable intent journal —
write the move record (books, from, to, mode) before touching anything, then apply each step
idempotently (files, overrides, custom columns, reading positions), each step able to re-run and
converge, and reconcile any journal entry that is still open at the next catalogue scan. Then:

- A failure mid-way is not a rollback problem, because every step can be re-applied until it succeeds.
- "Undo" stops being an ad-hoc closure list and becomes the journal entry's reverse, which also
  converges when a step fails.
- C falls out for free: the same journal makes the storage-layer move (which the scan cannot see)
  visible to the scan, and stale keys resolve themselves instead of orphaning.

Staged path, cheapest first: (1) give each transfer step an idempotent apply so re-running is safe;
(2) persist the journal entry before the first write and clear it only when every step reports done;
(3) reconcile open entries at scan. Step 1 alone widens what a retry can fix, step 2 makes the
response honest, step 3 removes the orphaning class entirely.

Shipped in `499ac40` (web 2026.11.87): `library_transfer_journal.go` persists the intent before the first write (temp file + fsync + rename, 0600), `library_transfer_steps.go` applies the four steps in order marking each done, a failing step answers 409 naming it, and `library_transfer_reconcile.go` replays unfinished steps at startup and with the catalogue rescan.

Replay safety was audited rather than assumed. `files` resumes per path (target present = done; move with both present and `os.SameFile` = remove the leftover link; different contents = hard error). `metadata`, `columns` and `reading` are no-ops once applied because each clears its source, so a replay never restores an old snapshot over later edits (`TestReconcileDoesNotOverwriteWorkDoneAfterAFinishedTransfer` locks that in). The two copy-mode steps are deliberately NOT replayed — the source keeps its values, so a replay would overwrite edits made on the copies — and are recorded as skipped at `begin`.

Known and accepted: reconcile hands out no undo token (there is no requester); a failing files step no longer rolls the partial move back, it resumes; and an entry that keeps failing stays open and logs each tick rather than being dropped, because dropping it would lose the intent.

Original finding, kept for the record:
`internal/web/library_transfer.go:98,113,117,124`: `metadataOverrides.Transfer`, both `customColumns.Set` calls and `reading.Transfer` are each wrapped in `if err == nil { undos = append(...) }`, so a persist failure is dropped and the request still returns `{"done":N,"token":…}` with files moved and overrides left keyed to the old ids.
Fix sketch: keep the first error, and on any failure run the collected undos plus `mover.Undo` before answering 500, so the response matches disk. Multi-store rollback semantics need designing, not patching.

### Stopping HLS cancels the encoder every viewer shares — FIXED in 274b2dd
`internal/web/video_http.go:225`: the stop branch resolves `m.hls.Key(item, audioIndex, quality)` — per item, not per viewer — and `HLSStore.Stop` cancels the running ffmpeg job with no refcount, so one account can kill another's playback and closing your own player stalls a co-viewer. Route is not administrator-only.
Fixed in `274b2dd`: playlist and segment fetches record which account fetched the key and when (`internal/web/video_viewers.go`), and a stop is honoured only when no other account touched it in the last 30 seconds — otherwise the passive idle timeout finishes the job as before. A refcount per viewer was rejected: a viewer that vanishes without stopping (tab killed, network drop) would hold the encoder open forever, which is exactly what the idle timeout exists to prevent. Same-account viewing is unchanged.
