# BoboBooks bug-hunt (2026-11-12)

## Files read
- internal/statefile/json.go (full, 64 lines)
- internal/transcode/cache.go (full, 147 lines)
- Context (structs + caller of the reviewed funcs): internal/transcode/engine.go

## Functions checked
- internal/statefile/json.go: MaximumCatalogueBytes, boundedWriter.Write, EncodeJSON, DecodeJSON
- internal/transcode/cache.go: Engine.evict, seedCacheStatsLocked, refreshCacheStatLocked, sessionUsedTime, directorySize
- Context: engine.go — evict is called from run() (internal/transcode/engine.go:280), which is the pool's job function submitted via e.pool.Submit (workers up to 8). Parallel HLS encodes therefore finish concurrently and call evict concurrently.

## go vet / go test
- `go vet ./internal/statefile/ ./internal/transcode/` → clean (exit 0)
- `go test ./internal/statefile/ ./internal/transcode/` → ok (statefile ok; transcode 21.3s; exit 0)
- Note: `go test -race` not run this pass. The defect is a logical double-count under the same lock, not a memory data race, so -race would not flag it.

## Finding
REAL BUG — concurrency-accounting drift in transcode.

`Engine.evict` relies on the invariant `statsTotal == sum(statsEntries[].size)`, and `statsTotal` is the *only* gate deciding whether eviction runs at all (`if e.statsTotal <= e.maxBytes { e.statsMu.Unlock(); return }`). Two concurrent `evict()` calls can each pick up the same stale candidate entry and both run its accounting, while the map entry is removed only once:

Triggering sequence:
1. Cache is over maxBytes with at least one stale session C ready for eviction.
2. Two HLS encodes finish near-simultaneously; run(A) and run(B) each call evict with a *different* keepKey (A.key, B.key).
3. Both build their candidate snapshot from e.statsEntries under statsMu, then release statsMu *before* the delete phase re-locks it — so both snapshots still contain C.
4. Both sort oldest-first and process C first. run(A): os.RemoveAll(C.path) == nil → delete sessions[C], delete statsEntries[C], `statsTotal -= C.size`.
5. run(B): os.RemoveAll(C.path) == nil again (RemoveAll swinks a missing path) → delete sessions[C] (no-op), delete statsEntries[C] (no-op), but the code then unconditionally runs `statsTotal -= C.size` → **double-decrement**.

Result: statsTotal undershoots the true on-disk size by C.size, while statsEntries correctly no longer contains C. The deficit is permanent — `statsReady` is never reset, and no later refresh re-adds C unless its key later becomes a keepKey. Repeated concurrent collisions drive statsTotal below the real total; once `statsTotal <= maxBytes` becomes true spuriously, eviction halts entirely and the persistent transcode cache grows unbounded past maxBytes.

Why tests miss it: cache_test.go and readiness_test.go call evict() sequentially in one goroutine, so each key is processed once per snapshot and the double-decrement can never trigger. readiness_test.go exercises incremental single-session growth but never concurrent accounting.

## Proposed diff
internal/transcode/cache.go — make the global accounting idempotent under statsMu. Change the delete block (lines 67–76) from:

```go
		if os.RemoveAll(c.path) == nil {
			total -= c.size
			e.mu.Lock()
			delete(e.sessions, c.key)
			e.mu.Unlock()
			e.statsMu.Lock()
			delete(e.statsEntries, c.key)
			e.statsTotal -= c.size
			e.statsMu.Unlock()
		}
```

to:

```go
		if os.RemoveAll(c.path) == nil {
			total -= c.size
			e.mu.Lock()
			delete(e.sessions, c.key)
			e.mu.Unlock()
			e.statsMu.Lock()
			if _, existed := e.statsEntries[c.key]; existed {
				delete(e.statsEntries, c.key)
				e.statsTotal -= c.size
			}
			e.statsMu.Unlock()
		}
```

The existence guard ensures the decrement runs only when we own the entry. The local `total -= c.size` is unchanged (candidates are unique within a single evict call, so it never double-counts there). `delete(e.sessions, c.key)` is already a safe no-op.

## Why it is safe
- Smallest possible change: two lines wrapped in an existence check; nothing else moves.
- The check + delete happen under the same statsMu for the whole block, so statsEntries and statsTotal cannot diverge.
- No new locks, goroutines, or lock-ordering. The existing sequential test path is unchanged (still green).
- Behavior identical whenever eviction never runs concurrently; only the cross-goutine accounting is corrected.

Suggested regression test: seed two stale entries, set statsReady, then fire two goroutines calling evict concurrently (distinct keepKey, over maxBytes) and assert `statsTotal == sum(statsEntries sizes)` before and after.
