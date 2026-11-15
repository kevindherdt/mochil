# BoboBooks Overnight Bug Hunt — 2026-11-12

## Files read
- `internal/web/hermes_plays.go` (136 lines)
- `internal/web/hermes_polish.go` (192 lines)

## go vet / go test
- `go vet ./internal/web/` — clean (exit 0)
- `go test ./internal/web/` — `ok opdshelf/internal/web` (cached)

## Functions checked
hermes_plays.go: `newHermesPlayStore`, `saveLocked`, `add`, `forget`, `merge`, `hermesPlayStore`, `hermesMessageCount` (+ callers `hermesPolish` GET/Patch around hermes_http.go:333/354/436-438).
hermes_polish.go: `polishKey`, `polishState`, `hermesPolish`, `dropOldPolishJobs`, `startPolish` (+ its background goroutine) (+ tests in hermes_polish_test.go).

## Finding
No bug found.

### Ruled out (with evidence)
- **Slice aliasing in `merge`** (`hermes_plays.go:94`): `out` is built as `append([]hermesMessage(nil), messages...)`, so cap(out)==len(out). The re-insert `append(out[:at], append(pair, out[at:]...)...)` therefore re-allocates and never mutates the caller's `messages` array. `Before` is set from `hermesMessageCount` (never negative) and clamped to `len(out)`, so `out[:at]` never panics on a negative index.
- **Map access on `m.polishJobs`** (`hermes_polish.go`): every read/write is under `m.polishMu` (lines 74-77, 85-87, 90-97, 151-156, goroutine 161-162). No unlocked access found by grep.
- **Turn leak / double release** (`hermes_polish.go:157-187`): `tryHermesTurn()` is called exactly once per spawned goroutine (line 144), and the goroutine's `defer m.endHermesTurn()` always runs, including on the early `return` at line 164. A second POST while running hits the `existing.status=="running"` guard at line 117 and spawns no second goroutine. Balance holds (covered by `TestPolishRunsOnAfterTheRequestAndCanBePickedUpOrStopped`).
- **`dropOldPolishJobs` deleting active jobs** (`hermes_polish.go:110`): `job.status != "running" &&` short-circuits, so a running job (with zero `job.finished`) is never evaluated or deleted.
- **Nil deref in `polishState`**: callers only pass non-nil jobs (GET checks `job == nil` first; POST path passes the job it just read).

## Proposed diff
None.

## Why it is safe
Both files pass `go vet` and the full web test suite. Every suspected pattern (concurrent map access, slice aliasing, turn/lock leak, zero-value `finished` read) is either under the relevant mutex, short-circuited, or provably re-allocating. No concrete triggering sequence produces incorrect behavior.
