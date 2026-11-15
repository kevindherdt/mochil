# BuboBooks Overnight Bug Hunt — run 2026-11-12

## Files read
- `/mnt/data/DEV/opds/internal/audio/disc_folder.go` (21 lines) — `IsDiscFolder`
- `/mnt/data/DEV/opds/internal/audio/hls.go` (119 lines) — HLSStore + helpers (ParseHLSQuality, request, Key, Start, EnsureSegment, Playlist, Open, Jobs, Close, closeAudioFile, RewriteHLSPlaylist)

## Functions checked
`IsDiscFolder`; `ParseHLSQuality`; `HLSQuality.bitrate`; `NewHLSStore`; `(*HLSStore).request`; `Key`; `Start`; `EnsureSegment`; `Playlist`; `Open`; `Jobs`; `Close`; `RewriteHLSPlaylist`; `closeAudioFile`.
vet: clean. `go test ./internal/audio/ -count=1`: ok (0.290s).

## Finding
No bug found.

## Verification / what I ruled out
- `IsDiscFolder`: separator replacer strips space/-/_ then lowercases; prefix loop does TrimPrefix + Atoi + `number > 0`, returning false on non-numeric remainder. Matches all 6 test cases in disc_folder_test.go (`disc0`, `disc`, `disc one`, `CD 2 extras` all false). No off-by-one; Atoi guards the suffix.
- `ParseHLSQuality`: valid → (value, true); invalid non-empty → (High, false); empty → (High, true). Consistent with test expectations and the video package's identical switch.
- `request`: re-parses quality only to normalize; `quality` is reassigned to the valid value before `.bitrate()` is used twice (Variant and the closure) — no stale-rate bug.
- Nil-deref guards: `Key/Start/EnsureSegment/Open/Jobs/Close` all early-return on `s == nil || s.engine == nil`; `Start`/`EnsureSegment` close the passed `*os.File` before returning the "unavailable" error, and `closeAudioFile` guards a nil file. Verified the transcode.Engine method signatures (Key/Start/Ensure/Open/Jobs/Close/NewEngine/Manifest) match every call site.
- No shared mutable state in HLSStore beyond the immutable engine pointer → no race introduced here (engine/pool locking lives in transcode, covered elsewhere).
- Callers (cmd/opdshelf/live.go, internal/web/audio_delivery_http.go) match the 2-arg `RewriteHLSPlaylist`/`Playlist` signatures.

## Proposed diff
None.

## Why it is safe
All logic is exercised by existing passing tests; error paths are guarded; signatures line up with the transcode package and every caller. Nothing to change.
