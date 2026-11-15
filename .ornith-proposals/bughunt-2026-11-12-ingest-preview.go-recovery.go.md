# Bogo Books overnight bug-hunt — 2026-11-12

## Files read
- /mnt/data/DEV/opds/internal/ingest/preview.go (98 lines) — PreviewBatch + PreviewEntry.add + portablePath
- /mnt/data/DEV/opds/internal/ingest/recovery.go (88 lines) — PlanRecovery
- /mnt/data/DEV/opds/internal/ingest/preview_test.go (existing tests, both pass)
- Caller/read context: executor.go:RecoverContext (271–314), filesystem.go:resolveSource (121–138), journal.go:safeJournalPath (173–179), journal.go:Transition state machine.

## Functions checked
PreviewBatch, (*PreviewEntry).add, portablePath (preview.go)
PlanRecovery (recovery.go)

## Tooling
`go vet ./internal/ingest/` — clean. `go test ./internal/ingest/` — ok (cached, all green). No recovery_test.go exists.

## Finding
No bug found.

### preview.go — ruled out
- Bounds: `len==0 || len>100` returns error; test confirms 101 rejected, slice sized to len(entries) so `result.Entries[index]` is never a nil deref.
- `resolveSource` returns `(path, os.FileInfo, error)`; the returned FileInfo has no file handle to close and EvalSymlinks/Stat open no persistent fd → no resource leak. Caller ignores the resolved path string (`_`), uses only info.Size().
- Target join: `filepath.Join(targetRoot, filepath.FromSlash(TargetPath))` is only reached inside the `else` where `safeJournalPath(TargetPath)` is true (not abs, no `..`, no backslash), so no path traversal.
- Lstat error handling: `err==nil` → target_exists; `!errors.Is(err, os.ErrNotExist)` → target_unavailable; ErrNotExist → no action. Correct and complete.
- `add()` dedupes by code, so double-flagging is idempotent; Ready/Conflicts recomputed in a final pass.

### recovery.go — ruled out
- Pure function (no goroutines/locks/fds). Iterates over `transaction.Entries`; `observed[index]` guarded by `if index < len(observed)` (missing observation → zero EntryObservation), so no index out-of-range.
- Line 82 precedence `state.BackupExists || state.TargetExists && !state.TargetMatches` parses as `BackupExists || (TargetExists && !TargetMatches)` per Go's `&&`-before-`||` binding — intentional, and every non-manual-review branch is re-validated by executor.go:RecoverContext (e.g. Committing re-checks `TargetExists && TargetMatches` before executing), so the plan can never drive an unsafe overwrite.
- Ambiguous states consistently fall to RecoveryManualReview; the executor returns ErrManualReview for any ManualReview step before executing → safe by design. No unchecked-error leak and no early lock release (no lock is held here).

## Why it is safe
Neither file owns goroutines, locks, or open file descriptors; the only side-effecting calls (os.Lstat, resolveSource's Stat) leak no handles. Recovery is a pure planner whose unsafe branches are explicitly gated by manual-review, and the executor re-validates state before acting. Existing tests pass and vet is clean. No triggering sequence for a concrete bug could be identified.
