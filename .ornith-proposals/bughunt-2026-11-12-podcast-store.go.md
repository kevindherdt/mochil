# Bug Hunt — internal/podcast/store.go

- Date: 2026-11-12
- Scope: read-only investigation. No source edits.

## Files read
- internal/podcast/store.go (whole file, 385 lines)
- Context read (not part of this run's target set): internal/podcast/{rss,download,outbound,directory,duration}.go, store_test.go

## Functions checked
RefreshStale, Open, Version, Feeds, Feed, Episodes, EpisodesSnapshot, Episode, Subscribe, Refresh, Remove, SetPolicy, cloneFeed, fetch, saveLocked

## go vet / go test
`go vet ./internal/podcast/` — clean (no output). `go test ./internal/podcast/` — ok (cached, previously passing).

## Finding
No bug found.

## What I ruled out
- **RefreshStale refresh gate**: `s.refreshing` is set under `s.mu` and reset via `defer func(){ s.mu.Lock(); s.refreshing=false; s.mu.Unlock() }()`. Network work (`s.Refresh`) runs with the lock released, so no deadlock; concurrent `Remove(id)` on a queued id is handled by `Refresh`'s re-find (`index < 0` returns `os.ErrNotExist`).
- **Lock scope in Fetch**: `s.Fetch(ctx, current)` is called before `s.mu.Lock()`; only the mutation (re-find → replace → save → version++) happens under lock. Verified callers of Refresh don't hold the lock.
- **Episodes / EpisodesSnapshot**: copy each `Episode` (value struct, no shared slices/ptrs) under `RLock`, then `sort.Slice` outside the lock — safe, deterministic, no shared-state race.
- **Subscribe double-check**: `RLock` existence check, unlock, network fetch, then `Lock` + re-existence check before append — correct for the "second subscribe finished first" race.
- **saveLocked**: atomic temp-write → `Sync()` → `Close()` → `os.Rename` pattern; `defer os.Remove(name)` cleans up on failure and is a harmless no-op (returns ignored) after a successful rename. No leaked temp files.
- **fetch**: `defer response.Body.Close()` covers every early-return path (304, non-2xx, read error) — no body leak.

## Proposed diff if any
None.

## Why it is safe
No mutation path lacks lock protection, no resource is left unclosed, and no slice/pointer escape creates a data race. All behaviors are covered by the existing passing test suite.
