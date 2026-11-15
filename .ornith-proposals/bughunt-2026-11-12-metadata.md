# BoboBooks Overnight Bug-hunt — 2026-11-12

## Files read
- internal/metadata/apply_plan.go (all 111 lines)
- internal/metadata/calibre_apply.go (all 382 lines)

## Functions checked
apply_plan.go: `BuildApplyPreview`, `BuildFilesystemApplyPlan`, `BuildCalibreTargets`
calibre_apply.go: `CalibreCommand.Run`, `FindCalibreCommand`, `ApplyCalibreBatch`,
  `ResolveCalibreIDs`, `calibreID`, `calibreFormats`, `PreflightCalibre`,
  `BackupCalibre`, `ApplyCalibre`, `RestoreCalibre`, `FlushCalibreSidecars`,
  `parseCalibreOPF`, `validateCalibreOPF`, `verifyCalibreOPF`

Tests run: `go vet ./internal/metadata/` (clean), `go test ./internal/metadata/` (ok, 0.040s)
Tests consulted: calibre_apply_test.go, epub_apply_test.go, plan_test.go, transaction_test.go

## Finding
No bug found.

## What I ruled out (with triggering sequence considered and rejected)
- CalibreCommand.Run: output capped at maximumCalibreOutput (16 MB); stderr/stdout buffers returned by Run are closed by command.Wait. No leak.
- ApplyCalibreBatch transaction ordering: sort by BookPath -> Preflight -> ResolveCalibreIDs -> Backup (O_EXCL, 0600) -> apply+verify -> FlushCalibreSidecars; rollback restores in reverse `applied` order then flushes. Consistent and reversible (confirmed by TestApplyCalibreBatchIsReversible, 7 calls).
- ApplyCalibre failed-apply path appends target to `applied` then triggers rollback; the just-failed target is harmlessly re-restored. Not a leak or data-loss bug.
- BackupCalibre: existing backup reused only after validateCalibreOPF; mkdir only on fresh write; write + Sync + Close all error-checked.
- Verify path: series_index compared as floats (so "2" matches "2.0"); title/authors trimmed-string compare. No off-by-one in Metas loop.
- apply_plan.go: `found`/`field==""` guard prevents nil Book use; non-epub routes to OverrideChanges; sha256(jobID\x00book.ID) backup names compile (vet passed) and are job-scoped.

## Proposed diff if any
None.

## Why it is safe
All error paths return wrapped errors; contexts are cancelled via defer; no shared mutable state or locking; verified against the existing passing test suite.
