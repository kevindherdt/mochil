# Overnight bug-hunt: musicnames / musicrename

## Files read
- /mnt/data/DEV/opds/internal/musicnames/tidy.go (all 114 lines)
- /mnt/data/DEV/opds/internal/musicrename/musicrename.go (all 248 lines)

## Functions checked
musicnames: TidyMessage, firstNonEmpty, ParseTidy, words, Reconcile, ApplyTidy.
musicrename: Engine.abs, missing, Engine.plan, Engine.save, Engine.Apply, Engine.revert, Engine.Load, Engine.Latest, Engine.Undo.
Verified callers/tests: musicnames/musicnames.go ValidateRename; musicrename_musicrename_test.go (7 tests). `go vet` and `go test` both pass for both packages.

## Finding
No bug found.

## What I ruled out (with triggering sequences)
- `Apply` rename failure path: `err` is initialised to a sentinel and only replaced by `os.Rename` when `missing(to)`. If a target appears meanwhile (concurrent process — the Engine lock only serialises musicrename usage), revert reverts every Done move newest-first; if all put back, state→"failed" and the error says files were restored; if some are stuck, state stays "applying" and Undo is retried. Tested by TestAFailureHalfwayPutsTheAlreadyMovedFilesBack and TestUndoReportsFilesItCannotPutBack.
- `save` temp-file handling: writes→Sync→Close, `defer os.Remove(name)` cleans up only on failure paths (on success the temp is renamed away, so the deferred Remove errs harmlessly). No leaked fd/temp file.
- `Apply`/`revert`/`plan` `e.abs(...)` errors are ignored in a couple of spots — but plan already validated abs(move.From/To) succeeds, and ledger.Moves originate from plan, so abs never fails there. Not reachable.
- `Reconcile` only accepts cleaned as a sub-multiset of original words (by letter/digit), so no new word, reorder, or duplication passes; tested by TestTidyMayOnlyRemoveWordsNeverAddOrChangeThem.
- `missing` on "" is not reachable in practice (abs is validated before use), so no false-positive empty-path bug.
- `encoding/hex` import compiles (vet exit 0); `time.RFC3339` and the ledger round-trip (save→Load id check) are intact per TestLedgerIdsCannotReachOtherFiles.

## Why it is safe
Both packages are already heavily audited; the safety invariants (ledger-first write, mid-batch revert, overwrite guards, word-subset reconcile) are covered by the existing test suite and hold under the analysis. No change proposed.
