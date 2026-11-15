# Bughunt 2026-11-12 — internal/web

## Files read
- internal/web/audio_cursor.go
- internal/web/audio_delivery_http.go

## Functions checked
- audioCursor struct + audioViewKey (audio_cursor.go)
- encodeAudioCursor / decodeAudioCursor (audio_cursor.go)
- audioHLSHTTP (audio_delivery_http.go)
- audioArtworkHTTP (audio_delivery_http.go)
- streamAudio (audio_delivery_http.go)
- Supporting semantics verified against: internal/audio/store.go Store.Open, internal/audio/artwork.go ArtworkStore.CoverVariant + OpenSidecar, internal/audio/hls.go HLSStore.Start/EnsureSegment/Open, internal/transcode/engine.go Start/Ensure/start/run, internal/artwork/generator.go Generator.Image.

## Finding
No bug found.

## What I ruled out
The apparent suspect is resource leaks on the opened *os.File handles. I traced each one through the call chain and confirmed every path closes its handle:

1. audioHLSHTTP index.m3u8 branch (`library.Audio.Open` → Start): `HLSStore.Start` closes the file when the engine is nil (closeAudioFile), otherwise delegates to engine.Start → engine.start → engine.run, which holds `defer file.Close()` when the background transcode goroutine finishes. `Playlist(opened)` only reads item.Duration, never the file.
2. audioHLSHTTP segment branch (`library.Audio.Open` → EnsureSegment): `HLSStore.EnsureSegment` closes the input file on every early-return (invalid segment, invalid key, segment already ready, active-job coalesce) and via engine.Ensure → engine.run's defer on the transcode path.
3. audioHLSHTTP media branch: `m.audioHLS.Open` returns a fresh handle closed by `defer file.Close()`.
4. audioArtworkHTTP sidecar branch: `OpenSidecar`'s `sidecar` is passed to CoverVariant → generator.Image, which holds `defer file.Close()`. The statErr path explicitly closes before returning.
5. audioArtworkHTTP source/sibling branches: `source` and each `siblingSource` are passed to CoverVariant → generator.Image (`defer file.Close()`), so they are closed each iteration regardless of success/failure/continue/break.
6. streamAudio: `file` closed via `defer file.Close()`.

Also ruled out: unchecked errors (json.Marshal in encodeAudioCursor cannot error for the struct's supported field types; strconv.Atoi error ignored only yields segment 0 which EnsureSegment still validates); nil derefs on error paths (all guarded); off-by-ones; lock ordering (handlers take no locks directly).

## Triggering sequence (the one I checked and could NOT reproduce as a bug)
Concurrent index.m3u8 + segment requests for the same item: even though Start returns before the transcode goroutine completes and the FD stays open until that goroutine runs `defer file.Close()`, the handle is still closed exactly once when the goroutine exits — this is the intended lifecycle (the FD is fed to ffmpeg via ExtraFiles), not a leak.

## Proposed diff
None.

## Why it is safe
All open paths pair with a guaranteed close; go vet passes and go test reports ok (cached). No change warranted.
