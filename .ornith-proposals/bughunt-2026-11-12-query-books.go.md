# Bug Hunt — internal/query/books.go

- Date: 2026-11-12
- Scope: read-only investigation. No source edits.

## Files read
- internal/query/books.go (whole file, 284 lines)
- Context read (not part of this run's target set): internal/query/{service,projections,books_order}.go, service_test.go, filesystem_integration_test.go

## Functions checked
Books, bookHasAuthor, seriesLess, BookNavigation, libraryIndex.recentPage, libraryIndex.position

## go vet / go test
`go vet ./internal/query/` — clean (no output). `go test ./internal/query/` — ok 0.006s.

## Finding
No bug found.

## What I ruled out
- **Fast single-library, query==""/bucket=="" branch**: anchor via `library.position()` clamped with `min(max(start,0), len)`; `end := min(start+limit, len)`; slice `indexed[start:end]` guarded by `anchorFound`. No out-of-range, correct `HasMore`.
- **Fast single-library, query/bucket non-empty branch**: manual count loop computes `total` (incl. the anchor book) and `start = total+1` at anchor; subsequent items collected while `total >= start && len(items) < limit`. Traced through a full sequence — semantics match the non-fast path.
- **Main multi-library path**: `items` built across all selected libraries, sorted, then anchor search resets `offset` and slices `items[offset:end]` with `end` clamped to `total`; `offset` clamped to `total` so the slice is always in-range.
- **series_volume & deep-sort comparators**: fully-tied by `Book.ID` (unique), so deterministic even without stability; `sort.Slice`/`SliceStable` never panic on them. The `else if request.Series != nil || len(selected) > 1` branch intentionally mixes series-order within a library and title-order across libraries — a deliberate design choice, not a crash/leak/race/off-by-one.
- **recentPage**: `start := min(start, len(i.recent))`, `end := min(start+limit, len(i.recent))`, `if !anchorFound { end = start }`; `i.books[index]` uses indices from `i.recent` which only ever holds valid positions into `books`. No index-out-of-range.
- **BookNavigation**: first-occurrence index per bucket captured via `counts[bucket]==0` guard (counts only ever increase), output ordered by `"#ABC…"` — correct and in-range.

## Proposed diff if any
None.

## Why it is safe
Every slice is bounds-clamped before indexing, anchors and totals are consistent with the non-fast path, all shared state is guarded by `libraryIndex.mu` (RLock in the read paths), and the test suite passes. No concrete triggering sequence exists for a race, leak, nil-deref, or off-by-one.
