# BoboBooks code audit

Reviewed 2026-11-02 at commit `b3d11cc`. This is a targeted source review of the Go server, Android connection stores, service worker, and CI; it is not an exhaustive security assessment. Priorities reflect impact and the conditions needed to trigger a problem. Findings below are based on source inspection unless stated otherwise; browser exploitation, resource exhaustion, and device failure scenarios were not exercised during this review.

The application already has meaningful protections, including bounded request sizes, bcrypt passwords, hashed device tokens, persistent-state validation, administrator checks, and extensive tests. The current code also includes fixes for several issues identified in the earlier review: session snapshots are serialized, failed device revocation preserves its rollback copy, account password resets attempt credential revocation, and Android connection mutations use strict reads and check persistence results.

## 1. High: isolate EPUB documents from the application origin

**Where:** `internal/web/readium_http.go:24`, particularly the archive-entry responses around lines 85–120; `internal/web/static_http.go:98`.

The Readium route returns original archive entries on the application origin with a MIME type based on the filename. HTML, XHTML and SVG can therefore be returned as active documents. The CSP applied by `serveStatic` does not apply to these archive-entry responses. The responses include `nosniff`, but that does not prevent JavaScript in a correctly identified HTML document.

**Impact:** If a user navigates directly to a malicious publication resource, script in the book may execute with the application's origin and issue requests using the user's session. This is particularly consequential for an administrator. This assessment follows from the response construction; a browser exploit was not executed in this review. Check any reverse proxy's additional headers before determining exposure in a particular installation.

**Recommendation:** Serve untrusted publication content from a separate origin without application credentials, or enforce a restrictive document CSP/sandbox on all directly navigable EPUB resources. Review HTML, XHTML, SVG, and generated pages. Ensure the solution is compatible with Readium's frame, styling, audio, and navigation needs.

**Verification:** Add browser tests that directly navigate to malicious entries and try inline scripts, event handlers, external scripts, and authenticated API access. Also test normal reading and overlays.

## 2. High, conditional on untrusted books: bound generated EPUB positions

**Where:** `internal/webpub/webpub.go:147` and `:309`; `internal/web/readium_http.go:167`.

The manifest records the ZIP entry's declared uncompressed size. `Positions()` derives a count from each size, sums the counts, allocates a slice with that capacity, and builds several maps per position. There is no checked aggregate limit before allocation. The limit on spine item count does not limit the declared size of each item. The derived response cache limits what it stores after construction, so it does not limit peak allocation during construction.

**Impact:** A damaged or deliberately constructed EPUB could cause excessive CPU and memory consumption, overflow in size arithmetic, or process termination when its positions are requested. The actual failure threshold depends on the server and was not measured.

**Recommendation:** Validate unsigned-to-signed size conversion, checked arithmetic, total spine size, total positions and generated response size before allocation. Return a recoverable error when the budget is exceeded. Consider a compact representation or incremental generation for large legitimate books.

**Verification:** Add crafted ZIP metadata tests for oversized entries and arithmetic boundaries, and run a stress case in a memory-limited subprocess to confirm unrelated requests remain available.

## 3. High: make credential revocation durable and failure-aware

**Where:** `internal/web/account_http.go:115` and `:134`; `internal/web/session_auth.go:307` and `:322`; `internal/web/session_store.go:75`.

Password reset now updates the account password and calls `revokeCredentials`, which is an improvement. However, the password update and separate device-store writes are not one durable transaction. A device-store revocation error is reported only after the password has already changed; some stores may have succeeded while others failed. Browser session persistence is best effort and does not return a write error to the caller. Thus a failed session-file write can leave remembered sessions on disk and allow their return after restart.

**Impact:** During disk or permission failures, a reset may leave some old credentials usable despite the password change. An error response also does not mean that the password change was rolled back. This is a failure-path analysis, not a claim that normal resets fail.

**Recommendation:** Use a durable per-account credential generation checked by all browser and device authentication paths, incremented with the password change. Make persistence failures visible, define retry/recovery behavior, and document whether existing credentials are revoked when disabling and re-enabling an account. Preserve an administrator recovery path.

**Verification:** Inject failures in each credential store and the session store, restart after each failure, and assert the documented password and token state. Test browser, Android, Jellyfin, and KOReader credentials.

## 4. Medium: bound concurrent authentication work

**Where:** `internal/web/session_auth.go:225`, `:368`, and `:389`; `internal/accounts/store.go` (`Authenticate`).

The failure count is checked before password verification and incremented after failure. Concurrent requests can pass the rate check before any comparison finishes. Basic-auth client paths do not require the login-page token. The direct proxy peer is intentionally used for attribution, which also means users behind a single reverse proxy share a rate-limit bucket.

**Impact:** Bursts can run many expensive bcrypt checks simultaneously, and one client behind a proxy can exhaust a shared failure allowance. This is a source-level concurrency concern; no load test was performed.

**Recommendation:** Reserve attempt capacity before password verification, bound concurrent password checks, and support explicitly configured trusted proxies for client attribution without trusting arbitrary forwarding headers. Keep error responses consistent and preserve legitimate OPDS client behavior.

**Verification:** Send concurrent failed login and Basic-auth requests while measuring active password comparisons. Exercise several clients through a trusted proxy and confirm bounded work and appropriate isolation.

## 5. Medium: add body-read deadlines

**Where:** `cmd/opdshelf/main.go:133`; `internal/web/json_request.go`; `internal/web/narration_http.go:198`.

