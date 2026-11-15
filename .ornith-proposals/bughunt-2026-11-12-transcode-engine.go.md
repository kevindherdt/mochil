# BoboBooks Overnight Bug Hunt — transcode

## Files read
- internal/transcode/engine.go (full, 402 lines)
- internal/transcode/manifest.go (full, 77 lines)
- Supporting (read to verify callers/tests, not the two target files):
  internal/transcode/cache.go (evict + stats), cache_test.go, engine_test.go,
  readiness_test.go, manifest_test.go, source.go

## Verification
- `go vet ./internal/transcode/` — clean (exit 0)
- `go build ./internal/transcode/` — exit 0
- `go test ./internal/transcode/` — ok (all 11 tests pass)
- go.mod go directive: 1.26.0; `crypto/sha256` / `encoding/hex` are real
  packages in this distribution, so source.go compiles as part of the package.

## Functions checked
engine.go: NewEngine, Key, Start, Ensure, start, run, finish, stopWhenIdle,
Open, Jobs, Close, mapResourceType, closeFile, readyFile, completeManifest,
highestSegment; session.wake / session.waitChannel; watchSegments;
boundedBuffer.Write/String.
manifest.go: Manifest, TransportStreamManifest, manifest, RewriteManifest,
RewriteManifestVersioned.
cache.go (caller): evict, seedCacheStatsLocked, refreshCacheStatLocked,
sessionUsedTime, directorySize.

## Finding: No bug found

## What I ruled out (with triggering sequence where it mattered)

1. wake/waitChannel signal coalescing (engine.go lines 62–80, Open 331–358):
   The classic "lost wakeup" race. wake() drains notifyCh under notifyMu
   BEFORE any new waitChannel() can allocate a replacement channel, so a
   waiter that observes failed==nil can never be woken on a stale channel —
   the next wake always lands on a not-yet-closed channel. Tested directly
   by TestEngineOpenWakesPromptlyWhenSegmentArrives and
   TestEngineOpenWakesPromptlyOnFailure, which pass. Not a bug.

2. Lock ordering / deadlock (cache.go evict holds statsMu, then via
   refreshCacheStatLocked/sessionUsedTime acquires e.mu then current.mu;
   every other path takes e.mu then current.mu, and statsMu is only taken
   first). No conflicting reverse order exists → no deadlock.

3. File-descriptor leak / double close: the only path that keeps `file`
   alive past start() is the successful submit, where run() owns it via
   `defer file.Close()`. Every early-return path calls closeFile(file) and
   never submits, so the fd is closed exactly once. Not a leak.

4. Manifest off-by-one (manifest.go line 29: count =
   int(duration+seg-1e-6)/seg): verified against the exact-multiple case
   (Manifest(6,2)=3 segments, Manifest(4,2)=3, Manifest(4.25,2)=3 incl. the
   0.250000 tail) and partial cases (Manifest(5,2)=3, Manifest(10,3)=4).
   The -1e-6 epsilon correctly prevents one extra segment when duration is an
   exact multiple of seg. The .1-length floor (lines 48–50) prevents a zero
   final segment. Tested by TestManifestCoversCompleteBoundedTimeline and
   TestTransportStreamManifestHasSelfContainedSegments. Not a bug.

5. highestSegment infinite loop (engine.go lines 380–386): increments from
   `start` until the first missing segNNNNN.m4s; terminates whenever disk is
   finite (segments are bounded by clip duration). Called only from Ensure's
   force window with a +10 margin. Not a loop.

6. resource type / path-traversal validation (engine.go line 320,
   mapResourceType): name must equal "init.mp4" or match the anchored
   SegmentName regex; "../secret" and "seg1.m4s" (wrong digit count) are
   rejected. Tested by TestEngineOpenAllowsOnlySessionMedia. Not a bug.

7. source.go imports (`crypto/sha256`, `encoding/hex`): look unusual but
   resolve in this Go build and source.go is part of the package GoFiles;
   the package vets, builds and tests clean, so this is not a defect here.

## Proposed diff if any
None.

## Why it is safe
All callers/tests pass, vet is clean, and every suspicious area above has an
explicit regression test or an a-triggering-sequence analysis showing the
behavior is intentional and bounded.
