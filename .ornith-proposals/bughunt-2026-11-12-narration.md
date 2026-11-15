# Bough hunt 2026-11-12

## Files read
- internal/narration/clone.go (all 158 lines)
- internal/narration/engine.go (all 410 lines)
- Also read supporting internal files to confirm intended behavior: wav.go, engine_test.go, voices_test.go.
- `go vet ./internal/narration/`: clean. `go test ./internal/narration/`: ok.

## Functions checked
clone.go: Voices.Clone, Engine.ffmpegPath, writeLimited, ffmpeg, inspectWAV.
engine.go: Config fields, Audio, reply, process, Engine, New, Available, Loaded, Speak, SpeakStream, Warm, Encode, call, callStream, startLocked, armIdleLocked, stopLocked, Close, kill, readLine, tailBuffer.

## Finding
No bug found.

## What I ruled out (each with a real triggering sequence or a "cannot trigger")
- inspectWAV panic / slice bounds (clone.go 140-157): guarded by the `data < 0 || data+8 > len(raw)` check on line 141 before any `raw[data+8:]` slice or the `binary.LittleEndian.Uint32(raw[data+4:])` read. The 16-bit sample loop uses samples = len(pcm)/2, so the last index is len(pcm)-2 — no partial last byte, no out-of-range Uint16. A malformed/empty chunk returns ErrBadSample / "empty recording", never a panic.
- writeLimited overflow (clone.go 108-122): LimitReader(source, limit+1) caps storage at limit+1; written>limit only when the input actually exceeded the cap, so it is a genuine size violation, not an over-report.
- Lock release / deadlock in Clone (clone.go 88-98): the lock is taken late and only around the final rename+writeVoice; deferred Unlock always fires. The deferred os.RemoveAll(work) on the success path hits the already-removed old path and is a harmless no-op (final dir is intentionally kept).
- Engine idle-timer race: e.idle.Stop() is called at the start of callStream and re-armed via defer; the AfterFunc locks mu (never held across a blocking call) so it cannot deadlock or fire mid-request.
- Worker-leap / zombie: tests TestAbandonedStreamingWorkerIsReaped and TestACrashedWorkerIsRestarted exercise kill()'s sync.Once close plus cmd.Wait(); both pass, confirming no leak/double-close.
- reply cross-matching: callStream filters by e.nextID (monotonically increasing under lock) and startLocked never installs e.proc until it sees Ready, so late/abandoned replies cannot be matched to a live request.
- base64 import (engine.go 12): `encoding/base64` resolves and the package builds/tests clean in this environment (assume-build per task), so not a concern.

## Proposed diff
None.

## Why it is safe
The code already holds a real request mutex, uses deferred cleanup on every error path, bounds all external input (recording size, WAV length, reply line length), and the full concurrency suite passes. No change warranted.
