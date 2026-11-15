# BoboBooks overnight bug-hunt (2026-11-12)

## Files read
- internal/web/cover_cache.go (all 301 lines, top to bottom)
- internal/web/diagnostics.go (all 171 lines, top to bottom)

## Functions checked
cover_cache.go: newCoverCache, path, legacyPath, read, write, invalidate, writeLocked, optimize, thumbnail, optimizeTo, maintain, evictLocked.
diagnostics.go: statusWriter.WriteHeader/Write/Flush/Unwrap, Observe, streamingPath, record, snapshot, apiDiagnostics, Recover.

## Verification
- `go vet ./internal/web/` -> exit 0 (package compiles).
- `go test ./internal/web/ -run 'Cover|Thumbnail|Maintain|Diagnostic'` -> ok, 0.400s.

## Finding: No bug found.

## What I ruled out (concrete-sequence check)
- Lock-not-held-during-optimize: read()/write()/maintain() all run the CPU-bound optimizeTo() outside c.mu (verified by existing tests TestCoverCacheReadDoesNotHoldLockDuringOptimize and ...MaintainDoesNotHoldLockDuringOptimize, both green). Shared state (size/sizeReady) is only touched under c.mu. No race.
- Resource leaks: optimizeTo uses bytes.NewReader only; no open FDs; no goroutines leaked.
- nil-deref: c.logger deref guarded by `c.logger != nil` in maintain() (line 261); optimizeHook/evictHook guarded with `!= nil` before call.
- writeLocked atomic replace via .tmp + Rename; errors checked.
- off-by-one: evictLocked stops when total <= maximumBytes; diagnostics caps (errors/slow) use `> kept` before slicing — correct.
- maintain() re-stats the source under the lock (!os.SameFile / size / ModTime) before migrating, and refuses to touch an uninspectable (symlink/non-regular) destination — covered by TestCoverCacheMaintainLeavesSourceWhenDestinationStatFails (green).
- thumbnail() overwrites the variant-specific path (cacheID + "-w<width>"), which is only ever written once because read() serves a cache hit before thumbnail is reached; so the `size += len(small)` accounting has no prior size to subtract in practice. Not a triggered bug.
- diagnostics record()/snapshot() both lock d.mu; snapshot copies slow/errors slices before returning so later mutations can't corrupt the view. No race.

## Proposed diff
None.

## Why it is safe
All suspected areas are either guarded by the documented locking discipline or exercised by existing passing tests. Reported clean rather than a doubtful finding.
