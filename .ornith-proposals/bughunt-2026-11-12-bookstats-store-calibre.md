# Bug Hunt — 2026-11-12

## Files read
- /mnt/data/DEV/opds/internal/bookstats/store.go (107 lines, read top to bottom)
- /mnt/data/DEV/opds/internal/catalog/calibre.go (104 lines, read top to bottom)
- Supporting: bookstats/count.go (Stats type + Count/countEPUB), bookstats/store_test.go + count_test.go (existing tests), callers in internal/web/*.go and internal/catalog/catalog.go.

## Functions checked
bookstats: `Open`, `Get`, `Put`, `Save`, plus `Count`/`countEPUB` in count.go (context).
catalog: `readCalibrePublication`, `(*CalibreStore).Cover`, `calibreFormatRank`.

## Finding: No bug found

Checks performed on each function, and what I ruled out:

**bookstats/store.go**
- `Get`/`Put`/`Save` all take `s.mu` before touching `s.data`. No unlocked reads.
- `Get` reads `s.data.Books[library][book]`: if `Books[library]` is missing this is a read of a nil map, which returns a zero `entry` with `ok=false` in Go (no panic), so the `!ok` branch is taken safely. Verified.
- `Save` does an atomic disk write (json.Marshal → MkdirAll → CreateTemp → Write → Close → Rename) entirely under `s.mu`. The existing test `TestSaveHoldsTheLockForTheWholeWriteNotJustTheMarshal` pins a hook firing mid-write and asserts a concurrent Put+Save cannot complete first — i.e. the lock provably covers the whole write, not just the marshal. Confirmed in source: `defer s.mu.Unlock()` at line 83 keeps the lock held across MkdirAll/CreateTemp/Write/Close/Rename. No lost-update window.
- `defer os.Remove(temporary.Name())` in Save: after a successful rename the temp path is gone, so this Remove harmlessly returns "no such file" (ignored); the real data is at `s.path`. No leak, no double-free. If Write/Close fails the defer still cleans the temp file. FD is closed on every error path.
- No nil-deref, no unchecked error that would corrupt state (Save returns the error up to callers).

**catalog/calibre.go**
- `readCalibrePublication`: the `defer sidecar.Close()` is registered only *after* `os.Open` succeeds (err-check + return at lines 36–38 precede line 39), so a failed Open never nil-closes. XML is bounded by `LimitReader(maximumCalibreSidecarBytes)`. The pdf/mobi/azw3 fallback builds a Book then still requires `metadata.opf`; that's the intended fallback path, not a leak.
- `Cover`: uses `os.Lstat` (never follows the symlink), rejects symlinks (`ModeSymlink`), non-regular files, and oversize before opening; data is read through `LimitReader(file, maxRemoteCoverBytes+1)` and then `len(data) > maxRemoteCoverBytes` rejects the one-polyfill byte. Correct boundary (a cover exactly at maxRemoteCoverBytes is accepted). No leak — `defer file.Close()`; FD only opened after the Lstat checks pass.
- `calibreFormatRank`: pure switch, returns 100 for unknown; no off-by-one.

## Why it is safe
Both packages compile, `go vet ./internal/bookstats/ ./internal/catalog/` clean, and `go test` passes (including the explicit lock-coverage race test for the store). No concrete triggering sequence for a race, leak, unchecked error, nil-deref, or off-by-one could be named; suspicious spots (nil-map read in Get, deferred Remove-after-reename, LimitReader + len double-check in Cover, defer-ordering in readCalibrePublication) were each confirmed benign against the source and existing tests.
