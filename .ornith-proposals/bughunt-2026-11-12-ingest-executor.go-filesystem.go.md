# Boughunt 2026-11-12 — internal/ingest (executor.go, filesystem.go)

## Files read
- /mnt/data/DEV/opds/internal/ingest/executor.go (470 lines)
- /mnt/data/DEV/opds/internal/ingest/filesystem.go (224 lines)
- Supporting files read only for contract verification (NOT reviewed this run): journal.go (Transition, journalWithRoom, validateJournal), recovery.go (PlanRecovery, EntryObservation), plan.go (unrelated preview package), imported.go (ImportedStore.Mark/Has/seedImported).
- executor_test.go read to confirm tested behavior and existing coverage.

## Functions checked
executor.go: NewExecutor, Plan, Transactions, Transaction, Discard, Execute/ExecuteContext, executeCopying, executeVerified, Recover/RecoverContext, failAndRollback, loadTransaction, saveTransaction, newTransactionID, boundedError, journalWithRoom, ForTarget, markImported.
filesystem.go: observe, copyEntry, contextReader, commitEntry, resolveSource, ensureManagedDirectory, target, existingDirectoryRoot, withinRoot, fileMatches, syncDirectory.

## Verification performed
- `go vet ./internal/ingest/` → clean (exit 0).
- `go test -count=1 ./internal/ingest/` → ok (fresh, not cached).
- `go test -race -count=1 ./internal/ingest/` → ok.
- Imports `crypto/sha256` and `encoding/hex` resolve in the Go 1.26.0 toolchain (New/Sum256; Encode/EncodeToString); not bugs.

## Finding: No bug found.

Ruled out each category the prompt asked for, with triggering sequences:

- Race / lock released too early: every public operation (Plan, ExecuteContext, Discard, RecoverContext) holds `e.mu` for the entire copy→verify→commit→recover sequence via `defer e.mu.Unlock()` — the lock is NOT released before the heavy filesystem work finishes. The journal store and imported store carry their own mutexes, and `go test -race` passed. No data race.

- Resource leak: `copyEntry` closes `output` explicitly AND via defer, and the defer removes the `.part` temp whenever `remove` is still true (i.e. on any error path); on success `remove = false`. `fileMatches`, `syncDirectory`, `resolveSource`, `existingDirectoryRoot` all close their handles via `defer`. No leak.

- Unchecked error: the only ignored `os.Remove`/`os.Rename` calls are intentional best-effort cleanup (temp/temp-dir removal during rollback and recovery) and are documented as such. The meaningful failures (Link, Sync, Save, rename of the journal) are all checked.

- Nil-deref: no unchecked pointer deref. `Transactions()` returns copies of slice elements (safe). `Imported().Mark/Has` and `NewExecutor` nil-check their receivers/args.

- Off-by-one / size guard: the `maxFileBytes+1` limit in `copyEntry` is intentional — it over-reads by one byte so a source that grows past the plan-time size trips the `written != entry.Size` guard rather than silently truncating. `journalWithRoom` was verified against its test `TestJournalRotationKeepsRecoverableTransactions` and reasoning: it only ever removes terminal transactions, never exceeds the room.

- TOCTOU overwrite safety: targets are created with `os.Link` (POSIX no-clobber, atomically fails with ErrExist if the target exists), and both the temp and target live under `targetRoot` so they share one filesystem. `executeVerified` re-checks the target does not exist before committing, and `commitEntry` refuses to overwrite. A target appearing after plan → rollback with a durable "nothing was overwritten" error (covered by TestExecutorNeverOverwritesTargetAppearingAfterPlan).

## Proposed diff
None.

## Why it is safe
The ingest flow is a closed state machine (planned → copying → verified → committing → committed) with every durable transition journaled and re-validated on recovery. The reviewed code enforces no-clobber commits, digest verification, bounded sizes, root confinement, and graceful rollback without mutating sources or clobbering external targets. Nothing to change.
