# Bubo overnight bug-hunt (2026-11-12)

## Files read
- internal/web/audio_group_order.go
- internal/web/audio_http.go

## Functions checked
audio_group_order.go:
- sortAudioGroups, audioGroupSorter{Len,Swap,Less}

audio_http.go:
- audioView / audioNavigationView (types)
- (*multiServer) apiAudioNavigation
- writeAudioNavigation
- (*multiServer) audioView
- audioArtworkURL
- (*multiServer) podcastView
- matchesPlayedFilter
- (*multiServer) apiAudio
- (*multiServer) apiAudioAnalysis

## Finding
No bug found.

## What I ruled out (with triggering sequence where relevant)

### sortAudioGroups / audioGroupSorter.Less (audio_group_order.go)
The doc comment flags map iteration order as the concern for equal-named groups.
`Less` compares `SortKey(name)` first, then breaks ties with `groups[i].ID < groups[j].ID`.
IDs come from `audioGroupItemID` (a deterministic sha256 of libraryID+type+name+subtitle),
so equal-named editions sort identically on every request. The comparator is a valid
strict-weak/total order (Less(i,i) is false; for i!=j with equal keys the ID tiebreak never
both-direction-true). `sort.Sort` (unstable) is fine here precisely because the order is total.
Verified equivalent to the naive `previousAudioGroupSort` by the existing test
`TestAudioGroupSortPreparedKeysPreserveOrder` (30 seeds, DeepEqual). No ordering nondeterminism.

### apiAudio pagination (audio_http.go)
- `offset` from cursor: `position = index of cursor.ItemID; offset = position + 1`; if not found -> 409.
  So offset in [1, total]. Cursor branch and else branch (`offset > total -> offset = total`) both keep
  offset in [0, total].
- `end := min(total, offset+limit)` with limit >= 120 => end in [offset, total]. Slice `filtered[offset:end]`
  never out of range.
- `filtered[end-1].ID` in the X-Next-Cursor header is guarded by `end > offset`, so end-1 >= offset >= 0.
- Cursor version checks: `cursor.AudioVersion/`PodcastVersion` equality plus
  `cursor.ProgressVersion != 0 && cursor.ProgressVersion != progressVersion` (precedence: && binds tighter,
  so the progress check only applies when the cursor carried a non-zero progress version — consistent with
  how the response encodes `cursorProgressVersion` only when `playedFilter != ""`). No version mismatch path leaks stale data.

### apiAudioNavigation dedup
`if label == "" || mode != "tracks" && seen[key] { continue }` — empty titles dropped always; for
mode != "tracks" duplicate (case-folded) titles dropped; for "tracks" duplicates kept. Intentional
first-letter index semantics; no drop of the only visible row.

### matchesPlayedFilter
`played := progress != nil && progress.Finished`. "continue" requires `!Finished && Position > 0`,
"played"/"unplayed" use `played`, default (no filter) returns true. No nil deref; safe when progress
is nil.

## Proposed diff
None.

## Why it is safe
Both files compile (`go vet ./internal/web/` clean), package tests pass (`go test ./internal/web/` ok),
and the ordering logic is covered by `TestAudioGroupSortPreparedKeysPreserveOrder`. No unchecked error,
resource leak, nil-deref, off-by-one, or lock issue with a real triggering sequence was found.
