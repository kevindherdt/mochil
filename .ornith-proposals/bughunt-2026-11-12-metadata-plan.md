# Bug Hunt — 2026-11-12 — internal/metadata

## Files read
- /mnt/data/DEV/opds/internal/metadata/plan.go (68 lines)
- /mnt/data/DEV/opds/internal/metadata/transaction.go (15 lines)

`go vet ./internal/metadata/...` → clean. `go test ./internal/metadata/...` → ok (re-run not cached, passing).

## Functions checked
- plan.go: `FieldForIssue`, `BuildChangeSet`
- transaction.go: `TransactionError.Error()`, `TransactionError.Unwrap()`, `TransactionNeedsAttention`
- Callers inspected: `internal/web/metadata_http.go` (BuildChangeSet x3, TransactionNeedsAttention x2)

## Finding: No bug found.

Ruled out:
- **BuildChangeSet (plan.go)**: deterministic (groups then `sort.Slice` by book ID, stable); nil-check on `backend` returns error; `!found || field == ""` rejects unsupported/missing publications before use; conflict detection compares `prior != item.DecisionValue` before assignment (tested by `TestBuildChangeSetRejectsConflictingAndUnsupportedDecisions`); empty result returns error; no goroutines/locks/file handles → no leak, no race.
- **transaction.go**: the only theoretical concern is `Error()` calling `e.Err.Error()` if `Err` were nil. All 6 construction sites pass a non-nil error (`fmt.Errorf`, `errors.New`, `errors.Join`), so there is no reachable triggering sequence. `TransactionNeedsAttention` uses `errors.As` against the wrapper type and is covered by `TestTransactionNeedsAttentionRecognizesWrappedFailure`; `Unwrap() returning e.Err` is the standard errors unwrapping hook and does not affect classification.

## Proposed diff
None.

## Why it is safe
Code is clean and fully exercised by existing tests; no speculative change warranted.
