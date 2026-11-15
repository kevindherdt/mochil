# Bug Hunt — internal/annotations (2026-11-12)

## Area scanned
`internal/annotations` — the JSON-backed, mutex-guarded annotation store (Readium/KOReader sync). Read-only investigation this run; no source edited.

## Files read
- `internal/annotations/store.go` (263 lines) — Store: Open, List, ExportAccount, DeleteAccount, Apply, saveLocked, cloneAnnotation.
- `internal/annotations/model.go` (105 lines) — Annotation/Change/Result types and validation helpers (Valid, SameContent, anchorsEqual, locatorsEqual).
- `internal/annotations/store_test.go`, `write_rollback_narrow_test.go`, `write_scaling_test.go`, `interop_contract_test.go` — existing tests.

## Finding
No bug found.

This is the narrow-per-publication-rollback pattern (last commit `19ea9ea Narrow rollback scope + lock contention in 4 JSON-backed stores`), and it is thoroughly covered by tests that all pass (`go test ./internal/annotations/...` → ok, cached).

What I checked for concrete triggering sequences and ruled out:
1. **List / ExportAccount nil map reads** — `s.data.Accounts[account][key]` on a missing account/library returns the zero `publication` (nil Items); the `for` loop is skipped, no panic. Verified against tests.
2. **Apply revision/conflict logic** — revision bumps only on applied changes; stale no-op changes (SameContent) are reported in `Applied`, genuinely-different stale changes land in `Conflicts`; the publication revision is not corrupted either way. Covered by `TestStoreRejectsSameItemConflictWithoutBlockingOtherChanges`.
3. **Mid-batch abort at MaximumItemsPerBook (10000)** — `!exists && len >= 10000` triggers `rollbackPublication()` before the map grows; the rejected item and prior revision are restored. Covered by `TestApplyRollsBackPartialBatchWhenPerBookLimitExceeded`.
4. **Failed persist rollback** — save failure restores exactly the attempted account/publication and leaves siblings untouched, for both newly-created and existing accounts/publications. Covered by `write_rollback_narrow_test.go` (4 tests).
5. **saveLocked temp-file leak** — `defer os.Remove(name)` runs after CreateTemp; on success the rename consumes the temp and the deferred Remove is a harmless no-op. No leak.
6. **saveLocked Chmod/close ordering** — `err` is threaded through Chmod→EncodeJSON→Sync→Close correctly.
7. **Callers** — `internal/web/annotation_http.go` (List since=X, ExportAccount, Apply, DeleteAccount), `account_export.go`, `account_delete.go`, `multi_runtime.go` all use the documented semantics; none relies on an edge behavior that would be a bug.

## Proposed diff
None.

## Why it is safe
This run was read-only; no files were written or edited in the repo. Verdict based purely on source inspection plus a passing read-only `go test` run. The package is already heavily audited and no real triggering sequence was found.
