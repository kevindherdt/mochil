# BoboBooks overnight bug-hunt — internal/catalog/overrides.go + overrides_transfer.go

## Files read
- /mnt/data/DEV/opds/internal/catalog/overrides.go (514 lines)
- /mnt/data/DEV/opds/internal/catalog/overrides_transfer.go (57 lines)

## Functions checked
- OverrideStore.Get
- OverrideStore.SetArtwork / DeleteArtwork
- OpenOverrideStore
- OverrideStore.Apply / ApplyWithUndo (+ captured/abort/undo closures)
- OverrideStore.Reset (+ undo closure)
- OverrideStore.saveLocked (atomic temp-file write)
- cloneOverrideLibraries
- OverrideBackend.Wrap/Scan/AQUIRE/Books/Book/CatalogVersion/Underlying
- unwrapBackend, CoverCapability, PageCapability, MetadataHydrationCapability
- BookID, OverrideStore.Transfer (+ undo closure)

## Verification
- `go build ./internal/catalog/` (with -a): exit 0, no output.
- `go vet ./internal/catalog/`: clean.
- `go test ./internal/catalog/`: ok (cached) — full suite passes.
- Method `Underlying` (lines 461/493/497) is byte-identical across definition, anonymous-interface assertion, and call site — internally consistent, no compile bug.

## Finding
No bug found.

### Ruled out (and why they are safe)
- **Unlock-too-early / races:** every mutation holds `s.mu.Lock()` via `defer ... Unlock()`; undo closures re-acquire the lock; reads (`Get`, `CatalogVersion`) use `RLock`; `generation` is only touched under the lock. No shared-state access outside the lock.
- **ApplyWithUndo atomicity:** map iteration order is random, but every validation failure calls `abort()`, which restores each captured (pre-batch) entry and deletes a newly-created library, so the whole batch is rolled back before persisting. Tests `TestApplyWithUndoRollsBackPartialBatchOnValidationFailureWithoutDisturbingOtherBooks` and `write_rollback_narrow_test.go` cover this.
- **saveLocked resource leak:** temp file is `Close()`d before `os.Rename`; `defer os.Remove(name)` is a no-op error after a successful rename and cleans up on failure path. No leaked handles.
- **nil derefs:** `books := s.data.Libraries[libraryID]` reads are safe on a missing key (nil map read returns zero,false); `Reset` returns a no-op undo when `!ok` before touching the map; `Transfer` reads `s.data.Libraries[from][oldID]` safely when `from` is absent.
- **Reset error path:** on save failure it restores `priorValue` (pre-reset) — correct rollback whether the entry was deleted or overwritten.
- **Transfer aliasing (move=false):** `value` is struct-copied so nested slices/maps (Authors/Tags/Identifiers) share backing storage between source and destination. Ruled out as a bug because the store never mutates these slices in place (Get/clone copy on write), so no observable aliasing.
- **undo re-capture:** undo reads current state into `beforeUndo` before restoring, so a failed undo save restores exactly the pre-undo state, not the pre-apply state.
