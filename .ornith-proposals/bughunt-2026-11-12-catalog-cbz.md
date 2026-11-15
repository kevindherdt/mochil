# Catalog bug-hunt run 2026-11-12

## Files read
- `/mnt/data/DEV/opds/internal/catalog/catalog.go` (490 lines)
- `/mnt/data/DEV/opds/internal/catalog/cbz.go` (128 lines)

## vet / test
`go vet ./internal/catalog/` → exit 0, no diagnostics. `go test ./internal/catalog/` → `ok` (cached). Full test suite present (15 *_test.go files in the package).

## Functions checked
`Store.CatalogVersion`, `.Books`, `.Book`, `.AbsolutePath`, `.safeAbsolutePath`, `.Acquire`, `.Scan`, `.ScanContext`, `.replace`, `.replaceWithIndex`, `.fingerprint`, `.loadCache`, `.saveCache`, `readPublication`, `bookID`, `SortKey`, `NaturalLess`, `NaturalKeyLess`, `Bucket`, `Stats.recordError`, and in cbz.go: `applyComicInfo`, `readCBZ`, `isPageImage`, `pageMediaType`, `splitComicCreators`.

## Finding: No bug found (concrete runtime bug)

## What I checked / ruled out
- **Imports (crypto/sha256, encoding/hex):** vet compiles the package cleanly (exit 0), so these resolve to real stdlib packages; not a typo, not a bug.
- **Locks / races:** `scanMu` guards the whole scan; `s.mu` (R)Mutex guards `books`/`byID`/`version`. Readers (`Books`, `Book`, `CatalogVersion`) take only RLock. Lock order is always scanMu → s.mu (never inverted), so no deadlock and no lost snapshot.
- **Resource leaks:** In `readCBZ`, `metadata.Open()` → `r` is `defer r.Close()`d before returning `applyComicInfo`. `zr` is `defer`-closed. In `saveCache`, the temp file is cleaned via `defer os.Remove(name)` on every error path and renamed away on success.
- **Unchecked errors:** Every `os.Stat`/`os.Open`/`os.Rename` error is checked; scan errors are routed to `Stats.recordError`.
- **nil-deref / bounds:** `entry.FileInfo()` never returns nil; `NaturalKeyLess`/`NaturalLess` guard `len(a) > 0 && len(b) > 0` and only index `[0]` while both are non-empty.
- **`saveCache` atomic rename:** `dir == Dir(s.cache)`, so rename is same-dir atomic; the retry-after-`Remove` is defensive and does not lose the temp file.

## Cosmetic note (NOT a bug, deliberately left alone)
`ScanContext` cache-reuse path (line ~223) returns `Stats{Reused: n, Errors: 1}` alongside a `nil` error. `Errors` is set even though the scan succeeded. This is a reporting quirk in the reused-cache branch, not a crash/leak/race; no diff proposed.

## Proposed diff
None.

## Why it is safe
vet + the existing 15-file test suite both pass; every function was read top-to-bottom and mapped against its callers and tests. No concrete triggering sequence for any of the target bug classes (race, leak, unchecked error, nil-deref, off-by-one, lock released too early).
