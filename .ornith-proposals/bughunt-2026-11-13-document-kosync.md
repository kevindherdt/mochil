# Bug-hunt proposals — 2026-11-13

Scope: read-only review of BoboBooks, commit d6b9605. No application fixes made. Findings below need regression tests and fix review before implementation. Parser probes ran against copies of source in scratch, not the complete production request path; production routing was inspected separately.

## RTF extraction corrupts non-Western text and supplementary characters — FIXED in e4e2e8f (code pages) and 2b06289 (surrogates)

`internal/document/rtf.go:73-90` unconditionally decodes escaped bytes with `windows1252(byte(value))`, ignoring the declared RTF code page. For `\ansicpg1251` followed by `\'cf\'f0\'e8\'e2\'e5\'f2`, a scratch parser probe produced `Ïðèâåò`, rather than `Привет`. Lines 149–160 separately pass each UTF-16 `\u` unit directly to `appendRune`: the surrogate pair `\u-10179?\u-8704?` produced `��`, rather than `😀`. **The surrogate half is FIXED in 2b06289** — `appendRune` now holds a high surrogate until its partner arrives and emits one combined rune (`TestDecodeRTFCombinesSurrogatePairs` failed with `"��"` before the fix). The code-page half is FIXED in e4e2e8f: the parser tracks `\ansicpg` in each group, decodes `\'hh` escaped bytes through the declared `charmap` (Windows-1250…1258, Windows-1252 when none is named) and falls back to Windows-1252 for a code page it does not know; `TestDecodeRTFHonoursTheDeclaredCodePage` fails with `Ïðèâåò` against the previous code and returns `Привет` now. `internal/document/text.go:67-69` invokes this parser for indexed RTF documents.

FIXED in 7dd1cb4 — a related defect in the same parser: `internal/document/rtf.go:136-161` has no cases for text-producing control words, so `{\rtf1 a\emdash b \bullet c}` returned `ab c` in the same probe — the em dash and bullet are dropped rather than converted.

Both halves are fixed (surrogates in 2b06289, code pages in e4e2e8f) and covered by `TestDecodeRTFCombinesSurrogatePairs`, `TestDecodeRTFHonoursTheDeclaredCodePage` and the existing bounds/malformed-input tests.

## RTF binary payloads can make readable files fail — FIXED in e4e2e8f

`internal/document/rtf.go:38-52,114-136` interprets braces as group boundaries and does not skip the byte count declared by `\binN`, even inside ignored `pict` groups. Scratch parser probe of `{\rtf1{\pict\bin4 ab}c}tail}` returned `document container is malformed`: the four payload bytes are `ab}c`, and the brace inside them should not close the group. The normal RTF extraction path is `internal/document/text.go:67-69`.

FIXED in e4e2e8f — the parser reads `\binN` as a word, skips exactly N bytes (counted in raw input, after the delimiter) and charges a truncated count to `ErrTextMalformed`. `TestDecodeRTFSkipsBinaryPayloads` reproduces the brace-inside-payload case: `{\rtf1{\pict\bin4 ab}c}tail}` decodes instead of reporting a malformed container.

## KOReader digest cache retains removed books — FIXED in 3f4ba56

`internal/web/kosync_digest.go:46-50,88-120` scans all cached digest entries for a match, but refresh only adds or replaces entries; it never removes entries for removed or moved books. `internal/web/reading_state.go:92-98` uses exactly one content-digest match to attach progress and rejects ambiguous matches. Consequently, a removed book's entry can remain a match, or a moved/replaced copy can make a formerly unique hash ambiguous, stopping dashboard linking until restart. Static trace only; reproduce through a synthetic library refresh before fixing.

FIXED in 3f4ba56 — `refreshKoSyncDigests` records every book it reached (`seen`) and prunes the rest only after a complete pass over libraries that all have a store (`complete && prunable`), so an interrupted scan, an unreachable library or an unreadable book never deletes a valid entry.

## KOReader pending progress overwrites other users — FIXED in e4e2e8f

`internal/web/kosync_digest.go:131-137` keys waiting updates solely by `progress.Document`, although each queued value also has a username. While a digest refresh is pending, two users' updates for the same document overwrite one another; the refresh replay at lines 74-84 can mirror only the last one to the dashboard. The separate KoSync progress store may still retain both users' data. `internal/web/reading_state.go:43-54` traces the unmatched path. Static trace only; reproduce with two accounts and controlled refresh before fixing.

