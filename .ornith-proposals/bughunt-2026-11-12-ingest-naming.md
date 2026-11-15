# BooboBooks Overnight Bug-Hunt

- **Date:** 2026-11-12
- **Package:** internal/ingest
- **Status:** clean

## Files read
- `/mnt/data/DEV/opds/internal/ingest/naming.go` (93 lines, read in full)
- `/mnt/data/DEV/opds/internal/ingest/plan.go` (150 lines, read in full)

Verification: `go vet ./internal/ingest/` clean; `go test ./internal/ingest/` ok (cached). No locks or goroutines in either file, so no data race. No files/connections opened, so no resource leak.

## Functions checked
`naming.go`: `ValidNamingPreset`, `pathPart`, `p paddedVolume`, `TargetFor` (plus the `suggestedTarget`/`sideStory` paths it calls).
`plan.go`: `PreviewPublications`, `BuildPublicationPreview`, `PublicationPreview.Page`, `publicationChanges`, `allUnknown`, `evidenceSource`.

## Finding
No bug found.

## What I ruled out (each with a triggering sequence / caller check)
- **`p paddedVolume` off-by-one / bad fraction:** `whole := math.Floor(index)`; text is `%02d` of int(whole); fraction appended only when `index - whole > 1e-9`. Integer index (3.0) → "03", decimal (1.5) → "01.5" — both match `naming_test.go`. No branch drops a real volume.
- **`TargetFor` nil-deref on `SeriesIndex`:** `*proposal.SeriesIndex` is only reached under `case proposal.SeriesIndex != nil` (NamingKavita). `proposal.Authors[0]` is guarded by `len(proposal.Authors) > 0`. No unguarded pointer deref.
- **`TargetFor` path escape:** every segment goes through `pathPart`, which strips `/ \ : * ? " < > |`, control chars, collapses whitespace, and trims leading/trailing ` .-`. `TestNamingNeverEscapesTheLibraryRoot` covers `".."`, `"../.."`, `"../../etc"`, and unsafe chars — all pass.
- **`TargetFor` unnamed book:** `if pathPart(title) == "" { return "", false }`. Caller `discovery.go:167` ignores the bool (`target, _ :=`) and stores `""` for review, exactly as intended.
- **`publicationChanges` fill-only semantics:** the `add` closure skips when `currentValue != "" || proposed == ""`, i.e. it only proposes a change when the current field is empty and a proposal exists. `allUnknown(...)` maps unknown/empty authors to `""` so they *are* proposed for filling (not silently dropped). `TestPreviewPublicationsIsFillOnlyAndPaginated` confirms existing non-empty metadata is never proposed for replacement.
- **`Identifiers` nil-map read:** `proposal.Identifiers[key]` is a read on a possibly-nil map, which is safe in Go (returns `""`); the loop `break`s on first non-empty value. No panic.
- **`Page` pagination:** `end := offset+limit` clamped to `len(set.Items)`; slice is `set.Items[offset:end]` (exclusive end); `Next` set only when `end < len`. Matches `TestPreviewLimitIsBounded` (140 items, limit 1000 → clamped to 100, Next=100). No off-by-one.
- **`allUnknown`/`evidenceSource`:** boundary guards (`len==0` early return; default `"structured path"`) are correct.

## Proposed diff
None.

## Why it is safe
Both files are pure, lock-free, allocation-of-handles-free functions; every pointer is pre-checked, every path segment is sanitized, pagination arithmetic is exclusive-end and clamped, and the fill-only rule is enforced by a single guard. Existing tests cover the tricky cases (path escape, unnamed book, pagination bounds, fill-only). No triggering sequence exists that produces a race, leak, unchecked error, nil-deref, or off-by-one.
