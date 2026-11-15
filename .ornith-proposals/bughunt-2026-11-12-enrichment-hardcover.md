# Bug Hunt — 2026-11-12

## Files read
- `internal/enrichment/hardcover.go` (254 lines) — `NewHardcover`, `Check`, `Search`, `graphql`, `cached`, `store`, `safeSlug`, `hardcoverImageURL`
- `internal/enrichment/hardcover_isbn.go` (78 lines) — `LookupISBNs`
- `go vet ./internal/enrichment/` — clean. `go test ./internal/enrichment/` — ok (cached). Tests read: `hardcover_test.go`, `hardcover_isbn_test.go`.
- Context constants from `openlibrary.go`: `maximumResults = 5`, `maximumCache = 1000`.

## Functions checked
`NewHardcover, Check, Search, graphql, cached, store, safeSlug, hardcoverImageURL, LookupISBNs`.

## Finding — No bug found

Ruled out against each category (race, resource leak, unchecked error, nil-deref, off-by-one, lock released too early):

- **Race / locks:** `Search` and `LookupISBNs` serialize outbound requests via the buffered `gate` channel (`make(chan struct{}, 1)`) with a `select`/`defer <-h.gate` release — no leak on the `ctx.Done()` path because the channel is only drained after acquisition. Cache access (`cached`, `store`) is covered by `h.mu`; both return copies (`append([]Suggestion(nil), ...)`) so no aliasing leaks between cache and caller. `Check` deliberately bypasses `gate`, but it only reads the immutable `token`/`client` fields inside `graphql`, never touching `cache`, so there is no shared mutable state to race on. Verified with `go vet` (clean) and `go test` (ok).
- **nil-deref:** `Check` line `payload.Me[0].ID` is guarded by short-circuit `len(payload.Me) != 1 ||` — when `len == 0` the index is never evaluated; when `len == 1` the index is safe. `hardcoverImageURL(nil)` → `walk(nil)` matches no type case and returns `""`. `typed["url"]` uses the two-value form. `MaxBytesReader` bounds the body. No path dereferences nil.
- **off-by-one / bounds:** `len(ids) > maximumResults { ids = ids[:maximumResults] }` truncates safely (`maximumResults = 5`); `LookupISBNs` refuses `len(isbns) > MaximumISBNLookup`. Both match their callers/tests (e.g. `TestISBNLookupRefuses...TooManyISBNs`, `TestHardcoverSearchUsesBearerTokenAndPreservesSearchOrder`).
- **Resource leak:** `graphql` defers `response.Body.Close()` on the only success path and every early return after the response; errors before the response are handled before any body exists. `MaxBytesReader(nil, response.Body, 1<<20)` caps decoding.
- **Unchecked error:** every `graphql` error is returned upstream; `Search`/`LookupISBNs`/`Check` all propagate. Cache `store`/`cached` never return error-prone values.

The `h.gate` bypass by `Check` is the only thing close to a design inconsistency (a concurrency limiter, not a correctness lock), but it is not a runtime bug — `Check` mutates nothing shared. No diff proposed.

## Proposed diff
None.

## Why it is safe
Both files follow the same tightly-audited pattern as sibling providers (tmdb, openlibrary); vet is clean, all tests pass, and no function admits a concrete triggering sequence for a race, leak, unchecked error, nil-deref, or off-by-one.
