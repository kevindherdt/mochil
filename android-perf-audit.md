# BoboBooks Android — Performance & Resource Audit

Scope: `app/src/main/java/` (production code only), read-only review. No files were
modified; `./gradlew testDirectDebugUnitTest` was re-run and passes clean at the
reviewed commit (`66bfa85`). This is a source audit, not a profiled/traced one —
timings are estimated from the code path, not measured on-device.

## Priority summary

| # | Severity | Area | File:line |
|---|----------|------|-----------|
| 1 | High | Redundant decode, no caching | `reader/comic/ComicReaderScreen.kt:271-284`, `reader/comic/ComicArchive.kt:19-36` |
| 2 | Medium | Compose: missing list key | `hermes/HermesChatScreen.kt:278`, `:459` |
| 3 | Medium | Compose: main-thread crypto in composition | `hermes/HermesChatScreen.kt:290` |
| 4 | Medium | Inefficient cache pattern | `webdav/WebDavPageCache.kt:13-24` |
| 5 | Low-Medium | No request/decode cache | `video/VideoScrubPreview.kt:30-64`, `video/VideoPlayerActivity.kt:439-444` |
| 6 | Low | Unbounded disk artwork cache scan | `opds/OpdsArtworkRepository.kt:61-70` |
| 7 | Low | Scope lifetime documentation gap | `reader/epub/EpubReaderActivity.kt:41,471-480` |
| 8 | Informational | Intentional process-lifetime scopes (not bugs) | `offline/PartialDownloadCleanup.kt:13`, `wiki/WikiDraftStore.kt:74` |

---

## 1. High — Comic reader redundantly decompresses and re-decodes every page, with caching explicitly disabled

**Where:** `reader/comic/ComicReaderScreen.kt:271-284` (`ComicPage`), `reader/comic/ComicArchive.kt:19-36` (`page()`).

`ComicPage` loads raw page bytes via `archive.page(page)` on `Dispatchers.IO` (correct dispatcher use), but the resulting `AsyncImage` request is built with:
```kotlin
ImageRequest.Builder(...).data(data).memoryCachePolicy(CachePolicy.DISABLED).diskCachePolicy(CachePolicy.DISABLED).build()
```
Both Coil caches are off, and `ComicArchive.page()` itself has no cache: every call re-opens the `ZipFile` entry stream and re-inflates the full page into a new `ByteArrayOutputStream`/`ByteArray` (lines 23-35). `page()` is also `@Synchronized` on the whole archive, so concurrent decode requests (e.g. pager prefetching the next page while the current one is still being read) serialize behind one lock instead of running in parallel.

**Cost:** Any time a page re-enters composition — flipping back a page, rotating the device (config change recomposes `ComicPage`), returning from the chrome overlay, or a `HorizontalPager` reuse — the full zip-entry decompression and bitmap decode runs again from scratch, each decode blocking every other pending page decode (due to the single-lock). For a page image of a few MB this is real, repeatable CPU/battery cost and can visibly stall prefetch of upcoming pages while the visible page's lock is held.

