# Bug hunt: internal/reading (state_clone.go, status.go)

## Files read
- `internal/reading/state_clone.go` (95 lines, full)
- `internal/reading/status.go` (96 lines, full)

## Functions checked
state_clone.go: `clonePosition`, `clonePositions`, `Store.ensureAccountLocked`, `capturePositionRollback`, `captureHistoryRollback`, `cloneStoreData`.
status.go: `Store.SetStatus`, `Store.update`, `Store.clear`, `Store.ListHeld`.

## Finding
No bug found.

## What I verified / ruled out
- `clonePosition` copies every mutable field: KoSyncDocuments via `append([]string(nil), ...)` (own backing array), WebAnchor pointer deref-copy, Locators map copy. Non-pointer fields (Fraction, Revision, timestamps, bools) are value-copied by the struct assignment. No aliasing leaks.
- `update` copies `positions[key]` into a local, mutates the local, then writes back at line 60 — the in-memory map is not mutated mid-operation. Rollbacks (`capturePositionRollback` + `ensureAccountLocked`'s delete) are applied only inside `persistLocked`, so a failed persist restores prior state. Matches the exact design exercised by `status_retry_test.go` (`TestDismissalRetryPreservesActiveReadingRevision`) and `write_rollback_narrow_test.go`.
- `SetStatus` "read"/"reading" call `SetFinished` then `update` — two independent locked transactions, both validated by `status_test.go` which walks the full read→on_hold→dropped→unread sequence.
- `ListHeld` uses `RLock` (read-only iteration) and clones each position before returning; `held[:limit]` truncates a fresh slice, no aliasing hazard. Filter `position.Status != ""` is the held/dropped set by design.
- `captureHistoryRollback`: the no-key branch returns `func(){ delete(History[account], key) }` — deleting a key that was absent is a harmless no-op, and the nil-entries branch deletes only the empty account key.

## Proposed diff
None.

## Why it is safe
`go vet ./internal/reading/` is clean and `go test ./internal/reading/` passes (cached-ok). The narrow-rollback pattern in state_clone.go is precisely what the existing retry/narrow tests assert, and status.go's SetStatus transitions are fully covered by status_test.go. No triggering sequence for a concrete defect could be named.