FIXED in e4e2e8f — waiting updates are keyed by `waitingKoSyncKey(username, document)`, so two readers' updates for the same document both replay.

## Library Editor discards undo token before knowing undo succeeded — FIXED in 36085bb

`internal/web/library_editor.go:538-546` calls `editorUndo.take` before acquiring the apply mutex and running the undo. `take` deletes the token from the undo stack. If an undo closure fails to persist, the request returns 500 and a retry with the same token returns 410; multi-store undo may also be partially applied. Static trace only; failure injection is needed to establish the exact persisted state for each undo closure.

Proposed direction: serialize token validation and undo execution with metadata edits, retain retry/recovery information until completion, and explicitly handle partial multi-store undo; test persistence failure and concurrent edit/undo. Avoid assuming simply restoring the token makes already-completed undo steps safe to replay.

## Additional triage — 2026-11-13

The following probes ran in a scratch copy; the five relevant source files were byte-compared to the live checkout. The copied repo's `go test ./internal/document ./internal/webpub -run '^TestAgentProbe' -v -count=1` passed as diagnostic logging tests, not regression assertions. Their logged actual outputs are given below. No real library data was used.

### EPUB navigation loses nested label text and fragment-only links — FIXED in 2b06289

`internal/webpub/toc.go:114-124,136-140` starts collecting at an `<a>` but stops on the first nested `</span>`; `Chapter <span>One</span> continued` returned title `Chapter One`. `tocHref` at lines 12-27 resolves a fragment-only `#section` against the directory rather than the navigation document; the synthetic `Build` test's second link disappeared entirely. Production builds the manifest via `internal/webpub/webpub.go:182-190`.

FIXED in 2b06289 — `internal/webpub/toc.go:88-90,114-124,132-152` now tracks the depth of the element that opened a label (`collectAt`) instead of a boolean, and `tocHref` resolves against the navigating document rather than its directory, so a fragment-only href lands on `<document>#fragment`. Regression tests `TestBuildKeepsInlineMarkupInsideATOCLabel` and `TestBuildKeepsFragmentOnlyTOCLinks` both failed against the previous code ("title = \"Chapter One\"" and an empty TOC) and pass now; the pre-existing relative-href and nested-list assertions still pass.

### EPUB encoded hash filename rejected — reproduced through Build; FIXED in 3f4ba56

`internal/webpub/webpub.go:98-105` decodes the path before stripping `#` fragments. An archive with OPF spine href `chapter%231.xhtml` and actual file `chapter#1.xhtml` produced `webpub: no readable spine items`. The synthetic probe used `Build`, not a browser reader.

FIXED in 3f4ba56 — `resolveIn` strips a literal `#` fragment before `url.PathUnescape`, so `chapter%231.xhtml` names the file `chapter#1.xhtml` while a genuine `#p1` fragment is still dropped. `TestBuildKeepsAnEncodedHashInAChapterName` and `TestOverlayResolvesEncodedHashesInChapterAndAudioNames` failed with `webpub: no readable spine items` before the fix.

### ODT repeated spaces lost — FIXED in 7dd1cb4

`internal/document/odt.go:50-55` appends one space for every `<text:s>` but ignores its `text:c` count. Synthetic ODT XML containing `a<text:s text:c="4"/>b` yielded `a b`. `internal/document/text.go:46-48` connects the decoder to ODT reading. This probe did not exercise a zipped ODT through Store.ReadText.

Proposed direction: parse a valid bounded repeat count and preserve the existing text output limit; regression-test one, multiple, invalid and enormous counts.

### Markdown tag parser mishandles mixed fences — FIXED in 7dd1cb4

`internal/document/tags.go:98-106` toggles a single boolean for either backtick or tilde fences, regardless of the opening marker. For a backtick block containing a line of `~~~`, the helper returned `["bad"]` for `#bad` inside the block and omitted `#good` after it. The real tags index calls `pageTags` at lines 137-140; full HTTP path was not exercised.

Proposed direction: retain the opening fence character and minimum length and require a valid matching close, with coverage for mixed markers, longer fences and indentation.

### Search snippet offsets drift for Unicode case conversion — FIXED in 7dd1cb4

`internal/document/search.go:160,166-167,277-287` computes a byte position in lowercased content and uses it in the original UTF-8 content. A synthetic scanned Markdown note with 1,000 `ẞ` characters before `needle` returned a search match whose snippet did not contain `needle`; a 100-character probe did not demonstrate the error because the snippet window still reached the match. This reproduction used `NewStore`, `Scan`, and `SearchText` in scratch.

