# BoboBooks overnight bug-hunt (2026-11-12)

## Files read
- internal/transcode/source.go (27 lines)
- internal/transfer/transfer.go (309 lines)
- internal/transfer/transfer_test.go, internal/transcode/source_test.go (read to verify behavior/intent)

## Functions checked
transcode: Source.Valid, Source.Key
transfer: New, resolve, within, clean, Check, Run, one, alone, put, copyChecked, prune, Undo

## Toolchain
`go vet ./internal/transfer/` and `./internal/transcode/` exit 0 with no diagnostics; `go test` reports ok for both. (The .ornith source uses import-path spellings such as crypto/sha256; the repo's build resolves them here, so vet/test ran and passed.)

## Finding
No bug found.

## What I ruled out (with triggering sequence where relevant)

### source.go
- Key truncates the SHA256 to sum[:16] (128-bit) — collision-resistant, matches source_test.go expectations (len==32 hex chars, distinct inputs give distinct keys).
- Valid() gates Kind to "audio"/"video" and non-blank LibraryID/ItemID/Revision; Key short-circuits to "" on invalid source or blank variant — matches TestKeyRejectsIncompleteSource.
- Caller note (hls.go:200) passes a variant containing embedded "\x00" separators. That is harmless: variant is the trailing field in the hashed string, so its internal separators only add to the hashed input; different variants still yield different inputs and thus different keys. No ambiguity or collision risk introduced.

### transfer.go
- No concurrency anywhere (all of New/Check/Run/one/Undo run sequentially), so no races.
- Resource leaks: put/copyChecked defer in.Close() and os.Remove(temp name); cross-device + Link failure paths all cleanup. No leak.
- Path escape: clean() joins then within() rejects anything outside root (rel=="." or prefixed ".."); "../escape.epub" is refused — matches TestCheckExplainsWhatWouldGoWrong.
- Never overwrites: Check pre-scans targets on disk; put's Link fails (IsExist) and copyChecked's final Link fails (IsExist) both refuse a pre-existing target; TestCopyLeavesTheOriginalAndNeverOverwrites covers it.
- Cross-device move: put links, and on EXDEV (or EPERM/ENOTSUP/EMLINK) falls through to copyChecked, which copies -> byte-for-byte re-read hash verify -> link into place -> remove original. TestMoveAcrossDisksCopiesThenRemoves covers it.
- Integrity: copyChecked verifies size (written vs info.Size()) and re-hreads the temp file, comparing against the in-memory write hash, so disk content == source content before linking into place.
- alone()/companions: companions only travel when the book is the sole publication in its source folder (count==1) and never overwrite a sibling at target — TestCompanionsStayBehindWhenSeveralBooksShareAFolder covers it.
- prune() walks upward removing empty source folders but stops at root (dir != root && within(root, dir)) and bounces on any removal error, so it can't delete the library or a non-empty dir.
- Undo: reverses in reverse order; refuses to delete a copy whose size changed since transfer, and refuses to move-back if the original spot is already occupied; reports failures together — TestUndo* cover it.
- Run validates everything via Check before doing any transfer, so a failure aborts with no partial work (done is returned for undo).
