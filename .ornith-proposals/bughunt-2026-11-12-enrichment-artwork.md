# BoboBooks overnight bug-hunt (2026-11-12)

## Files read
- /mnt/data/DEV/opds/internal/enrichment/artwork.go (257 lines, full)
- /mnt/data/DEV/opds/internal/enrichment/connection.go (10 lines, error vars only)
- /mnt/data/DEV/opds/internal/enrichment/artwork_test.go (relevant tests, for behavior validation)

Build/vet/test status: `go vet`, `go build`, `go test ./internal/enrichment/` all exit 0 (ok). Imports `crypto/sha256`/`encoding/hex` resolve in this Go 1.26 toolchain.

## Functions checked
Fetch, download, cached, ValidProviderArtworkURL, ValidTMDBArtworkURL, ValidTMDBBackdropURL, evictLocked, extensionForMIME, mimeForExtension, NewArtworkCache.
Inflight/m synchronization accessors (init/read/write/delete) and evictLocked callers.
Existing tests: TestArtworkCacheOnlyFetchesBoundedTMDBImages, TestSlowArtworkDownloadDoesNotBlockCachedOrDuplicateRequests, TestProviderArtworkURLValidation, TestTMDBBackdropURLValidation.

## Finding
No bug found.

## What I ruled out (with triggering-sequence check)
- Race on shared download result (call.path/mime/err read by a duplicate waiter while primary writes): primary sets fields at line 97, then its outer defer closes call.done; a waiter proceeds only after `<-call.done`. close-before-receive is a happens-before edge, so the writes are visible. No race.
- Resource leak: response.Body.Close (line 120), os.Remove(temporaryName) (line 140), `<-slots` (line 92, only when slot acquired), and close(call.done)+inflight delete (outer defer, runs on every return path including ctx-abquit at lines 93-96) all execute exactly once. Slot send/release stays balanced.
- Lock released too early / deadlock: mu is intentionally released before the network download (comment + validated by TestSlowArtworkDownloadDoesNotBlockCachedOrDuplicateRequests, which confirms a cached image is served while a slow download is in flight). evictLocked is called under mu in one place (download, lines 157-159) and only does a local directory read, never blocking a waiting caller (waiters block on call.done, not mu).
- Nil-deref: response is non-nil (err-checked); c.slots/c.inflight are lazily initialized inside the lock before use.
- Off-by-one on size limit: LimitReader cap = maximum+1 and rejection is `written > maximum`, so exactly `maximum` bytes is accepted and `maximum+1` is rejected — correct boundary. The `response.ContentLength` check is a harmless, mostly-de redundant hint (real remote responses carry ContentLength=0) since the LimitReader is the enforcement.
- Unchecked errors: `os.ReadDir` ignored in evictLocked only skips eviction on read failure (no crash); `os.Remove` result is used for the size accounting.
- URL allowlist bypass: exact `parsed.Host`/`Hostname()` matches reject subdomain hosts; credentials/ports/query/fragment are rejected; openlibrary path must be exactly `/b/id/<digits>-M.jpg`. No bypass.

## Proposed diff
None.

## Why it is safe
The code is already guarded by the audit fix in commit 0d69646 (artwork cache off the global lock); vet, build and the full test suite pass, and the concurrency model is exercised by TestSlowArtworkDownloadDoesNotBlockCachedOrDuplicateRequests. No triggering sequence for a race, leak, nil-deref, off-by-one, or lock-early defect could be named.
