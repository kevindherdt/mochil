# BoboBooks overnight bug-hunt — reading package

- **Date:** 2026-11-12
- **Package:** reading
- **Status:** clean

## Files read (top to bottom)
- `internal/reading/store.go` (537 lines) — SyncProgress, Store, Open, dropStalePlaces, appendHistoryLocked, RestoreHistory, saveLocked, persistLocked, SetDismissed, Put, SetFinished, MarkKoSyncSeen, AcceptKoSync, LinkKoSync, RecordKoSync, addKoSyncDocument, containsString, Delete, DeleteAccount, Transfer, snapshotLocked.
- `internal/reading/sync.go` (77 lines) — SyncCoordinator (+ FindDocument/Link/Record/Acept/MarkSeen), SyncCandidates, SyncMatchKind, ShouldOfferCandidate, DevicePosition.
- Helpers read for context: `internal/reading/state_clone.go` (clonePosition/clonePositions/ensureAccountLocked/capturePositionRollback/captureHistoryRollback/captureStoreData), `internal/reading/observe.go` (Observe/notifyLocked), `internal/reading/model.go` (ValidFraction/EquivalentPosition/ValidAnchor/ValidUpdate).

## Functions checked
Store: Open, dropStalePlaces, appendHistoryLocked, RestoreHistory, saveLocked, persistLocked, SetDismissed, Put, SetFinished, MarkKoSyncSeen, AcceptKoSync, LinkKoSync, RecordKoSync, Delete, DeleteAccount, Transfer, snapshotLocked, notifyLocked.
Coordinator/standalone: FindDocument, Link, Record, Accept, MarkSeen, SyncCandidates, SyncMatchKind, ShouldOfferCandidate, DevicePosition.

## Toolchain note (ruled out as a bug)
`sync.go:63` calls `now.Unix()` and the repo uses `time.Unix(...)` throughout. In this environment's toolchain
(`golang.org/toolchain@v0.0.1-go1.26.0`) the method/function is genuinely spelled `Unix`/`Unix` — a minimal
standalone program using both compiled and produced a binary, and `go build/vet/test ./internal/reading/` all pass.
So `Unix` is the correct spelling here, not a typo, and the code builds. Not a finding.

## Finding
No bug found.

## What I ruled out (with triggering sequence where relevant)
- **Resource leak / orphaned account (RecordKoSync early-return):** If KOReader progress is older than the saved
  location (`position.UpdatedAt > updatedAt+999`), the function returns before persisting. It only reached that point
  after `ensureAccountLocked` may have just created an empty account map. The early-return path calls `rollbackAccount()`
  (only when non-nil) to delete that fresh map, so no empty account leaks into the store. Sequence verified: new account
  + stale timestamp → map created, immediately removed.
- **Rollback correctness (all mutation methods):** `Put`/`RecordKoSync`/`RestoreHistory` capture `rollbackHistory`
  *before* any `appendHistoryLocked`, capture `rollbackPosition` before overwrite, and `rollbackAccount` from
  `ensureAccountLocked`. `persistLocked` rolls them back in reverse order on disk failure. This is exactly what
  `write_rollback_narrow_test.go` tests (a failed write undoes only the attempted record, other accounts untouched).
- **saveLocked temp file:** `os.CreateTemp`→`name`→`defer os.Remove(name)`; every error path either closes the fd or
  returns before the defer exists, and after `os.Rename` the temp is gone so the deferred remove is a harmless no-op.
  No fd/temp leak.
- **Locking:** every public method holds `s.mu` for the whole op including disk I/O and `notifyLocked`; the observer
  contract in `observe.go` explicitly requires returning at once. No lock-released-too-early or deadlock in the code.
- **`Put` conflict path:** stale client with an `EquivalentPosition` is acknowledged (returns `clonePosition(current)`)
  without bumping locators/revision; otherwise `ErrConflict`. Intentional idempotency, tested in `store_test.go`.
- **`DevicePosition`/`ShouldOfferCandidate`:** slice/last-space cut bounded at 80 runes with a >=48 guard; candidate
  freshness compares same unit (seconds) consistently. No off-by-one / nil-deref.

## Proposed diff
None.

## Why it is safe to ship as-is
No function has a concrete failure sequence (race, leak, unchecked error, nil-deref, off-by-one, or premature unlock).
All mutations are covered by the narrow-rollback tests and pass `go test ./internal/reading/` cleanly.