Proposed direction: preserve a mapping from case-folded byte offsets to original text, or use a Unicode-aware matcher that returns original offsets; test shortening and lengthening mappings and ensure slices remain UTF-8 safe.

### Malformed wiki link swallows later valid link — FIXED in ad8c76f

`internal/document/search.go:125-145`: `oops [[broken then [[Good]]` yields target `broken then [[good`, not `good`. A later valid link can be missed when a preceding opener remains unmatched. Probe tested the helper, not the backlinks endpoint; exact malformed-Markdown behavior should be compared against Obsidian before classifying as a compatibility defect. Consider resynchronizing at nested openers and adding a compatibility test.

FIXED in ad8c76f (web 2026.11.106): the scan resumes at an inner opener and a target containing a bracket is not a link, so `oops [[broken then [[Good]]` now links to Good. `TestBacklinksResyncAtNestedOpener` failed with `backlinks = [Real.md]` before the fix. The same run also stopped counting `[[links]]` inside fenced blocks and inline code (see bughunt-2026-11-16-wikilink-prose.md).

### Other static candidates requiring independent reproduction

- Backlinks publication race: FIXED in 13f5150 — `Backlinks` retries the build against the newer snapshot (up to four attempts) instead of answering from the version it refused to publish, and only falls back to the published map when the index keeps moving underneath it.
- KOReader future timestamps: FIXED in 125f4c5 — `setProgress` always stamps a save by arrival order (`current.Timestamp + 1` when the incoming stamp is not newer), so a repeated second or a clock stepping backwards can no longer make the newer save look older; the reply carries the stored timestamp.
- KOReader enqueue race: FIXED in 1366124 (generation counter plus `attempted`, and a pass that ends with an unreplayed update clears `refreshed` so another pass starts at once).
- Editor undo may restore a snapshot over a later non-editor change, and a failed compensation can leave a partial multi-store edit (`internal/web/library_editor.go:467-520,538-546`). Needs failure injection per storage closure.
- Image-only EPUB fragments all map to the first generated page (`internal/webpub/webpub.go:159-160,194-204`), and `webpub_test.go:123-149` currently asserts that fallback, so changing it is a behaviour decision, not a clear fix.
- DOCX `mc:AlternateContent` and the RTF punctuation control words were probed only against isolated parser copies; the RTF half is covered by the confirmed `\emdash`/`\bullet` drop above, the DOCX half still needs a full `Store.ReadText` fixture.

## Round 2 — three more reproduced, two verified by trace

Probes ran in the scratch copy `/root/.hermes/cache/scratch/opds-bughunt/repo`, `go test ./internal/document ./internal/webpub -run TestProbe -v -count=1`. No real library data touched.

### `.markdown` notes are silently dropped from the tag index — FIXED in 7dd1cb4

`internal/document/store.go:112` keeps a tag group's page only when `item.Format == "md"`, but `internal/document/item.go` derives `Format` from the extension, so a `.markdown` note is `"markdown"`. `plainTextReadable` (`internal/document/text.go:84`) indexes both extensions, so the tag index knows the page and the store then filters it out. Probe: a vault with `notes.markdown` and `plain.md`, both containing `#shared`, returned **1** id for `shared` instead of 2.

Fix direction: filter on the markdown media type (or `md || markdown`) rather than the bare extension, and test both extensions plus a non-markdown document carrying `#`.
### Commented-out image tags generate phantom pages — FIXED in 7dd1cb4

`internal/webpub/pages.go:25` matches `<img src=…>` against the whole document, while the "is this really image-only" check at line 37 strips `<head>` and all markup first. An image inside an HTML comment is therefore counted as a page but contributes no text. Probe: 8 real images plus one commented-out `<img src="ghost.jpg"/>` (file present) produced **9** reading-order entries instead of 8, with a virtual page rendering an image the original document never displays.

Fix direction: strip comments and head content before extracting image sources, or extract from the same cleaned string the text check uses.
### Repeated spine references multiply generated pages — FIXED in 7dd1cb4

`internal/webpub/webpub.go:143-165` splits an image-only document on every spine reference, with no memory of having split it already. Probe: a 100-image document referenced 10 times produced **1000** reading-order entries from one archive. `manifest.sizes` and the later Positions budget are per-document, so neither bounds the multiplication.

