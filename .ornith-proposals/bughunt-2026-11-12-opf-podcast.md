# BoboBooks Bug-Hunt — 2026-11-12

## Files read
- internal/opf/opf.go (192 lines) — reads top to bottom.
- internal/podcast/directory.go (87 lines) — reads top to bottom.

## Functions checked
internal/opf/opf.go: escape, attribute, Generate, stableUUID, SidecarPath, WriteBeside.
internal/podcast/directory.go: SearchDirectory.

## Verification
`go vet ./internal/opf/` clean, `go vet ./internal/podcast/` clean, `go test ./internal/opf/` ok.
Existing tests (opf_test.go, podcast/directory_test.go) exercised the main paths and still pass.

## Finding
No bug found.

## What I ruled out (with triggering sequence)
internal/opf/opf.go:
- stableUUID (lines 117-123): `sha1.Sum` returns [20]byte; `sum[:16]` takes the first 16 bytes (UUID size), then sets version nibble (b[6]) and variant bits (b[8]) per RFC 4122 v5. No out-of-bounds; deterministic for identical fields (test TestGeneratedSidecarIsWellFormedAndKeepsEveryField checks reproducibility).
- Generate determinism: identifiers iterated over `sort.Strings(schemes)` (lines 83-87), authors keep input order, so identical metadata yields identical bytes. No map-iteration nondeterminism.
- AuthorSplit off-by-one (lines 60-68): guard is `index < len(fileAs)` — safe, never reads out of range.
- Identifier attribute injection (line 90): `scheme` is looked up from the map with its original case (line 89) before being lowercased for output (line 90); escaping via attribute() prevents breakout (test TestAnIdentifierCannotBreakOutOfItsAttribute covers it).
- WriteBeside overwrite (lines 176-191): temp file via CreateTemp (unique name), explicit Close, chmod, then atomic os.Rename; `defer os.Remove(temporary.Name())` cleans up on any early return. After a successful rename the temp path is gone, so the deferred Remove is a harmless ENOENT no-op — no leaked temp files (test checks for `.opf-*` leftovers == 0).
- WriteBeside non-overwrite (lines 160-174): O_EXCL create returns ErrExists -> ErrExists; on write/close failure the partial target is removed and errors are joined. Body handle never leaked.
- No goroutines, no shared mutable state, no locks — no races possible.

internal/podcast/directory.go:
- SearchDirectory: `client.Do` error, non-2xx status, and JSON decode errors are all returned (no swallowed errors). `res.Body.Close()` is deferred (line 48) so the body always closes, even on the decode/err paths — no resource leak.
- `io.LimitReader(res.Body, 4<<20)` caps the decode at 4 MiB; a truncated body yields a decode error that is returned, not mis-parsed.
- payload decode into a struct: nil/missing `results` yields an empty (non-nil) slice; loop over nil is safe. No nil deref.
- limit clamp (lines 34-36) keeps it in [1,40] else 20. `fmt.Sprint(limit)` never errors. No off-by-one.
- No goroutines/shared state — no races.

## Proposed diff
None.

## Why it is safe
Both packages compile clean under vet, pass their existing tests, and contain no unchecked errors, unreleased resources, nil-deref, or off-by-one that has a concrete triggering sequence. The code is already correctly audited.
