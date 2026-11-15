# BoboBooks overnight bug-hunt — 2026-11-12

## Files read
- `internal/web/hardcover_retry.go` (full, 84 lines)
- `internal/web/hardcover_sync.go` (full, 275 lines)
- Supporting: `internal/web/hardcover_progress.go`, `internal/web/hardcover_ignored.go`, `internal/web/hardcover_links.go`, `internal/web/hardcover_retry_test.go` (read where relevant).

## go vet / go test
- `go vet ./internal/web/` — clean.
- `go test ./internal/web/ -run 'Hardcover|Retry|Progress'` — ok, 7.308s.

## Functions checked
`hardcover_retry.go`: `retryKey`, `worthRetrying`, `failed`, `settled`, `due`, `newHardcoverRetries`.
`hardcover_sync.go`: `startHardcoverSync`, the `Observe` callback, the worker goroutine, `maintenance` goroutine, `sendToHardcover`, `hardcoverAccount`, `hardcoverLink`, `hardcoverBookInfo`; plus `progressDue`, `hardcoverTimings`, `onShelfBefore`.

## Finding
No bug found.

## What I ruled out (with triggering sequence where relevant)
- **Concurrency / locks.** The retry map is guarded by `hardcoverRetries.mu` (`failed`/`settled`/`due` all lock) and the sync maps (`announced`/`sent`/`latest`) by `mu` in `startHardcoverSync`; every access is under the lock and locks are released with `defer` or explicit `Unlock` before any blocking call. No lock released too early. `hardcoverTimingIs` is read under `RLock` and only tests write it under the full `Lock` — no race.
- **Retry timing correctness.** Traced a persistently-failing `Finished` job through the real delays `[1m,5m,15m,1h,3h]`: `failed()` advances `attempts` 0→5 and `due()` hands the job out once per delay, resetting `due` to `now+maxDelay` so it is not double-handed. After the 6th failure `attempts >= len(delays)` deletes it (gives up). Matches `TestARetryComesAroundLaterEachTimeAndThenStops`. No double-send and no unbounded retry.
- **`delays[len(delays)-1]` in `due()`** would only panic if `retryDelays` were empty; `hardcoverTimingIs` always carries a 5-element slice and tests set 3 — empty is unreachable, so no panic path.
- **Progress throttle ordering.** First page turn is always due (`seen==false`), updates `sent`, and enqueues the progress via a `defer` that runs after the "started" status job is enqueued synchronously — so a book lands on the shelf before its page count. Subsequent turns are throttled by `progressEvery`+0.01 fraction; off-throttle positions are held in `latest` and flushed by the maintenance tick. `sent`/`latest` updates are under `mu`, so a position is never double-sent. Matches `TestTheLastPagesOfASessionReachHardcoverOnceTheThrottleAllows`.
- **Resource leaks.** Every `context.WithTimeout` has a paired `defer cancel()` (`sendToHardcover`, `sendProgressToHardcover`). The job channel is bounded (cap 64) with a non-blocking `select`/`default` drop, so a Hardcover outage cannot grow it without bound. The single worker goroutine reads `range jobs`; the maintenance goroutine uses `time.Tick` intentionally for a process-lifetime loop (pre-existing pattern, not a new leak).
- **`latest` growth.** One entry per account/library/book; deleted on due-send, on maintenance flush, and on `Finished`. Bounded by active books, not unbounded.
- **Add-to-shelf gate.** `onShelfBefore(zero,false)==false` → `allowAdd==true` for a brand-new book; `get` returns `(zero,false)` when absent, so the match lookup does not mis-gate.
- **Dropped jobs.** A failed "started" status is retried via the next page turn (`announced` cleared); `retries.failed` is a no-op for plain `Reading` status by design (`worthRetrying` false). A NoMatch settles the job without retry. A dropped held-back position is lost by design (documented "beats growing without bound"), same bound as the rest.
