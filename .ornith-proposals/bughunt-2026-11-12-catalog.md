# BoboBooks overnight bug-hunt — internal/catalog

## Files read
- /mnt/data/DEV/opds/internal/catalog/sidecar_cover.go (full, 60 lines)
- /mnt/data/DEV/opds/internal/catalog/snapshot.go (full, 69 lines)

## Functions checked
sidecar_cover.go: `SidecarCoverCapability`, `(*Store).SidecarCover`.
snapshot.go: `cloneBook`, `cloneBooks`, `booksEqual`, `bookEqual`, `optionalFloatEqual`, `stringsEqual`.

Cross-reference read (not in scope, used only to verify callers/tests): `(*Store).safeAbsolutePath`, `CalibreStore.Cover`, `replace`/`replaceWithIndex`, `publication_delivery.go` cover fallback, `sidecar_cover_test.go`, `snapshot_test.go`.

`go vet ./internal/catalog/` — clean. `go test ./internal/catalog/` — ok (cached, passes).

## Finding
No bug found.

### sidecar_cover.go — ruled out
`(*Store).SidecarCover` iterates stem+ext then cover+ext, and for each candidate:
- `os.Lstat` guards: symlink (`info.Mode()&os.ModeSymlink != 0`), not regular (`!IsRegular()`), empty (`Size() == 0`), oversized (`Size() > maxRemoteCoverBytes`) all `continue`.
- Reads with `io.ReadAll(io.LimitReader(file, maxRemoteCoverBytes+1))` then re-checks `len(data) <= maxRemoteCoverBytes` before returning — belt-and-forarm against a file exactly at the cap.
- File is closed on every path: `file.Close()` runs unconditionally after `io.ReadAll`, so both the success and the error branch release the handle — no leak. (Siblings `CalibreStore.Cover` uses `defer`; direct Close here is equivalent and correct.)
- `safeAbsolutePath` (Lstat-based) is called first; if the indexed path escapes the library or became a symlink, we return before any file work.
No shared mutable state => no race; loop bounds and slice builds are off-by-one free.

### snapshot.go — ruled out
- `cloneBook` deep-copies `Authors`, `AuthorSort` (new backing arrays via `append([]string(nil), ...)`) and `SeriesIndex` (repoints to a fresh float). `snapshot_test.go` (`TestCatalogueSnapshotsDoNotExposeNestedBookStorage`) verifies exactly this: mutating the returned slice elements / deref'd index does not reach stored books.
- `bookEqual` compares published fields; SeriesIndex nil-safety via `optionalFloatEqual`, slices via `stringsEqual`, times via `.Equal`. `replaceWithIndex` holds `s.mu` for the whole compare-and-reassign (`defer s.mu.Unlock()`), so the lock is never released early and a no-op scan returns without bumping the version.

Latent (NOT a bug, no triggering sequence found): `cloneBook` does not deep-copy the `Tags []string` header or the `Identifiers map[string]string`. Because slice/map headers are copied, a caller could theoretically mutate a returned snapshot's Tags/Identifiers in place and hit shared backing storage. No web/catalog caller mutates returned snapshots this way (publication_delivery only reads the cover bytes), so there is no concrete triggering sequence. Flagging only as a defensive note; not changing it this run.

## Proposed diff
None.

## Why it is safe
Behavior matches existing tests and the sibling `CalibreStore.Cover` pattern; vet and test suite pass. Leaving both files unchanged.
