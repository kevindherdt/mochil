# Bug hunt: internal/video (2026-11-12)

## Files read
- `internal/video/metadata.go` (170 lines)
- `internal/video/preview.go` (71 lines)

## Functions checked
metadata.go: `OpenMetadataStore`, `metadataKey`, `showMetadataKey`, `Get`, `GetShow`, `Set`, `SetShow`, `Delete`, `DeleteShow`, `delete`, `set`, `saveLocked`.
preview.go: `NewPreviewStore`, `previewPosition`, `previewKey`, `Frame`, `Close`.

## Toolchain
`go vet ./internal/video/` clean; `go test ./internal/video/` = ok (cached). Both imports `crypto/sha256` and `encoding/hex` are real stdlib packages (build succeeds), not typos. `Item.Duration` is `float64`.

## Finding: No bug found.

## What was ruled out
1. **Possible leak in `preview.Frame` on the `generator.Image` error path.** `Frame` does not close `file` after a non-nil error. Ruled out: `artwork.Generator.Image` ends with `defer file.Close()`, so the input file is always closed inside `Image` on success, cache-hit, pool error, and rename-error paths. The nil-guard branch in `Frame` also closes `file` before returning `ErrUnavailable`. No leak.
2. **`previewPosition` off-by-one.** `maximum := int(item.Duration)` truncates the float. Ruled out: the existing test `TestPreviewPositionClampsAndQuantizes` pins the exact clamp/quantize behavior (95.5 -> max 95 -> 90) and passes; the truncation is intended.
3. **`MetadataStore` locking.** Read paths use `RLock`, write paths (`set`/`delete`) use `Lock`; `defer ...Unlock()` on every path. On `saveLocked` failure both `set` and `delete` restore the previous map entry under the lock before returning, so disk-write failure cannot corrupt in-memory state. Correct.
4. **Nil deref in `Frame`.** Guard `file == nil || s == nil || s.generator == nil` short-cuits left-to-right, so `s.generator` is never derefenced when `s == nil`. Safe.
5. **`saveLocked` temp/rename.** Temp file is created in the same directory as the target (atomic `os.Rename`) and removed via `defer os.Remove(name)` on every exit. Permissions 0o600. No leak or TOCTOU.

## Proposed diff
None.

## Why it is safe
Both files are already heavily audited; every suspected defect checks out against the live callers and the pinned unit tests. Reporting clean rather than a doubtful finding.
