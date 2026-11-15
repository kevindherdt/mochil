# BoboBooks Overnight Bug-hunt — 2026-11-12

## Area scanned
`internal/artwork` — EPUB/CBZ cover extraction (`archive.go`) and the bounded FFmpeg
image generator (`generator.go`).

## Files read
- `archive.go` (1880 B) — `FromArchive`, `FromArchiveReader`
- `generator.go` (3103 B) — `Generator`, `NewGenerator`, `Image`, `Close`, `evict`
- `archive_test.go`, `generator_test.go`, `archive_reader_test.go` (existing tests)

## Finding
No bug found.

## What I checked
- **`archive.go`** — `FromArchiveReader`: image candidates filtered by extension,
  named-cover entries promoted to front (line 35-39). The oversized-entry guard
  (`UncompressedSize64 > maximumArchiveCoverBytes`, line 49) runs BEFORE the
  `make(...)` allocation on line 52, so a malicious 20MB+ declared size can never
  trigger an out-of-bounds preallocation. The reader is `io.LimitReader(..., max+1)`
  and the `buffer.Len() > max` rejection on line 54 closes the off-by-one (exactly
  `max` bytes is accepted; `max+1` is rejected). All `err` paths return `nil, "", false`.
  Tested by `TestFromArchivePrefersNamedCover` and `TestFromArchiveRejectsInvalidOrImagelessData`.
- **`generator.go`** — `Image` nil-checks input (line 41), defers `file.Close()`
  (line 44), guards against returning an empty/corrupt target via `info.Size() > 0`
  (lines 46 & 51). Failed extraction removes the `.tmp` before returning (lines 63, 71).
  The pool key is the stable content `key`, so same-content requests coalesce to a
  single extractor run (verified empirically by `TestGeneratorCoalescesMatchingImageRequests`:
  the stub extractor runs exactly once for two concurrent same-key callers). `evict`
  skips the just-written `keep` path (line 115-117) and removes oldest-first, bounded
  by `maxBytes` (line 107).
- **`jobs.Pool.Do(ctx, key, run)`** — signature confirms key-based coalescing; the
  `internal/jobs` pool tests already cover ownership/release and coalescing.
- `go test ./internal/artwork/` → `ok` (cached).

No real triggering sequence for a race, leak, nil-deref, unchecked error, or
off-by-one was found.

## Proposed diff
None.

## Why it is safe
No change is proposed; the package is clean and already covered by tests. Reporting
absence of a bug, not inventing a finding.
