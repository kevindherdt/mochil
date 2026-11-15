# BoboBooks bug-hunt — 2026-11-12

## Files read
- `/mnt/data/DEV/opds/internal/enrichment/hardcover_progress.go` (SetProgress)
- `/mnt/data/DEV/opds/internal/enrichment/hardcover_rating.go` (SetRating)
- Supporting: `internal/enrichment/hardcover.go` (`graphql`, transport), `hardcover_status.go` (`atoi`, `mutationError`, constants)
- Tests: `hardcover_progress_test.go`, `hardcover_rating_test.go`

## Functions checked
- `(*Hardcover).SetProgress` — all branches
- `(*Hardcover).SetRating` — all branches
- `atoi` (bookID guard), `mutationError` (GraphQL error translation), `(*Hardcover).graphql` (transport/resource handling)

## Findings
No bug found.

## Verified (checks performed)
- **atoi guard**: both entry points reject `atoi(bookID) <= 0` with ErrHardcoverNoMatch before any use; empty/non-numeric IDs safe.
- **Progress path** (`SetProgress`): `entry.Reads[0]` is only accessed after the guard `if len(entry.Reads) == 0 || entry.Reads[0].FinishedAt != nil` — when len==0 the start-read branch returns, so line 85 `read := entry.Reads[0]` is only reached with len>=1. `*entry.Book.Pages` deref is behind the `nil || <= 0` guard (returns ErrNoPageCount). fraction clamped [0,1] before `math.Round`. Unchanged short-circuit on `*read.ProgressPages == pages` correct.
- **Rating path** (`SetRating`): `*entry.Rating` deref only inside `had && stars > 0 && *entry.Rating == stars` where `had` guarantees non-nil — short-circuit safe. Clearing uses `value any` (nil) → JSON `null`, which is how Hardcover drops a rating (confirmed by test expecting `"rating":null`). Half-star rounding `math.Round(x*2)/2` matches tests (3.8 → 4).
- **No resource leak**: `graphql` uses `defer response.Body.Close()` and `MaxBytesReader(nil, response.Body, 1<<20)`; every error path returns.
- **No data race**: neither SetProgress/SetRating touches the `h.mu`-protected cache; they only read `h.token` (set once in NewHardcover, read-only thereafter) and share the concurrency-safe `net/http.Client`. `go test -race`-free build but no shared mutable state.
- `go vet ./internal/enrichment/` clean; `go test ./internal/enrichment/` passes.

## Ruled out
nil-deref (all derefs guarded), off-by-one (rounding + bounds match tests), unchecked errors (all returned), lock-too-early (cache lock uses `defer Unlock`; not touched by these funcs), resource leak (body closed via defer). No triggering sequence produces a failure; behavior matches every existing test.