Fix direction: split each archive entry once and reuse the generated pages for repeated references (or reject duplicate spine ids), and add a Build-wide cap on generated pages.
### Wiki state can be written past its own read limit — FIXED in 36085bb

`internal/wiki/store.go:393-419` marshals and renames with no size check, while `Open` rejects any file above `maxStateBytes` (128 MiB, line 25) and `internal/web/store_recovery.go:22-27` then renames it aside and opens the store empty. Per-page content is capped at `maxContentBytes` (2 MiB) with up to `maxPages` (10000) pages, so roughly 65 maximum-size pages exceed the limit — reachable through normal use, after which every note disappears from the UI on the next start (the file survives as `.corrupt-<timestamp>` and the move is logged).

Fix direction: enforce the limit at write time (refuse the save and report it) rather than only at read time, so the store can never persist a state it will refuse to load. Same shape applies to `internal/web/kosync.go` (64 MiB), though its entries are far too small to reach the limit in practice.
### Editor match cache is never invalidated by a metadata edit — FIXED in e4e2e8f

`internal/filefacts/store.go:54-71` keys each cached value on library, book, file size and file modification time only. `internal/web/library_editor_matches.go:104-132` reads and writes that cache, and a grep of `matchFound` across `internal/web` finds only reads — no invalidation on a metadata apply. A title/author/ISBN correction changes overrides, not the file, so the previously stored candidate stays "fresh" and the next match run skips the book.

Fix direction: include the fields the lookup consumed (title, authors, ISBN) in the cache key, or drop the entry when an editor batch touches them.

## Status

Fixed and deployed in `7dd1cb4` (web 2026.11.70) and `36085bb` (web 2026.11.71): `.markdown` tag filtering, fence tracking, ODT text:c, RTF punctuation control words, folded search offsets, commented EPUB images, repeated spine splits. Each carries a regression test verified to fail against the previous code. `2b06289` (web 2026.11.72) adds three more: EPUB navigation label text, fragment-only navigation links, and RTF surrogate pairs — twelve findings fixed in total. Fixed in `e4e2e8f` (web 2026.11.73): RTF code pages, RTF `\bin` payloads, the KoSync waiting queue keyed by reader and document, and the editor match cache (invalidated on a metadata edit instead of a state-file change), plus the Calibre 409 guard.

Fixed in `e9b1a78` (web 2026.11.78): KoSync digest eviction (a complete pass now prunes entries for books that are gone; an unreachable library or an unreadable book keeps its entry) and EPUB encoded-hash spine hrefs (the fragment is split off before unescaping, so `chapter%231.xhtml` no longer collapses to `chapter` and drops out of the reading order).

Fixed in `83b9030` (web 2026.11.80): the KoSync timestamp reply (the server stamps every save, so a repeated second or a backwards clock silently dropped the newest position while answering 200 and mirroring it; the stamp is now clamped above the stored one, so the last save to arrive wins) and DOCX `mc:AlternateContent` (Word stores a text box twice, in `mc:Choice` and `mc:Fallback`, and both were read, doubling every boxed paragraph).

Fixed in `13f5150` (web 2026.11.81): the backlinks publication race. The build now snapshots entries under the read lock, builds with no lock held (it used to write `linkCache` under `RLock`), publishes under the write lock, and rebuilds when the version moved under it — up to four attempts, then answers from whatever is published. `backlinkBuildHook` (nil in production) publishes mid-build in the test; red without the retry: `backlinks = [f7811dd...], want all three notes that link to Home`.

## KoSync enqueue race — FIXED in 1366124

`internal/web/kosync_digest.go`: a pass counted the library, then drained its waiting queue. An update queued in that window was not in the drain, so nothing replayed it against the table the pass had just published and it waited a full refresh interval (one minute).

Fixed with a generation counter rather than a timer, because the two cases had to be told apart. The digest table carries a generation that increments on every published pass; each queued update remembers the generation it was last replayed against. After a pass, anything still carrying an older generation was never replayed against the current table and sets `refreshed` to zero, so the next sync request starts another pass immediately. An update that WAS replayed and still matched nothing carries the current generation, so it is not retried until the library actually changes — which is the case the queue exists for: a device holding a different copy of the book. The follow-up pass cannot ask for a third, so unmatched updates cannot loop.

`koSyncReplayHook` (nil in production) queues an update in exactly that window. Red without the retry: `refreshed was left current, so the queued update waits a full refresh interval`; the same test asserts the follow-up pass leaves `refreshed` current, which is the anti-loop guard.
