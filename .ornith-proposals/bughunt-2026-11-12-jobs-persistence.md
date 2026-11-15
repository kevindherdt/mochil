# Job-pool overnight bug-hunt

## Files read
- `internal/jobs/persistence.go` (107 lines) — `loadPersistent`, `persistLocked`
- `internal/jobs/pool.go` (388 lines) — `New`, `NewPersistent`, `newPool`, `Submit`, `Do`, `Wait`, `Cancel`, `State`, `Snapshot`, `Close`, `worker`, `execute`, `report`, `closeDoneLocked`, `removeOrderLocked`, `pruneLocked`, `runContained`, `persistOrLog`
- `internal/jobs/pool_test.go`, `persistence_test.go`, `ownership_regression_test.go` (all tests, top to bottom)

Verification: `go vet ./internal/jobs/` → exit 0; `go test ./internal/jobs/` → pass; `go test -race ./internal/jobs/` → pass (1.4s).

## Functions checked (per function)
- `persistLocked`: atomic temp-file → chmod 0600 → encode → Sync → close → rename. `os.Remove(name)` via `defer` cleans the temp on failure. Correct.
- `loadPersistent`: 4 MiB cap check (`4<<20`), JSON decode + version check, per-entry validation, interrupted running/queued restored as failed, `seen` map catches duplicate keys. Only `p.history` most-re recent states are restored, so no prune needed afterward. Correct.
- `Submit`: locks; rejects closed/duplicate; writes state; on persist failure rolls back and re-persists; on full-queue drops the record and persists the rejection. `removeOrderLocked` prevents `order` duplicates. Correct.
- `execute`: guards `p.done[job.key] == job.completion` (coalesce), `runContained` turns panics into failures, re-reads state under lock after run, closes done exactly once via `closeDoneLocked`. Correct lock pairing (manual Lock/Unlock, then Lock+defer Unlock).
- `Cancel`/`Close`/`Close().wait.Wait()`: ownership semantics (pending stays true until the old closure exits) — this is the explicit contract asserted by `ownership_regression_test.go` and `pool_test.go::TestCanceledKeyCannotBeReusedUntilOldClosureExits`, so it is intended, not a leak.
- `closeDoneLocked`: closes the done channel exactly once (guarded select). Correct.
- `report`: bounds progress; persists on 2s interval or completion. Correct.
- `pruneLocked`: only removes keys that are neither pending nor queued/running; `removeOrderLocked`/`pruneLocked` keep `order` consistent. Correct.

## Finding
No bug found.

## What I ruled out (suspected-but-verified-safe)
1. `Cancel` leaving `pending[key] == true` after canceling a queued/running job (pool.go ~line 191-196). This is deliberate: the tests `TestCanceledKeyCannotBeReusedUntilOldClosureExits`, `TestCanceledQueuedJobRetainsKeyUnderHistoryPressure`, and `TestCanceledRunningJobRetainsKeyUnderHistoryPressure` assert that a key stays a duplicate until its old closure/dequeue exits. Re-submitting returns `ErrDuplicate` by design.
2. Double `close` of the completion channel — `closeDoneLocked` guards with a closed-channel check, and tests exercise the cancel-during-run and queued-cancel paths.
3. Lock released too early / deadlock — `persistLocked`/`pruneLocked`/`removeOrderLocked`/`persistOrLog` are the `*Locked` family and are only called under `p.mu`; `execute`'s two Lock/Unlock regions are balanced. `go test -race` clean.
4. Persistence atomicity — temp + rename guarantees no partial file; temp cleanup on error via `defer os.Remove`; chmod 0600 + 4 MiB cap respected.

## Proposed diff
None.

## Why it is safe
Both files are fully audited top-to-bottom, `go vet` is clean, and the full test suite passes under the race detector. Every suspected concurrency/state-invariant issue traces to a documented, test-asserted contract rather than a defect. No deterministic triggering sequence for a runtime failure exists.
