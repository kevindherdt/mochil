# BoboBooks overnight bug-hunt — 2026-11-12

## Files read
- `internal/query/books_order.go` (full, 59 lines)
- `internal/query/projections.go` (full, 393 lines)
- Context read: `internal/query/service.go` (snapshot/lock semantics, indexedBook, positions maps)
- Context read: `internal/query/books_order_test.go`, `service_test.go`

## Functions checked
- `sortBooksByName` (books_order.go)
- `Series`, `paginateSeries`, `sortSeriesResults` (projections.go)
- `Authors`, `paginateAuthors`, `sortAuthorResults`
- `libraryIndex.seriesSnapshot`, `.seriesPage`, `.authorSnapshot`, `.authorPage`
- `buildSeriesIndex`, `buildAuthorIndex`, `indexedSeriesLess`
- `libraryIndex.snapshot` (service.go, lock semantics)

## Verification
- `go vet ./internal/query/` — clean
- `go test ./internal/query/` — ok (cached)
- Existing tests cover: the author/series comparator (`cbead`/`cbeda`), pagination + `AfterID` anchors, standalone/series representative selection, and paginated Series/Authors over 50k books.

## Finding
No bug found.

### Ruled out
- **Lock / deadlock**: `snapshot()` takes the write lock only on a stale rebuild and releases it before returning; the read-lock fast path takes and releases RLock internally. The page functions call `_ = i.snapshot()` (intentional lazy materialization of `i.series`/`i.seriesPositions`/etc.) and then take RLock — no held write lock to re-acquire, so no deadlock and no torn read.
- **Representative-selection typos** (four similar snippets): the `&&`/`||` precedence in each line (projections.go:91, :100, :319, :326, :365) resolves to a deterministic "smallest (sortKey, book.ID)" pick. Line 91 even parenthesizes the tiebreak; the others rely on `&&` binding tighter than `||`, which is correct.
- **Off-by-one**: anchor pages use `index+1` and clamp `start/end` to `[0, total]`; slice `out[offset:end]` is always in-bounds.
- **Nil-deref / unchecked error / resource leak**: no error-returning calls in these files; `indexedSeriesLess` guards all `SeriesIndex` nil cases consistently with `books.go`.

## Proposed diff
None.

## Why it is safe
Behavior is exercised by passing tests, `go vet` is clean, and every suspected spot is either correct-by-convention or covered. Reporting clean is the honest outcome for this run.
