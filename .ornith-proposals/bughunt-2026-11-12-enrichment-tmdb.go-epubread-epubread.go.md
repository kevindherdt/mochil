# BoboBooks Overnight Bug-hunt — 2026-11-12

## Files read
- /mnt/data/DEV/opds/internal/enrichment/tmdb.go (199 lines, full)
- /mnt/data/DEV/opds/internal/epubread/epubread.go (206 lines, full)

## Functions checked
tmdb.go: NewTMDB, Check, Search, year, boundedText, cached, store
epubread.go: (seekReaderAt)ReadAt, ZIP, Open, (Package)Text, unescapeHref, decode

## Verification
- `go vet ./internal/enrichment/ ./internal/epubread/` → clean (exit 0)
- `go test ./internal/enrichment/` → ok (tmdb_test.go: caching/TV/rejection all pass)
- `go test ./internal/epubread/` → no test files
- Callers: Search used by web/metadata_provider_http.go and video_metadata_match_http.go; epubread by internal/isbn/extract.go + evidence.go. Both files under review are the ones callers depend on.
- `episodes`/`details` maps (not in these files) are lazily initialized with nil-guards in tmdb_episodes.go/tmdb_details.go — intentional, not a leak of init into NewTMDB.

## Finding
No bug found.

## What I ruled out (with triggering sequence or "no trigger")
- **Race on `t.mu` vs gate (tmdb.go Search):** gate (buffered cap-1) is only ever acquired in Search and released via `defer`; cache access via cached/store locks `t.mu`. Lock order is always gate→mu, never the reverse, so no deadlock; double-check-after-gate is the intended cache pattern (test asserts exactly one network call across two concurrent-ish lookups).
- **Resource leak:** every `t.client.Do`/`entry.Open()` path has `defer ...Close()` before any return that could skip it. No leaked body.
- **Off-by-one / over-cap (tmdb.go results loop):** `make(..., min(len(payload.Results), maximumResults))` + `if len(results) == maximumResults || item.ID <= 0 { continue }` correctly caps at maximumResults and skips invalid IDs. Verified against openlibrary.go, which uses the identical idiom.
- **String slice panics (boundedText/year):** `value[:maximum]` is only taken when `len(value) > maximum`; `date[:4]` is guarded by `len(date) < 4`. No out-of-range or mid-rune crash.
- **URL path traversal:** poster/backdrop URLs only built when value starts with "/" and does not contain "..". Safe.
- **epubread nil/leak:** `decode` nil-checks the entry; `Text` nil-checks the file entry and closes the reader via defer; `skip` underflow guarded by `if skip > 0`. `io.LimitReader` bounds all reads. No unbounded memory.

## Proposed diff
None.

## Why it is safe
Both files pass vet and the existing test suite; every suspicious area has either a guard or an existing test confirming the behavior, and no concrete triggering sequence for a failure exists.
