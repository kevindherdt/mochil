# BoboBooks bug-hunt — 2026-11-12 ingest (naming.go + plan.go)

## Files read
- `/mnt/data/DEV/opds/internal/ingest/naming.go` (93 lines) — full
- `/mnt/data/DEV/opds/internal/ingest/plan.go` (150 lines) — full
- Context read (not reviewed): `inference.go` (Proposal/Kind/Confidence/Evidence/`InferPath`), `naming_test.go`, `plan_test.go`, and the `TargetFor` delegation target `suggestedTarget` in `discovery.go`.

## Functions checked
- `naming.go`: `ValidNamingPreset`, `pathPart`, `p paddedVolume`, `TargetFor`.
- `plan.go`: `PreviewPublications`, `BuildPublicationPreview`, `Page`, `publicationChanges` (+ its `add` closure), `allUnknown`, `evidenceSource`.
- `discovery.go`: `suggestedTarget` (delegation branch of `TargetFor`).

## Verification done
- `go vet ./internal/ingest/` → clean (no output).
- `go test ./internal/ingest/` → `ok opdshelf/internal/ingest`.
- Existing tests (`naming_test.go`, `plan_test.go`) cover the kavita/calibre/default branches, no-title guard, path-safety, pagination bounds/next, and the fill-only semantics.

## Finding
No bug found.

## Checks performed (and what was ruled out)
1. **Concurrency / race**: All reviewed functions are pure (no shared mutable state, no goroutines, no locks). No possible race.
2. **Nil-deref**: `proposal.Title` is read only after the `Kind == Publication` preset gates (calibre/kavita) — non-publication/empty-default paths route through `suggestedTarget` and never touch `proposal.Title` before the guard. `proposal.SeriesIndex` (a `*float64`) is dereenced only inside `case proposal.SeriesIndex != nil`. Nil-map read `proposal.Identifiers[key]` is safe in Go (returns `""`).
3. **Off-by-one**: `Page` clamps `end := offset+limit` against `len(set.Items)`, returns `set.Items[offset:end]`, and sets `Next` only when `end < len(set.Items)`. Matches the pagination tests (final-page `Next==0`, bounded at `MaximumPreviewItems==100`).
4. **Resource leak**: No files/DB handles/globals opened in these functions.
5. **Unchecked error**: `strconv.FormatFloat` / `strconv.Atoi` are infallible for the float/int paths here; no error returns dropped.
6. **Fill-only integrity** (`publicationChanges`): the `add` closure guards on `TrimSpace(current) != "" || TrimSpace(proposed) == ""` → returns, so it only proposes when current is empty and proposed is non-empty. `series_index` only fires when `current.SeriesIndex == nil && proposal.SeriesIndex != nil`; `identifier` only when `current.Identifier` is empty. Existing non-empty metadata is never proposed for replacement (matches `TestPreviewPublicationsIsFillOnlyAndPaginated`).
7. **`p paddedVolume`**: `math.Floor` + `%02d` gives correct zero-padded volume; the `> 1e-9` fraction gate correctly skips integer volumes (`1.0`→`01`, `3`→`03`, `1.5`→`01.5`). Negative input is unreachable because `InferPath` only sets `SeriesIndex` to a `> 0` value.
8. **Path safety** (`TargetFor` → `pathPart` / `suggestedTarget.component`): unsafe separators and `< 32` are replaced, leading/trailing ` .-` trimmed; `TestNamingNeverEscapesTheLibraryRoot` confirms `..`/`../../etc` never escape the root.

## Proposed diff
None.

## Why it is safe
Both files are pure, fully type-checked (`go vet` clean), and covered by passing tests (`go test`). Every suspected edge (nil pointers, pagination bounds, fill-only guard, volume padding, path sanitization) was verified against the source and the existing test suite. No concrete triggering sequence for a failure exists. Status: **clean**.
