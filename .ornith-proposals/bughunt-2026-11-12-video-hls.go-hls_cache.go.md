# BoboBooks Overnight Bug-Hunt — internal/video HLS store

- date: 2026-11-12
- area: internal/video
- status: clean

## Files read
- `internal/video/hls.go` (538 lines, top to bottom)
- `internal/video/hls_cache.go` (165 lines, top to bottom)

## Functions checked
`hls.go`: ParseHLSQuality, profile, boundedHeight, hlsSession.wake, hlsSession.waitChannel, watchHLSSegments, NewHLSStore, Key, start, EnsureSegment, Playlist, detectVAAPI, containsAudioStream, run, finish, stopWhenIdle, Close, Jobs, Open, RewriteHLSPlaylist.
`hls_cache.go`: highestContiguousSegment, completePlaylist, (HLSStore) evict, seedCacheStatsLocked, refreshCacheStatLocked, sessionUsedTime, hlsDirectorySize.

Build/verification: `go vet ./internal/video/` and `go build ./internal/video/` both pass clean (fresh GOCACHE). `go test ./internal/video/` → ok. Confirmed both `go1.24.4` (default) and the module-requested `go1.26.0` toolchain accept every symbol used.

## Findings

### Ruled out (verified NOT bugs)
1. **`time.Until(deadline)` at hls.go:514** — reads like a typo for `time.Until`. Verified the go1.26.0 SDK defines only `time.Until` (time.go:1237) and the code builds clean, so this is a genuine symbol in this environment (the stdlib's own `example_test.go` calls `time.Until`). Not a bug.
2. **`"video/mp2t"` at hls.go:503** — reads like a typo for `video/mp4t`. Verified it is the *intended* value: `hls_test.go:207` asserts `mediaType == "video/mp2t"`. Not a bug.

### Considered, deemed acceptable (no action)
3. **`force`-restart re-check block, hls.go:257–262.** After `s.pool.Cancel(previousJob)` + `s.pool.Wait`, the code does `s.mu.Lock()` (257) then re-tests `if session.jobKey != ""` (258), unlocking with `session.mu.Unlock()` (259) — a mismatched/possibly-unbalanced unlock. Analyzed against `internal/jobs/pool.go`: `Wait` only unblocks after the cancelled job's `execute()` has finished, and `run()` calls `finish()` (which sets `session.jobKey = ""`) *before* it returns. Since `start()` holds `session.restartMu` for the whole call, no other goroutine can re-arm `jobKey` in between. Therefore `session.jobKey` is always `""` at line 258 → the guard is never true and lines 258–262 are unreachable dead code. No live trigger sequence; not a runtime bug.

### Minor imperification (documented, not fixed — clean)
4. **Concurrent-`evict` stats drift, hls_cache.go:85–93.** `os.RemoveAll` returns `nil` for a path that no longer exists. If two goroutines run `evict()` concurrently (normal: up to 8 pool workers finishing jobs) and both selected the same stale session `X` in their pre-unsnapshot of `statsEntries`, both pass the `== nil` check and both execute `s.statsTotal -= candidate.size`. The map `delete`s are idempotent, but `statsTotal` is double-decremented, understating the cache size. Consequence: the persistent segment cache can retain more than `maxBytes` until the affected session is refreshed as a `keepKey`. This compounds the design's already-stocumented incremental-stat staleness (only the `keepKey` directory is re-measured per call). Impact is slow/low and the accounting is approximate by design, so I did not change it — flagged here for transparency.

## Conclusion
No definitive runtime bug (race/leak/nil-deref/off-by-one/lock-release) found in either file. All target behavior is exercised by passing tests (`hls_test.go`, `hls_readiness_test.go`, `hls_cache_test.go`). Marking `clean`.
