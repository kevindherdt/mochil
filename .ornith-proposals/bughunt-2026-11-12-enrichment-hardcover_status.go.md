# Overnight bug-hunt — 2026-11-12 (read-only)

## Files read
- `internal/enrichment/hardcover_status.go` (all 254 lines)
- `internal/enrichment/openlibrary.go` (all 150 lines)
- Supporting context read: `hardcover.go` (type `Hardcover`, `Search`, `graphql`, cache), `hardcover_test.go`, `openlibrary_test.go`.
- `go vet ./internal/enrichment/` → clean. `go test -count=1 ./internal/enrichment/` → ok (0.114s).

## Functions checked
hardcover_status.go: `SetStatus`, `SetStatusAllowing`, `findBook`, `Match`, `BookByID`, `SetStatusByID`, `SetStatusByIDAllowing`, `mutationError`, `atoi`, `words`, `sameTitle`, `sharesAuthor` (+ package-level volume regexes).
openlibrary.go: `OpenLibrary.Search`, `OpenLibrary.cached`, `OpenLibrary.store`.

## Finding
No bug found.

## What I ruled out (each verified against callers/tests / a concrete triggering sequence)
- **openlibrary.go `Search` double-checked cache + gate**: `cached` re-read after acquiring the semaphore is intentional; the gate (buffered chan size 1) serializes network access, `response.Body.Close()` is deferred, decode uses `http.MaxBytesReader` capped at 1MiB. No lock is held across the network call, so there is no lock-released-too-early or deadlock. The ctx-cancel case returns before the gate is taken, so it never leaks the gate. Test `TestOpenLibrarySearchIsBoundedAndCached` confirms a single request is served from cache on the second call.
- **openlibrary.go `store` eviction**: `len(o.cache) >= maximumCache` deletes exactly one oldest entry before inserting, capping the map at 1000. No unbounded growth, no nil-key delete (only reached when cache is non-empty).
- **hardcover_status.go `SetStatusByIDAllowing` ordering**: CurrentUser query runs before the ExistingShelfEntry query; the insert/update/unchanged/absent branches are each exercised by `TestHardcoverShelfAdds...`, `TestHardcoverShelfMoves...` (incl. the never-backwards guard `status == HardcoverReading && current.StatusID == HardcoverRead`), `TestHardcoverShelfDoesNotReAdd...`. `mutationError` nil-checks the payload before reading `.Error`, so a `null` error never panics.
- **`atoi` signed overflow**: only exercised with real ~7-digit IDs; the callers reject any `atoi(...) <= 0`, so even a pathological overflow can only hard-fail closed, not smuggle a wrong ID through the write path.
- **`findBook` / `sameTitle` / `sharesAuthor`**: title-first then title+author fallback, `sameTitle` requires a non-empty left operand, `sharesAuthor` treats an absent wanted-author as a match. All covered by `TestHardcoverShelfFindsTheBookByTitleWhenTheAuthorSearchIsCrowdedOut` and `TestVolumeNumbersCompare...`.

## Proposed diff
None.

## Why it is safe
Both modules are opt-in, review-only external-metadata helpers. Every error is propagated (no swallowed errors), all network bodies are closed and size-bounded, the in-memory cache is fully mutex-guarded with no lock held across blocking I/O, and the write path is guarded by a same-status check plus a never-backwards guard. The whole package vets clean and its tests pass.
