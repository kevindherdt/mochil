# Bughunt 2026-11-12

## Files read
- internal/metadata/commit.go (CommitReview, wrapCommitRollback)
- internal/metadata/epub_apply.go (ApplyEPUBBatch, ApplyEPUB, RestoreEPUB, PreflightEPUB, rewriteEPUB, updatePackage, replaceElement, packagePath, validateEPUB, zipEntry, createExclusiveBackup)
- internal/metadata/commit_test.go, epub_apply_test.go (existing tests)
- internal/web/metadata_http.go (caller context)

## Functions checked
CommitReview, wrapCommitRollback, ApplyEPUBBatch, ApplyEPUB, RestoreEPUB, PreflightEPUB, rewriteEPUB, updatePackage, replaceElement, packagePath, validateEPUB, zipEntry, createExclusiveBackup. `go vet ./internal/metadata/` clean, `go test ./internal/metadata/` passing.

## Finding
No bug found.

## What I ruled out (trigger-sequence checks)
- ApplyEPUB temp-file leak / double-remove: after successful `os.Rename(temporaryPath, path)` the deferred `os.Remove(temporaryPath)` runs on an already-moved file and returns ENOENT, whose discarded return value is harmless. No leak; no panic. Confirmed by TestApplyEPUBKeepsTheBooksFilePermissions, which asserts zero leftover `.bobobooks-*` files after a successful repair.
- nil-deref on Lstat failure: `if err != nil || !info.Mode().IsRegular() || ...` short-circuits on `err != nil` (Go `||`), so `info.Mode()` is never touched when Lstat fails. Same pattern in PreflightEPUB.
- Rollback ordering in CommitReview: MarkApplied failure invokes undoOverrides() then rollbackSource(); overrides-not-yet-applied path returns before assigning a real undoOverrides (defaults to no-op). TestCommitReviewRollsBackEveryLayerWhenJobCannotCommit verifies source rollback fires exactly once and the override is rolled back.
- Batch rollback reverse iteration: `for index := len(applied) - 1; index >= 0; index--` restores applied targets in reverse (LIFO) order; only targets whose ApplyEPUB returned nil are in `applied`, so a failed target is never restored-and-mangled.
- Size guards: io.ReadAll(io.LimitReader(r, maximumPackageBytes+1)) plus `len(data) > maximumPackageBytes` bounds every EPUB/OEPF read (zipEntry, rewriteEPUB opf branch) to exactly the max.
- Atomic swap: temp file in the book's own dir + os.Rename within the same dir/filesystem; backup is created outside the library first via O_EXCL, so the book is never missing even mid-replace.
- Caller safety (metadata_http.go): apply is serialized with metadataApplyMu.TryLock(), gated on a confirmation token, and MarkApplied requires status=="resolved" before durable state is written — so a failed commit cannot mark a non-resolved job applied.

## Proposed diff
None.

## Why it is safe
The transaction is multi-layered, deterministic, and fully covered by existing tests. Every write is atomic (temp + rename), every failure path restores prior layers in reverse, every file read is size-bounded, and the only deferred file removal that runs post-rename is a harmless no-op. Nothing here introduces a race, leak, unchecked error, nil-deref, or off-by-one.
