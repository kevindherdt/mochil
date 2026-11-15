# BoboBooks Bug-Hunt — 2026-11-12 — internal/video

## Files read
- `internal/video/quality.go` (full, 99 lines)
- `internal/video/sidecar.go` (full, 116 lines)

## go vet / go test
- `go vet ./internal/video/` — clean (no output).
- `go test ./internal/video/` — `ok opds/internal/video (cached)`; existing `quality_test.go` and `sidecar_test.go` pass.
- Read supporting defs for context: `pathWithin` in `internal/video/acquisition.go`, `seasonFolder` regex in `internal/video/episode.go`, `OpenSidecar*` callers in `internal/web/*` and `internal/audio`.

## Functions checked
`quality.go`: `InspectQuality`, `(r *QualityReport) add`, `(r *QualityReport) sort`, `normalizedVideoValue`.
`sidecar.go`: `OpenSidecar`, `OpenSidecarFor`, `sidecarCandidates` (+ the `add` closure).

## Finding
No bug found.

## What I ruled out (with triggering sequence analysis)
**sidecar.go — resource leak:** In `OpenSidecarFor`, every path that calls `os.Open` either returns the file (caller-owned) or falls to `file.Close()`. Concretely: if `file.Stat()` errors, `statErr == nil` is false so the return guard fails and we hit `file.Close()`; if the size/regular-file check fails we also hit `file.Close()`; if `EvalSymlinks` or `pathWithin` fails we `continue` before ever opening. No opened handle is left dangling. No leak.

**sidecar.go — path traversal / symlink escape:** `EvalSymlinks` resolves the candidate file and `pathWithin(resolvedRoot, resolved)` rejects anything outside the resolved root; `pathWithin` returns false for `..`, `../x`, or absolute rels (verified its body in `acquisition.go`). Symlink escaping the catalog is blocked. Not a bug.

**sidecar.go — index bounds:** `parts[len(parts)-2]` (season scope) is only reached after the guard `len(parts) < 2` returns early, so the second-to-last segment is always in range. No off-by-one.

**quality.go — leak / unchecked error:** pure report builder, no file handles, no goroutines, no locks. `add()` increments `Counts[code]` unconditionally (so the count is authoritative) but only appends to `Issues` while `previous < qualitySampleLimit(50)` — this is the intended top-N sampling, and it is what the tests assert (`Counts[...]` counts all, `Issues` capped). Not an off-by-one error.

**quality.go — nil calls:** `hasItemMetadata == nil || !hasItemMetadata(item)` short-circuits correctly; `hasShowMetadata` guarded the same way in the caller. No nil-deref.

**quality.go — determinism:** map iteration over `shows`/`episodes` is unordered, but `report.sort()` re-orders by `(Code, normalizedVideoValue(Title))`, giving stable output regardless of iteration order. The `duplicate_episode` row uses `duplicates[0]` which is fixed by insertion order. Not nondeterministic in practice.

## Proposed diff
None.

## Why safe
No change needed. The only subtle areas (file-handle lifecycle, symlink escape guard, the top-N sampling semantics, map-order determinism) were traced to concrete triggering sequences and each resolves correctly under the existing tests and callers.
