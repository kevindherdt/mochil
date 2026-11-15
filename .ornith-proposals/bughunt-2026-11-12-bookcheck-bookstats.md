# Bug-hunt run 2026-11-12

## Files read
- `/mnt/data/DEV/opds/internal/bookcheck/store.go` (108 lines)
- `/mnt/data/DEV/opds/internal/bookstats/count.go` (192 lines)

## Functions checked
bookcheck: `Open`, `Get`, `Put`, `Save` (+ package-level `entry`, `fileData`, `Store` types).
bookstats: `Count`, `seekReaderAt.ReadAt`, `countEPUB`, `pagesFor`, `unescapeHref`, `decode`, `countWords`.

## Tooling
- `go vet ./internal/bookcheck/` -> clean.
- `go test ./internal/bookcheck/` -> ok.
- `go vet ./internal/bookstats/` -> clean.
- `go test ./internal/bookstats/` -> ok.
- Verified `zip.NewReader` signature is `NewReader(r io.ReaderAt, size int64)`: `seekReaderAt` only implements `ReadAt`, which is exactly `io.ReaderAt`, so it is a correct (not mismatched) argument.

## Finding: No bug found.

## What I ruled out (with triggering sequence, if any)
- **Race / lock too early (store.go):** `Get`, `Put`, `Save` all take `s.mu` for the whole critical section. `Save` marshals, writes the temp file, and renames while still holding the lock; the `saveTestHook` runs mid-lock by design (its doc comment says it exists to prove the lock covers the entire write). No unlocking/re-acquiring path exists, so there is no window where a stale `s.data` escapes the lock.
- **Resource leak (store.go Save):** `defer os.Remove(temporary.Name())` runs on every return path. On the success path the temp file has been renamed onto `s.path`, so `os.Remove` on the (now-absent) name is a no-op error that is ignored — the data lives at `s.path`, nothing leaks. On any failure path (write/close/mkdir/rename) the temp is removed. MkdirAll/CreateTemp/Write/Close/Rename errors are all returned.
- **nil-deref / off-by-one (store.go Get):** `s.data.Books[library]` returns a nil map for a missing library; indexing `nil[book]` yields the zero `entry` with `ok=false`, guarded by `!ok`. No panic.
- **Resource leak (count.go decode/countWords):** `defer reader.Close()` after `entry.Open()` in both helpers; the XML decoder is over `io.LimitReader`, so malformed/huge input is contained (16 MB container/opf, 64 MB chapter) and decoded error is propagated.
- **nil-deref (count.go countEPUB):** `files["META-INF/container.xml"]` and `files[name]` can be nil; `decode` guards `entry == nil` and `countEPUB` does `if entry == nil { continue }`. `container.Rootfiles[0]` is only indexed after a `len(...) == 0` guard.
- **Lock too early / concurrency (count.go ReadAt):** the mutex in `seekReaderAt` covers `Seek`+`ReadFull`; `countEPUB` opens and fully reads each chapter sequentially (no parallel `ReadAt`), so the lock is defensive, not a correctness bug.
- **Word-count correctness (count.go countWords):** the `skip` depth counter increments on `<head|script|style>` start and decrements (guarded by `if skip > 0`) on the matching end, so nested markup stays balanced and CharData is only counted at depth 0. `pagesFor` does correct ceiling division with a `words <= 0 -> 0` guard.

## Proposed diff
None — code is clean and both packages' tests pass.

## Why it is safe
Every path that touches shared or OS state is under a lock or closed via `defer`, all error returns are propagated, nil-map/nil-file lookups are guarded, and arithmetic bounds (ceil page count, `IndexAny` guard) are correct. Existing tests pass and `go vet` is clean, so no behavioral change is warranted.
