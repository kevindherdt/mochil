# BoboBooks Overnight Bug-Hunt — 2026-11-12

## Files read
- internal/web/health_http.go
- internal/web/hermes_ask.go

## Functions checked
- health_http.go: bookCount, healthSnapshot, summarizeJobs, apiHealth
- hermes_ask.go: hermesAsk, tryHermesTurn, endHermesTurn, waitHermesTurn
- Dependent callers read to verify behavior: hermes_polish.go (startPolish goroutine + lock pairing), library_editor_isbn_ask.go, library_editor_match_ask.go
- internal/health/service.go (JobQueue fields), internal/jobs/pool.go (job state machine)

## Tooling
- go vet ./internal/web/ → clean (exit 0)
- go test ./internal/web/ → ok (cached)

## Finding
No bug found.

## What I ruled out
1. **Lock pairing (hermesTurn sync.Mutex).** Three acquirers share one lock: polish (tryHermesTurn guarded by `if !`, release via `defer endHermesTurn`), and the two editor-ask jobs (waitHermesTurn guarded by `if !waitHermesTurn(ctx) { break }`, release via endHermesTurn). In every path the unlock is either skipped together with the failed acquire, or issued exactly once per successful acquire. No double-unlock, no leak.
2. **summarizeJobs status coverage.** The switch counts "queued"/"running"/"ready"/"failed"/"canceled". The jobs pool (internal/jobs/pool.go) only ever assigns those five statuses (a successful run sets "ready" to mean "ready to run again"; "finished" appears only as a log string, never as state.Status). So every real status is counted — no silent drop.
3. **bookCount type assertion.** `bookCounts` is a sync.Map (vet passed, so it compiles); only bookCountAt is ever stored, so the value.(bookCountAt) assertion cannot panic, and the version key invalidates the cache correctly.
4. **hermesAsk resource handling.** response.Body.Close() runs via defer even when ReadAll errors (its result is ignored — minor, no leak). The body is capped at 4 MiB.
5. **polish goroutine.** `job.finished`/`job.status` are only read/written under polishMu; the `m.polishJobs[key] != job` guard correctly drops a goroutine whose job was replaced. `job.started` is written before the pointer is stacked under the lock, so readers under the lock always see it.

## Proposed diff
None.

## Why it is safe
All suspected spots verified against callers and tests; the triggering sequences do not exist. No change needed.
