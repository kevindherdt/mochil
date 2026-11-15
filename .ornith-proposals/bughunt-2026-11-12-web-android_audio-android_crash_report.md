# BoboBooks overnight bug-hunt — 2026-11-12 / internal/web

## Files read
- internal/web/android_audio.go
- internal/web/android_crash_report.go
- internal/web/android_audio_test.go
- internal/web/android_crash_report_test.go

## Functions checked
- (multiServer) androidAudioGroups, androidAudioGroupTracks, androidArtistAlbums
- buildAudioGroups
- sortAudioGroupItems
- audioGroupItems
- androidArtistAlbumGroups
- androidAudioGroupIdentity
- audioGroupID
- audioGroupItemID
- androidAudioGroupingAllowed
- boundedAndroidAudioPage
- (multiServer) androidCrashReport
- validAndroidCrashReport

## Build / tests
- `go vet ./internal/web/` — passes (clean output).
- `go test -count=1 ./internal/web/` — compiles fresh and passes (19.9s), so `crypto/sha256` and `encoding/hex` resolve in this toolchain.
- Existing android_audio_test.go / android_crash_report_test.go pass.

## Finding
No bug found.

## What I ruled out (with triggering sequence where relevant)
- Pagination off-by-one (androidAudioGroups): `boundedAndroidAudioPage` clamps offset to [0, total] and limit to [1,120] (default 60). Caller does `end := min(len(out), offset+limit)` and returns `out[offset:end]`, so the slice is always in-bounds. Triggering an out-of-range offset (`?offset=999&limit=999` with total=12) yields offset=12, limit=60, end=12 → `out[12:12]`, no panic (already covered by TestAndroidAudioPageBoundsInvalidInput).
- Comparator panic (sortAudioGroupItems): the less-function is a consistent total order — nonzero SeriesIndex sorts before the zero (unseriesed) sentinel by numeric SeriesIndex, then by Disc, then Track, then NaturalLess(title). less(i,j) and less(j,i) are never both true, so `sort.SliceStable` cannot panic.
- Album edition identity (audioGroupItemID / audioGroupID): folder is derived from path.Dir(item.Path) with disc/CD subfolders collapsed; identity is lowercased and hash-capped to 32 hex chars. Multi-artist tracks in one album folder collapse to one key; differently-folded albums get distinct keys. Verified against TestAudioGroupIDIsNormalizedAndAlbumFoldersDefineEditions.
- Grouping leak (androidAudioGroupingAllowed): music → {albums,artists}, audiobooks → {series,authors}; no cross-kind grouping. Covered by TestAndroidAudioGroupIdentitySupportsAudiobooks.
- Crash-report DoS / injection (validAndroidCrashReport): body capped at 64KB via decodeJSONRequest; exception/class/method/file ≤240 chars via an anchored, unnested regex (no catastrophic backtracking); 1–80 frames; version/device/android length caps; Line ∈ [-1, 10_000_000]; forward/back slashes rejected in File. No leak/unchecked error: the handler only logs via slog and writes 204.

## Proposed diff if any
None.

## Why it is safe
All behavior is bounded, all slices are in-bounds, the sort comparator is a valid total order, grouping is cross-kind-isolated, and the crash path performs no resource allocation that could leak. Nothing to change.
