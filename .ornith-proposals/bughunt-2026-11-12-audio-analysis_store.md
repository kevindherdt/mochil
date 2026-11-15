# BoboBooks overnight bug-hunt — 2026-11-12

## Files read
- `/mnt/data/DEV/opds/internal/audio/analysis_store.go` (whole file, 51 lines)
- `/mnt/data/DEV/opds/internal/audio/artwork.go` (whole file, 129 lines)

Supporting context read to judge intent: `store.go` (Store type, `Items/Snapshot/publish/save/load/Scan`), `item.go` (Item struct + `Identify`/`cloneItem*`), `analysis.go` (Analysis type, FFAnalyzer), and tests `analysis_test.go`, `artwork_siblings_test.go`, `artwork_test.go`.

`go vet ./internal/audio/` clean; `go test ./internal/audio/` (incl. `-run ApplyAnalysis|ArtworkSiblings -count=1`) green; `go build ./internal/audio/` succeeds. NOTE: this repo builds on a custom toolchain where `crypto/sha256` and `encoding/hex` ARE real stdlib packages — those imports in artwork.go are valid, not corruption.

## Functions checked
- `Store.ApplyAnalysis` (analysis_store.go)
- `Store.MissingAnalysis` (analysis_store.go)
- `ArtworkStore.Cover` / `CoverVariant` (artwork.go)
- `ArtworkStore.Close` (artwork.go)
- `Store.OpenSidecar` (artwork.go)
- `Store.ArtworkSiblings` (artwork.go)
- `pathWithin` helper (artwork.go)
- Cross-cutting: `Store.Items/Snapshot/publish/save` (store.go) for lock semantics.

## Finding: No bug found

Ruled-out details with the triggering sequences I considered and rejected:

1. `ApplyAnalysis` — holds `scanMu` for the whole check/persist; `scanMu` is also taken exclusively by `Scan`, so analysis application can never race a filesystem scan. It clones via `Items()` (RLock, released before mutation) then `save()`→`publish()` under `mu`; publish is a single atomic cache swap. On `save` failure it returns `(0, err)` without publishing — intended (no stale write, no leak). Stale-revision rejection is covered by `TestApplyAnalysisPreservesEmbeddedValuesAndRejectsStaleResults`. No bug.

2. `MissingAnalysis` — simple RLock-guarded predicate `(ReplayTrack==0 || PeakTrack==0) && AnalysisRevision != Revision`. No mutation, no leak. No bug.

3. `CoverVariant` — variant/width/height/quality selection is complete; `sum[:16]` is a valid slice of `[32]byte`; the `/proc/self/fd/3` ExtraFiles pattern mirrors `FFAnalyzer`/`probeContained`. No unchecked error, no leak. No bug.

4. `OpenSidecar` — symlink-resolves both root and candidate (`EvalSymlinks`), guards traversal with `pathWithin(resolvedRoot, resolved)`, enforces regular-file + `<= 32<<20` size cap, and every opened file that doesn't satisfy the criteria is closed via `file.Close()` at the end of the inner loop body (success path returns the fd). The `for pathWithin(root, directory)` walk moves strictly upward via `filepath.Dir` and breaks when `directory == root`, so it terminates. This is consistent with the hardened `Store.Open` in store.go. No leak / no traversal escape. No bug.

5. `ArtworkSiblings` — single `RLock` snapshot across the whole scan, so concurrent `publish` (exclusive `Lock`) cannot tear it; `cloneItems` detaches returned slices from the backing store. The `limit > len(s.items)` cap never drops real siblings because `remaining = min(limit,total) - len(withArtwork)` still upper-bounds the count of unknown siblings in the album. Matches the `previousArtworkSiblings` reference exactly for all limits in `TestArtworkSiblingsRemainBoundedOrderedAndDetached` ({-1,0,1,4,30,200}); snapshot-consistency enforced by `TestArtworkSiblingsUseOneSnapshotDuringScanPublication`. No bug.

6. `pathWithin` — `filepath.Rel`-based containment returning true only when `err==nil`, `relative != ".."`, not absolute, and not `../`-prefixed. `filepath.Rel` never yields a bare `"../"` (a direct parent is `".."`, handled by the explicit check), so there is no off-by-one escape. No bug.

## Proposed diff
None.

## Why it is safe
All functions are lock-ordered correctly, free of leaks/unchecked errors/nil-deref/off-by-one, and covered by passing tests. Both files are already heavily audited; reporting no bug rather than a doubtful one.
