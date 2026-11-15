# BoboBooks Overnight Bug Hunt — 2026-11-12

## Files read
- `internal/reading/observe.go` (complete, 32 lines)
- `internal/reading/query.go` (complete, 128 lines)

## Functions checked
`observe.go`: `Observe`, `notifyLocked`.
`query.go`: `ExportAccount`, `History`, `Get`, `FindKoSyncDocument`, `List`, `ListLimit`, `ListLibraryLimit`, `Has`, `listPositions`, `positionBefore`.
Callers verified via grep: `notifyLocked` called in `store.go` (lines 263, 291, 397); clone helpers in `state_clone.go`/`store.go`; tests present (`query_test.go`, `observe_test.go`). `go vet` clean, `go test` ok (cached).

## Finding
No bug found.

## What I ruled out (the one function worth scrutinizing)
`listPositions(source, finished, limit, libraryID)`:
- **`sort.Search` monotonicity**: `positions` is maintained newest-first (descending `UpdatedAt`). The predicate `positionBefore(position, positions[index])` is false for indices whose element is newer than the item (small index) and true once elements become older (large index) — exactly the false-then-true shape `sort.Search` requires, so it returns the correct sorted insertion index `k` in [0, len].
- **Boundary handling**: when `k >= limit` (item sorts beyond the top-N) the loop `continue`s and drops it — correct.
- **Insert + trim**: on `k < limit`, `append(positions, Position{})` grows by one, `copy(positions[index+1:], positions[index:])` shifts the tail right (safe overlap since dst is strictly after src, and Go's copy handles overlap), `positions[index] = position` writes the item, then `positions = positions[:limit]` trims back to `limit`. Net effect = insert-at-rank then drop the oldest — invariant "positions = top-`limit` newest, sorted newest-first" is preserved every iteration.
- **Empty/early iterations**: with `len(positions)==0`, `sort.Search` returns 0, `copy` copies 0 bytes (dst empty), item written at 0.
- **Tie-break**: `positionBefore` falls to LibraryID asc then BookID asc; deterministic, no ambiguity.

Other functions: all take `RLock` and return cloned copies (no aliasing into `s.data`); map iteration is fine because `ExportAccount` sorts afterward and `FindKoSyncDocument` returns only the first match; `Has` and `History` are straightforward.

`observe.go`: `notifyLocked` fires `Finished` only on a not-finished→finished transition (`after.Finished && !before.Finished`) and `Reading` on progress (`!after.Finished && after.Fraction > 0`), matching the `Event` semantics. Contract (return-at-once while store locked) is a caller responsibility, not a defect here.

## Proposed diff
None.

## Why it is safe
Everything reads under `RLock`, returns clones, and the single non-trivial algorithm (`listPositions`) is provably invariant-preserving with correct boundary and tie handling.
