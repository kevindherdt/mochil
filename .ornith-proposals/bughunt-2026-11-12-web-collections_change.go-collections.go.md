# Bug Hunt — 2026-11-12 — internal/web

## Files read
- internal/web/collections_change.go (full, 42 lines)
- internal/web/collections.go (full, 538 lines)
- Helpers read for context: internal/web/collections_state.go (cloneCollectionData), internal/web/smart_collection_rules.go (normalized/valid/matchesDetails/needsReading/gapKey/seriesWithGaps/gapSeries)

## Functions checked
change (collections_change.go); newCollectionStore, saveLocked, persistLocked, list, deleteAccount, create, remove, member, resolveCollection, resolveSmartCollection (collections.go).

## Verification done
- `go vet ./internal/web/` → clean (exit 0, no output). Package compiles; `encoding/hex` is a valid stdlib import.
- `go test ./internal/web/` → ok (cached). Passing, incl. collections_redundant_clone_test.go and smart_collections_test.go.
- Head commit 66b8a5 already applied the per-library dedup of Store.Books() (booksByLibrary cache) + removed the now-dead collectionStore.update; the reviewed files are the post-commit versions.

## Finding
No bug found.

## What I ruled out (with triggering sequence, or why not a bug)
- **change() locking / rollback**: mutex held via `defer s.mu.Unlock()` across the whole mutation including `s.persistLocked(previous)`. `previous := cloneCollectionData(s.data)` is captured *before* `c.Name`/`c.Rule` are assigned; `persistLocked` restores `s.data = previous` on any save error. So there is no window where the lock is released before persist, and a failed disk write rolls back cleanly. No triggering sequence that corrupts state.
- **change() rule escaping to heap**: `rule = &normal` takes the address of a local that is stored into `s.data.Accounts[..].Rule`. Go escapes `normal` onto the heap (single-threaded store, no goroutine outlives the call), so no dangling pointer.
- **resolveCollection dedup**: member loop now caches `Store.Books()` per `lib.ID` in `booksByLibrary`; verified by TestResolveCollectionClonesEachLibraryOnceRegardlessOfMemberCount (asserts backend.reads == 1 for 3 members). Not a bug.
- **saveLocked error handling**: Chmod → Encode → Sync → Close are all checked; `os.Rename` only runs when `err == nil`, so a corrupted/short write is never promoted to the real path and the temp file is removed by `defer os.Remove(name)`. No data loss, no leak.
- **member() no-op paths**: adding an existing member or removing an absent member returns `nil` without persisting — correct (nothing changed to save).
- **remove() slice idiom**: `append(items[:i], items[i+1:]...)` then reassign to `s.data.Accounts[account]` under lock is the standard in-place remove; correct.
- **Pagination** in resolveSmartCollection/seriesWithGaps: `request.Offset += len(page.Items)` with `!page.HasMore || len(page.Items) == 0` termination — no infinite loop, no off-by-one.
- **PATCH handler**: delegates rule normalization/validation to change() (returns errInvalidRule/errNotSmartCollection → 400). `len([]rune(name)) > 80` bounds the name by runes. No unchecked error.

## Proposed diff
None — the reviewed code is correct and already covered by tests.

## Why it is safe
All mutation paths are lock-guarded with correct rollback; error propagation in saveLocked prevents partial writes; dedup and pagination are verified by existing passing tests. No runtime bug (race, leak, unchecked error, nil-deref, off-by-one, or early lock release) is present.
