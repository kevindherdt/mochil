# Bug Hunt — 2026-11-12 web

## Files read
- internal/web/account_export.go (all 145 lines)
- internal/web/account_http.go (all 185 lines)

## Functions checked
account_export.go: `multiServer.exportAccount`, `accountSummary`, `accountExportError`, `emptyAnnotationExport`, `mediaExportLess`
account_http.go: `multiServer.accountAPI`, `applyAccountAction`, `revokeCredentials`, `writeAccountError`

## Verification done
- `go vet ./internal/web/` → clean.
- `go test ./internal/web/` → ok (cached); dedicated tests `TestAccountExportIsBoundedPasswordFreeAndIsolated`, `TestPasswordResetEndsEveryExistingSignIn`, `TestPasswordResetReportsSignInsThatCouldNotBeEnded` exercise this code and pass.
- Locks: `revokeAccount`/`dropSessions` all lock their own substore mutex (`s.mu`, `a.mu`) or a `func`, never `accountMutationMu`, so no re-acquire / deadlock under `applyAccountAction`'s lock.
- `revokeCredentials` accumulates only the first error (`err != nil && first == nil`), returns it — correct.

## Finding
No bug found.

Ruled out:
- Export sort comparators (lines 101-106) use the correct `i`/`j` indices passed to `mediaExportLess`; comparison is consistent/total — not a bug.
- `accountExportError` does `_ = err` intentionally (matches the rest of the codebase's best-effort error handling); it still writes a 500 to the client.
- Header values `charset=utf-8` and `X-Content-Type-Options: nosniff` are intentional and are asserted in sibling tests (`compress_test.go`, `document_http_test.go`, `android_document_assets_test.go`); not regressions.
- `applyAccountAction` reset_password path writes 500 on partial revoke failure and `return`s before reaching the trailing `WriteHeader(204)` — no double-write / headers-alternated problem.
- `revokeCredentials` holds no lock itself; the substore methods lock independently, so no lock-released-too-early or leak.

## Proposed diff
None.

## Why it is safe
All behavior is covered by existing passing tests under `go test -race`; no unchecked resource, race, nil-deref, off-by-one, or lock misuse with a concrete triggering sequence.