The HTTP server configures a header timeout and idle timeout, but no request-body read deadline. Body-size limits cap bytes rather than the time required to send them. A client can finish headers and then slowly transmit a body, retaining a connection and handler.

**Recommendation:** Add route-appropriate body-read deadlines or enforce equivalent documented reverse-proxy limits. Separate small JSON requests from legitimate uploads and long-lived media responses; a blanket short write timeout would disrupt streaming.

**Verification:** Use a socket client that sends valid headers and stalls during a JSON body. Verify the handler is released within the limit, and test normal uploads and playback.

## 6. Medium: remove artwork network I/O from the shared cache lock

**Where:** `internal/enrichment/artwork.go:44`.

`ArtworkCache.Fetch` holds one mutex during lookup, the remote HTTP request, file writing and sync, and eviction. A slow download blocks unrelated cache hits and other downloads. Waiting for a mutex cannot be canceled using the request context. Eviction also enumerates and sorts the cache directory on each new fetch.

**Impact:** Slow metadata providers can delay unrelated cached artwork and accumulate waiting request handlers. Actual user-visible latency depends on provider behavior and cache size.

**Recommendation:** Coalesce concurrent fetches by key, bound parallel downloads, and keep the global cache/index critical section short. Make admission waits context-aware and move full-directory maintenance off the request path or maintain an incremental index.

**Verification:** Delay one upstream response and request an already cached different image concurrently; measure latency and cancellation. Test duplicate requests and cache-size enforcement.

## 7. Medium: define authorization for shared voice creation and samples

**Where:** `internal/web/administrator.go:15`; `internal/web/narration_http.go:198` and `:230`; `internal/narration/voices.go`.

The current administrator policy protects PATCH and DELETE under `/api/narration/voices/`. It does not gate POST to `/api/narration/voices` or GET of a saved voice sample. The voice store is shared. Ordinary users can therefore create shared voices and access stored samples, subject to the feature being enabled and the route's normal authentication.

**Impact:** One user can consume the shared voice allowance, and recordings may be accessible to other accounts. Whether shared creation and samples are intentional is a product-policy question.

**Recommendation:** Explicitly define who may create, list, listen to samples, use, rename, and delete voices. Enforce administrator-only management or account ownership and deliberate sharing as appropriate.

**Verification:** Add an authorization matrix for two ordinary accounts and an administrator, including creation at capacity and access to another account's sample.

## 8. Medium: surface failures in persistent job transitions

**Where:** `internal/jobs/pool.go:117`, `:135`, `:195`, and `:300`; `internal/jobs/persistence.go`; `internal/podcast/download.go:51`.

The queue-full path now attempts to persist removal of a previously written queued record. However, that rollback write and several later transition writes discard errors. A failed rollback can still leave a rejected job on disk; failed terminal-state persistence can leave a completed job appearing interrupted after restart.

**Recommendation:** Define which job-state transitions must be durable, expose/log persistence failures with enough context for operators, and provide a recovery/reconciliation policy. If the queue-full rollback fails, do not silently treat durable state as clean.

**Verification:** Inject failures independently on initial submit, rejected-submit rollback, running transition, completion, and cancellation; inspect memory and reload state after each case.

## 9. Low: give service-worker caches a lifecycle

**Where:** `internal/web/static/sw.js:4`, `:20`, and `:27`.

The asset cache has a stable name and no size or entry limit. Hashed bundle files from repeated deployments can accumulate. Fonts and icons are cached by stable URL as immutable even when their bytes change. Activation deletes every cache on the origin except the two named caches, which can interfere with another application sharing that origin.

**Recommendation:** Scope deletion to BoboBooks-owned caches, version mutable assets, retain only the builds needed by active clients, and cap or periodically prune asset storage. Handle failed cache writes explicitly.

**Verification:** Simulate consecutive deployments and an old open tab. Verify updates become visible, required old assets remain available as designed, unrelated caches survive, and storage remains bounded.

## 10. Medium: extend artifact-level verification

**Where:** `.github/workflows/ci.yml`; `.github/workflows/release.yml`; `Containerfile`; `internal/web/static_test/browser-performance-budget.test.mjs`.

CI has substantial Go, frontend, and Android verification, but runs a small subset of the available browser journeys. The browser performance-budget unit test verifies the presence of enforcement code rather than executing a representative benchmark. The container runs the web asset builder; the binary release job builds directly, resulting in different asset delivery paths that both merit validation.

**Recommendation:** Run an isolated server and small fixture library in CI, then exercise authentication, reader opening, progress synchronization, settings, and recovery against built artifacts. Run a measured performance budget on a controlled fixture. Test both bundled and source-fallback asset modes, and make release prerequisites explicit for each distributed artifact.

**Verification:** Confirm that an intentionally broken packaged asset, authorization regression, failed-state recovery, or excessive rendering cost causes the relevant gate to fail. Keep CI fixtures isolated from real libraries and credentials.

## Suggested order

1. Address publication origin isolation and credential revocation durability.
2. Bound EPUB-generated work, authentication concurrency, and request-body time.
3. Resolve shared-voice policy and persistent job failure handling.
4. Improve artwork concurrency, service-worker cache lifecycle, and artifact-level tests.

## Validation and limitations

Targeted Go tests passed for `internal/web`, `internal/jobs`, `internal/webpub`, and `internal/accounts`. This review did not run the Android build, live browser tests, a dependency vulnerability scan, or production deployment checks. The report is a sampled code review; absence of a finding for a feature should not be interpreted as a security or correctness guarantee.