**Confidence:** High (direct code read of both the cache-policy flags and the archive's lock/no-cache implementation).

**Fix direction:** Re-enable Coil's in-memory cache at minimum (keyed by `file.path + page` instead of relying on identity of the `ByteArray`), and/or add a small LRU of decoded page bytes in `ComicArchive`/`ComicReaderScreen` (e.g. 2-3 pages either side of the current one) so back/forward navigation and prefetch don't re-touch the zip. If disk caching was disabled deliberately to avoid caching someone else's comic pages across sessions, memory-only caching for the lifetime of the reader screen is still safe and removes the back-and-forth re-decode cost.

---

## 2. Medium — `LazyColumn` items without a stable `key` in the Hermes chat screen

**Where:** `hermes/HermesChatScreen.kt:278` (`items(state.messages.size) { index -> ... }`) and `:459` (`items(state.memories.size) { index -> ... }`).

Every other `LazyColumn`/`LazyVerticalGrid` usage found in the codebase (e.g. `ui/TvLibraryContent.kt`, `ui/MusicTrackGrid.kt`, `ui/PublicationItems.kt`) passes an explicit stable `key` (`key = BookSummary::id`, etc.). These two sites use the index-based `items(Int)` overload with no key, so Compose keys slots by position, not message identity.

**Cost:** For a live chat where messages stream in and update in place (`state.busy && index == state.messages.lastIndex`), this is usually tolerable since items only append. But if any future edit removes/reorders an earlier message (e.g. deleting a turn, retry-replace), every item after that index loses its `remember`/`rememberSaveable` state (the `showContext` toggle, the credential lookup in finding #3) and is torn down/recomposed rather than moved — a jank spike proportional to conversation length, and silently wrong per-item scroll/animation state in the interim.

**Confidence:** Medium (identified by direct comparison with keyed usages elsewhere in the same codebase; no observed mutation-in-the-middle call site today, but the UI state shape allows it).

**Fix direction:** Switch to `items(state.messages, key = { it.id })` (add a stable id to `HermesMessage` if it doesn't have one) to match the convention used everywhere else.

---

## 3. Medium — AndroidKeyStore decrypt performed synchronously during Compose composition, per chat bubble

**Where:** `hermes/HermesChatScreen.kt:290`:
```kotlin
val credential = remember(message.cards.isNotEmpty()) { if (message.cards.isEmpty()) null else DeviceCredentialStore(context).load() }
```

`DeviceCredentialStore.load()` reads `SharedPreferences` and performs an `AndroidKeyStore`/`Cipher` AES-GCM decrypt (`auth/EncryptedPayloadStore.kt:32-41`). This runs directly in the `Bubble` composable body on the main thread the first time a given bubble composes (the `remember` only prevents repeat decrypts for *that* composition instance, not the first one, and not across scroll-driven dispose/recompose churn implied by finding #2).

**Cost:** AndroidKeyStore crypto operations are commonly a few milliseconds and can spike higher on first use after process start (key provisioning) or on slower/locked devices; running this inline in a LazyColumn item's composition — which can happen repeatedly if items are discarded and recomposed per finding #2 — risks visible frame drops while scrolling a chat that contains multiple card messages.

**Confidence:** Medium-high on the mechanism (code is explicit); the magnitude depends on device/keystore and was not measured.

**Fix direction:** Hoist the credential load to the `HermesChatScreen`/view-model level (load once per screen, pass down), or load it in a `LaunchedEffect`/`produceState` off the main thread instead of inside `remember` in a list-item composable.

---

## 4. Medium — WebDAV page cache fully decodes/re-encodes its entire bounded payload on every navigation step

**Where:** `webdav/WebDavPageCache.kt:13-24`, backed by `auth/EncryptedPayloadStore`.

`get()` and `put()` each call `decodeWebDavCache(encrypted.load())`, which AES-GCM-decrypts and JSON-parses the *entire* cache blob (up to `MAX_PAGES=24` pages × `MAX_ENTRIES_PER_PAGE=500` entries, up to `MAX_PAYLOAD_BYTES=2 MiB`) just to do a linear `firstOrNull` lookup for one page (`get`), or to filter/re-sort/re-serialize/re-encrypt/re-write the whole thing to persist one updated page (`put`). This is correctly dispatched on `Dispatchers.IO` by the caller (`WebDavViewModel.kt:187,193`), so it isn't a main-thread finding — the concern is sheer repeated work.

**Cost:** Each folder navigation in a large WebDAV browsing session triggers up to ~2 MiB of decrypt+JSON-parse, then (on cache miss) a second full decrypt+JSON-parse+re-encode+encrypt+`SharedPreferences.commit()` to persist. For a user browsing many directories in one session, this is O(n) work repeated O(n) times — real CPU/battery and occasional UI stall if the IO dispatcher is saturated, even though it's off the main thread.

**Confidence:** High (direct code read).

**Fix direction:** Keep the decoded cache in memory (already-parsed `List<CachedWebDavPage>`) for the `WebDavPageCache` instance's lifetime, only hitting disk encode/decode on first load and on explicit persistence boundaries (background/app exit), rather than decrypting and reparsing the whole blob on every single `get`/`put`.

---

## 5. Low-Medium — Video scrub-preview thumbnails are neither cached nor shared across repeated scrubs

**Where:** `video/VideoScrubPreview.kt:30-64` (`loadVideoPreview`), called from `video/VideoPlayerActivity.kt:439-444`.

Each scrub-bar drag event that lands in a new quantized 10-second bucket issues a fresh `HttpURLConnection` GET and decodes a new `Bitmap` (with correct `inSampleSize` downscaling — that part is fine). There is no LRU/memory cache keyed by `(entry, seconds)`, so dragging back and forth across the same bucket during one scrub gesture, or re-opening the scrubber on the same video, re-fetches and re-decodes the same frame every time. This part does run correctly on `Dispatchers.IO` with cancellation of the previous job (`scrubPreviewJob?.cancel()`), so it is not blocking the UI thread — the inefficiency is redundant network + decode work, not a thread-safety bug.

**Cost:** Minor per-event network latency/data use and repeated JPEG decode during scrubbing; mostly noticeable on slow/metered connections or when a user scrubs the same region repeatedly.

**Confidence:** Medium (no caching layer found by code search; could exist elsewhere and not be wired in, but not evident).

**Fix direction:** Add a small in-memory LRU (e.g. 8-16 entries keyed by `entry.itemId + seconds`) in front of `loadVideoPreview`.

---

## 6. Low — OPDS artwork disk cache trim scans the whole directory on every write

**Where:** `opds/OpdsArtworkRepository.kt:61-70` (`trimArtworkCache`).

Every successful artwork download calls `trimArtworkCache`, which does `directory.listFiles()` and sums all file sizes to decide whether the 256 MiB cap is exceeded, then sorts by `lastModified` to evict. This is bounded (good — there is a cap, unlike an unbounded cache) but it's an O(n) filesystem stat+sort on every single cache write rather than tracking a running total.

**Cost:** Low in absolute terms for a typical artwork cache (file counts in the low thousands at most), but it's unnecessary IO repeated per-download and will scale poorly if the artwork directory grows large (many connections/large libraries browsed over time).

**Confidence:** High (direct code read).

**Fix direction:** Track cumulative cache size in a small persisted counter (or `SharedPreferences` value) updated incrementally on write/evict, only falling back to a full directory scan if the counter is missing/stale.

---

## 7. Low — `EpubReaderActivity.flushScope` lifetime is not obviously bounded by inspection alone

**Where:** `reader/epub/EpubReaderActivity.kt:41` and its use at `:471-480` (`onPause`).

```kotlin
private val flushScope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
...
override fun onPause() {
    ...
    flushScope.launch { withTimeoutOrNull(FLUSH_TIMEOUT_MILLIS) { runCatching { observer.flush(latest) } } }
}
```
This is a documented, deliberate design ("Outlives the activity so a position can still reach the server as the reader closes") and is bounded by an 8s `withTimeoutOrNull`, and `flushScope` is never explicitly `cancel()`-ed anywhere (not in `onDestroy`). In practice this is low-risk because the launched coroutine is finite and self-terminating within 8s, after which the scope becomes unreferenced and collectible — it is not an infinite-loop leak like the service scopes. It is flagged only because:
- it's the one scope in the codebase of this shape that is *not* explicitly cancelled in a lifecycle callback (contrast `PlaybackService`/`NarrationService`, which do `scope.cancel()` in `onDestroy`), making it easy to misread as a leak during future maintenance, and
- it transitively keeps the `EpubLocatorObserver`, `Navigator`, and whatever they reference reachable for up to 8 seconds after the activity is destroyed if the user quickly re-opens/destroys the reader repeatedly (e.g. rapid back-and-forth), briefly multiplying live scopes/observers.

**Confidence:** Low-medium; this is a minor/defensive finding, not a demonstrated leak.

**Fix direction:** No functional change needed, but either cancel `flushScope` explicitly in `onDestroy` after a short grace period, or add a comment at the declaration cross-referencing `onPause`'s timeout so the "why no cancel()" isn't left implicit for the next reader of the code.

---

## 8. Informational — Process-lifetime `CoroutineScope` singletons are intentional and correctly guarded (not findings)

Reviewed but **not flagged as problems**, included for completeness since the audit explicitly looks for "scopes tied to the wrong lifecycle":

- `offline/PartialDownloadCleanup.kt:13` — one-shot cleanup gated by an `AtomicBoolean`, scope is appropriate at `object` (process) lifetime for a run-once-per-process job.
- `wiki/WikiDraftStore.kt:74` — explicitly commented ("Explicit discard must finish even when its screen/ViewModel is destroyed"), used only for a bounded clear operation.
- `hermes/HermesSpeaker.kt:75` (per-reply scope) — created in `begin()`, explicitly `cancel()`-ed in `stop()` (line 103); correctly scoped to one reply's lifetime.
- `playback/PlaybackService.kt:38`, `narration/NarrationService.kt:43` — both `Dispatchers.Main.immediate` scopes tied to a `MediaSessionService`, both `cancel()`-ed in `onDestroy` alongside listener unregistration (`PlaybackService.kt:178-180`) and player/session release. Correct.
- `playback/PlaybackViewModel.kt` / `narration/NarrationController.kt` / `readalong/ReadAlongController.kt` — `MediaController` listeners added via `addListener(this)`/`addListener(object : Player.Listener {...})` are released via `onCleared()` (`removeListener` + `MediaController.releaseFuture`) or `release()` tied to `Lifecycle.Event.ON_DESTROY` in `EpubReadAloudHost.kt:45-48`. No dangling listeners found.

---

## Areas checked with no significant findings

- **Main-thread I/O:** All `DeviceCredentialStore(this).load()`, `AppThemePreferences(this).load()`, SharedPreferences reads, and file/network operations found outside Compose item composables are either called from `Activity.onCreate`/service `onCreate` (acceptable, one-time, off the critical scroll/animation path) or wrapped in `withContext(Dispatchers.IO)`/`lifecycleScope`/`produceState`. `PublicationCatalogueRepository` and `WebDavPageCache` callers correctly dispatch to IO.
- **Compose lazy lists:** Every TV grid (`TvLibraryContent.kt`, `TvMediaGrid.kt`) and most mobile lists use explicit, stable `key =` parameters with `contentType` hints — good practice, only the two Hermes chat lists deviate (#2).
- **Image loading:** Coil3 (`AsyncImage`) is used consistently with HTTP auth headers threaded through `ImageRequest`, giving automatic memory+disk caching almost everywhere; the comic reader is the one deliberate (but costly, see #1) opt-out.
- **Artwork repository concurrency:** `OpdsArtworkRepository` bounds concurrent downloads with a `Semaphore(4)`, validates redirect counts/HTTPS/content-type/size before writing, and caps total disk usage — solid design aside from the O(n) trim scan (#6).
- **N+1 request patterns:** Catalogue browsing (`PublicationCatalogueRepository`) issues one request per screen/page, not per item; `LibrarySummaryRequestCache` coalesces duplicate concurrent library-summary reads with a 5s TTL, keyed per `(serverUrl, deviceId)`, with no unbounded growth. No per-item network loop found in list rendering.

## Verification performed

- Full-text review of relevant source files (not a diff review).
- `./gradlew testDirectDebugUnitTest` run at the audited commit: **passes clean**, no changes made to the repository.
- No build/install/run of the app; no on-device profiling. Costs above are based on reading the code paths, not measured frame times or allocation traces — treat "Cost" wording as reasoned estimates, not benchmarked numbers.
