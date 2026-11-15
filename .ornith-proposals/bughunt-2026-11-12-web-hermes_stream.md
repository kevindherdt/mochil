# BoboBooks Overnight Bug-hunt — 2026-11-12

## Files read
- `internal/web/hermes_stream.go` (full, 130 lines)
- `internal/web/import_executors.go` (full, 90 lines)

## go vet / go test
- `go vet ./internal/web/` — clean.
- `go test ./internal/web/` — `ok opdshelf/internal/web` (ran with `-count=1`, fresh).

## Functions checked
hermes_stream.go: `newHermesStreamWriter`, `begin`, `write`, `waiting`, `fail`, `waitForHermes`, `pumpHermes`.
import_executors.go: `importable`, `(*multiServer).executorFor`, `(*multiServer).importDestinations`, `(*multiServer).executorOfTransaction`, `(*multiServer).executorFromRequest`.

## Finding
No bug found.

## What I ruled out (with triggering sequence)
1. **`hermesStreamWriter` data race on `open`/`gone`/`started`** — suspected, but the stream is touched only by the HTTP handler goroutine. Verified in `internal/web/hermes_http.go`: the upstream `Do(request)` goroutine only writes to the buffered `done` channel and never touches the stream; `waitForHermes` and the later `begin()`/`pumpHermes` both run synchronously on the handler goroutine. No concurrent access, so the unsynchronized field access is not a race.
2. **`pumpHermes` goroutine leak / dropped chunk on unbuffered `chunks` channel** — suspected. Ruled out: `chunks` is unbuffered, so each send completes only after the handler goroutine receives it. `finished` is closed (defer) only *after* the reader's last `chunks <-` send completes. Therefore whenever the handler sees `finished`, every chunk was delivered; the handler returning on `<-finished` can never leave the reader blocked on a send. No leak, no drop.
3. **`begin()` double `WriteHeader` panic** — `begin()` guards with `if s.open { return }`. In path B (`hermes_http.go` ~468-495) the quick-timer `waiting()` may open the stream, but the later explicit `begin()` at line 494 is a guarded no-op. Single header commit guaranteed.
4. **`defer m.ingestMu.Unlock()` deadlock / re-lock** — `executorFor` holds `ingestMu` across `managedIngest.ForTarget`. Ruled out: callers (`importDestinations`, `executorOfTransaction`, `executorFromRequest`) never hold `ingestMu` when they call `executorFor`, and `ForTarget` (ingest package) locks only its own `e.mu`, never `m.ingestMu`. sync.Mutex is non-reentrant, but there is no re-entry.
5. **`ForTarget` reading `e.journal.path`/`e.sourceRoot`/`e.maxFileBytes` without lock** — real concern but it lives in `internal/ingest/executor.go:ForTarget`, outside the two files under review.

## Proposed diff
None.

## Why it is safe
All suspected sequences were either impossible by construction (guarded single header write, unbuffered-channel delivery guarantee) or out of scope for these two files. Both files build, vet clean, and the package tests pass.
