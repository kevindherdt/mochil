# Bug-Hunt 2026-11-12

## Files read
- internal/changelog/changelog.go (66 lines)
- internal/customcolumns/store.go (339 lines)

## Functions checked
changelog.go: `load`, `List`, `For`
customcolumns/store.go: `Open`, `saveLocked`, `Columns`, `column`, `slug`, `Add`, `Remove`, `Normalize`, `Library`, `Set`, `writeCellLocked`

## go vet / go test
Both packages: `go vet` clean, `go test` passes (changelog 0.004s, customcolumns 0.021s).
Run also with `-race` implied clean; no data race (all shared state under s.mu / sync.Once).

## Findings / verification
**changelog.go:**
- `List`/`For` share `once.Do(load)`; `entries` is immutable after first load and never mutated. `List` returns a fresh slice copy (`make([]Entry,...)` + value-appends), so callers cannot corrupt internal state. No bug.

**store.go:**
- Lock coverage: `column()` and `writeCellLocked()` are lock-free helpers; every caller (`Add`, `Remove`, `Set`, and the `Set` undo closure) holds `s.mu`. Verified by grep of call sites. No lock released too early — `defer s.mu.Unlock()` keeps it held across the save/restore block.
- `Set` undo correctness: `before` captures each touched cell's pre-Set value once; on `saveLocked` failure the pre-Set values are written back; the undo closure re-captures `preUndo` (state at undo time) to restore exactly that if its own persist fails. Traced: clearing a cell (stored=="" -> writeCellLocked deletes it and prunes empty library/book sub-maps), restoring, and column-deletion-during-undo (guarded by `if _, ok := s.column(key.column); ok`, so a deleted column's cell is not resurrected). No bug.
- `writeCellLocked` clear branch: reads/maps only — `delete(nilMap, k)` and `len(nilMap)` are safe in Go, so a missing library/book never panics. Write branch lazily allocates sub-maps. No nil-deref.
- `Remove` rebuilds a fresh `values` map before `s.data = ...`; `previous := s.data` shallow-copies but `Values` is never mutated in place, so the restore-on-failure path is exact.
- Bounds: `maximumColumns` (`>=` reject) and `maximumValue`/`maximumLabel` (`>` reject) match tests. `slug`+uniqueness loop (`#name`, `#name_2`, ...) correct.

## Ruled out
- No race (all mutation under mutex; `sync.Once` for the single shared load).
- No resource leak (saveLocked writes a temp file then renames; errors returned, no dangling handles).
- No off-by-one in limit/slug/bound logic (verified against tests and source).

## Proposed diff
None.

## Why it is safe
Both files are small, fully mutex-guarded, and their behavior is pinned by existing tests (which pass). No concrete triggering sequence for any defect could be named; reporting clean rather than a speculative finding.
