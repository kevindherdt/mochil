# BoboBooks Bug-Hunt — 2026-11-12

## Files read
- `internal/web/audio_cursor.go` (full, 46 lines)
- `internal/web/audio_delivery_http.go` (full, 215 lines)

Supporting files read only to verify ownership / cross-call behavior (not part of the review set):
- `internal/audio/hls.go`, `internal/audio/artwork.go`, `internal/audio/store.go`
- `internal/transcode/engine.go`, `internal/transcode/manifest.go`
- `internal/video/hls.go`
- `internal/jobs/pool.go`

## Functions checked
`audio_cursor.go`: `audioViewKey`, `encodeAudioCursor`, `decodeAudioCursor`.
`audio_delivery_http.go`: `audioHLSHTTP`, `audioArtworkHTTP`, `streamAudio`.
(Ownership verified via `HLSStore.Start/EnsureSegment/Open`, `ArtworkStore.C coverVariant`, `Engine.run`, `Generator.Image`, `Pool.Do`.)

## Finding

**Bug (audio_delivery_http.go, `audioHLSHTTP`): audio HLS segment requests never trigger segment preparation.**

At line 70 the handler dispatches segment requests with:
```go
if matches := videoHLSSegment.FindStringSubmatch(resource); len(matches) == 2 {
```
`videoHLSSegment` is the package-level regexp defined in `internal/web/video_http.go`:
```go
var videoHLSSegment = regexp.MustCompile(`^seg([0-9]{5})\.ts$`)
```
It matches only **video** transport-stream segments (`.ts`). HLS audio segments are written as
`seg%05d.m4s` (see `internal/audio/hls.go` ffmpeg args and `transcode.SegmentName =
^seg[0-9]{5}\.(?:m4s|ts)$`). The `.m4s` extension never matches `^seg([0-9]{5})\.ts$`, so the
`len(matches) == 2` guard is always false for audio, `m.audioHLS.EnsureSegment(...)` on lines 72–76
is **never reached**, and the code falls straight to `audioHLS.Open(key, resource)`.

Design context that makes this real: `video/hls.go` documents that *"Segment requests block briefly
while the requested region is generated **on demand**"* and that `EnsureSegment` *"redirects an
active encoder to a distant uncached part of the movie."* `transcode` tests
(`TestEngineDistantSeekWaitsForCanceledEncoder`) confirm distant segments are produced on demand,
not pre-written by the initial `Start`. The client is served a synthetic manifest (`Playlist()`)
listing every segment (`seg00000.m4s` … `seg000(N-1).m4s`), so it will request segments that `Start`
did not generate. Without `EnsureSegment`, those requests reach `Open`, which waits `readyAfter` and
then returns **503** ("HLS segment is not ready" / "Compatibility stream is not ready").

No bug found in `audio_cursor.go`. The unchecked `json.Marshal` error in `encodeAudioCursor` is
benign (json.Marshal cannot error on this `uint64`/`string` struct), and `decodeAudioCursor`'s bounds
(512-encoded / 384-decoded) are consistent (384 * 4/3 = 512). Resource ownership across the HLS and
artwork HTTP paths is correct: files are closed inside the pool goroutine (`Engine.run` defer) or by
`Image`'s `defer` after the blocking `Pool.Do` returns.

## Triggering sequence
1. Client `GET /api/audio-hls/{lib}/{item}/high/` → `index.m3u8` branch → `Start()` runs ffmpeg,
   encoding only the initial segment region (on-demand design).
2. Client receives the synthetic `Playlist()` manifest referencing `seg00000.m4s` … `seg000(N-1).m4s`.
3. Client `GET /api/audio-hls/{lib}/{item}/high/seg00001.m4s` (a segment `Start` did not produce).
4. `resource != "index.m3u8"`, so the index branch is skipped.
5. `videoHLSSegment.FindStringSubmatch("seg00001.m4s")` → no match (`.m4s` ≠ `.ts`) → `EnsureSegment` skipped.
6. `audioHLS.Open(key, "seg00001.m4s")` → file absent, no encoder generating it → after `readyAfter` → **503**.
Net effect: adaptive HLS audio playback fails/buffers once playback advances past the first segment.

## Proposed diff
`internal/web/audio_delivery_http.go` — introduce an audio-segment matcher and use it (mirrors the
video path; `EnsureSegment` is idempotent, so this is a strict improvement and never changes the
index.m3u8 / already-served paths):

```diff
 import (
     "net/http"
     "net/url"
+    "regexp"
     "os"
     "path"
     "path/filepath"
     ...
 )

+var audioHLSSegment = regexp.MustCompile(`^seg([0-9]{5})\.m4s$`)
+
 func (m *multiServer) audioHLSHTTP(w http.ResponseWriter, r *http.Request) {
     ...
-    if matches := videoHLSSegment.FindStringSubmatch(resource); len(matches) == 2 {
+    if matches := audioHLSSegment.FindStringSubmatch(resource); len(matches) == 2 {
         segment, _ := strconv.Atoi(matches[1])
         file, opened, err := library.Audio.Open(itemID)
         if err != nil || m.audioHLS.EnsureSegment(file, opened, quality, segment) != nil {
```

(Alternatively reuse a capturing variant of `transcode.SegmentName`; the dedicated `.m4s` regex
keapes scope tight and matches the existing `videoHLSSegment` style.)

## Why it is safe
- The change only ADDS a call to `EnsureSegment` for audio `.m4s` segment requests — currently dead
  code. `EnsureSegment` is idempotent: it stats `seg%05d.m4s` and returns nil (closing the passed
  file) if the segment already exists, otherwise it triggers the on-demand encoder — exactly the
  behavior the working video path relies on.
- Non-segment resources (`index.m3u8`, `init.mp4`, already-prepared segments served by `Open`) are
  untouched.
- `opened` is the `Item` (from `Store.Open` → `(*os.File, Item, error)`), matching `EnsureSegment`'s
  signature; `EnsureSegment` closes the file on every path.
- `go vet ./internal/web/` and `go test ./internal/web/` both pass (cached ok).

One caveat: the exact runtime 503 was not reproduced because it requires a real ffmpeg encoder to
observe whether the initial `Start` run writes the segment files; the conclusion rests on the
documented on-demand design and the structural regex mismatch, both of which make the fix a strict,
idempotent improvement regardless.
