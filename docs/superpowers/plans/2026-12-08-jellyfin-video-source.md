# Jellyfin Video Source Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A Jellyfin server can be added in the Android app and its movie and TV libraries appear and play inside the app's existing video UI, with no Mochil server required.

**Architecture:** A `VideoSource` seam under `VideoViewModel` and a `VideoProgressSink` seam under the player. `MochilVideoSource` wraps today's `VideoClient`; `JellyfinVideoSource` is a new adapter in `video/source/` reading the Jellyfin HTTP API directly from the phone. Libraries are registered into the existing `LibraryNavigationStore` with ids of the form `jellyfin:{connectionId}:{viewId}`, so the rail and the screens need no knowledge of the backend.

**Tech Stack:** Kotlin, Compose Material3, OkHttp 5, Media3 1.11.1 (ExoPlayer + HLS), Coil 3, kotlinx-serialization-json, JUnit + Robolectric already in the app.

**Spec:** `docs/superpowers/specs/2026-12-08-jellyfin-video-source-design.md`

## Global Constraints

- Video only. No Jellyfin music, book or photo libraries: they are hidden and one line says they are not supported yet.
- Credentials (Jellyfin access token, user id, password) exist only in `EncryptedPayloadStore`-backed storage. Never in a URL, a log line, a diagnostic export or a filename. Every Jellyfin request carries `Authorization: MediaBrowser ***"{token}"`.
- A missing or unreachable source must never block another source or app startup.
- Removing a connection removes only its library summaries and its disposable index. Nothing else.
- `MochilVideoSource` behaviour must be byte-for-byte what `VideoClient` does today: same paths, same page size, same error strings.
- Page size is 60 for both backends.
- All Gradle runs go through `scripts/android.sh` from the repo root, never bare `./gradlew`. Never run Gradle while the frontend suite or `go test -race ./internal/web/` is running.
- Gates per task: `scripts/android.sh :app:testDirectDebugUnitTest testStoreDebugUnitTest assembleDirectOptimized assembleStoreOptimized lintDirectOptimized lintStoreOptimized`, plus `npm run tokens:check` and `./scripts/check-module-sizes.sh`.
- Package root `net.kdhmedia.mochil`; new code lives in `video/source/` (adapters) and `video/` (seam types). One commit per task, conventional message.

## Review Focus

The inputs a person will actually hand this software, none of which the spec names:

1. A Jellyfin URL with a trailing slash, a path (`https://host/jellyfin`), or `http://` on the LAN — library ids and file URLs must still resolve, and the URL is normalised once.
2. A password containing characters that break naive JSON or header building (`"`, `\`, `:`), and a username with a space — authentication must work or fail cleanly, never corrupt a header.
3. A library with zero items and a library with 5,000 — no crash, no full walk, the rail count still right.
4. A TV library whose series have no seasons, or a season with no episodes — the show page opens and says so instead of an infinite spinner.
5. A token revoked while the app is open — the next request surfaces "session expired, sign in again" and the library still lists, rather than a permanent spinner.
6. An item playing when the network drops — position is kept locally and replayed once, never lost, never double-sent as a second session.

**Task 1 — seam.** 1 and 5 partially; the pure key rule and the failure path.
**Task 2 — connection.** 1, 2, 5.
**Task 3 — rail.** 3.
**Task 4 — browse.** 3, 4.
**Task 5 — play.** 6.
**Task 6 — progress.** 6.

---

### Task 1: The video source seam, Mochil only

Extract the backend boundary and prove nothing changed. No Jellyfin code in this task.

**Files:**
- Create: `android/app/src/main/java/net/kdhmedia/mochil/video/source/VideoSource.kt`
- Create: `android/app/src/main/java/net/kdhmedia/mochil/video/source/MochilVideoSource.kt`
- Create: `android/app/src/main/java/net/kdhmedia/mochil/video/source/VideoSourceRegistry.kt`
- Modify: `android/app/src/main/java/net/kdhmedia/mochil/video/VideoViewModel.kt` (client calls at :96, :104, :117, :139, :153, :173, :179-180, :205, :243-246, :274)
- Test: `android/app/src/test/java/net/kdhmedia/mochil/video/source/VideoSourceKeysTest.kt`
- Test: `android/app/src/test/java/net/kdhmedia/mochil/video/source/MochilVideoSourceTest.kt`
- Test: `android/app/src/test/java/net/kdhmedia/mochil/video/source/VideoSourceRegistryTest.kt`

**Interfaces:**
- Consumes: `VideoClient` (`videos`, `shows`, `details`, `continueWatching`, `dismissContinueWatching`, `setWatched`, `absolute`, `playbackPath`, `subtitlePath`), `VideoPage<T>` (internal, `video/VideoClient.kt:155`), `DeviceCredential`, `PlaybackQuality`.
- Produces, for tasks 2-6:
  - `internal interface VideoSource` with `val key: String`, `fun videos(libraryId: String, show: VideoShow?, season: Int?, query: String, offset: Int): VideoPage<VideoItem>`, `fun shows(libraryId: String, query: String, offset: Int): VideoPage<VideoShow>`, `fun details(libraryId: String, show: String?, itemId: String?): VideoTitleDetails`, `fun continueWatching(libraryId: String): List<VideoItem>`, `fun dismissContinueWatching(item: VideoItem)`, `fun setWatched(item: VideoItem, watched: Boolean)`, `fun artworkUrl(path: String): String`, `val artworkAuthorization: String?` (null when artwork needs no header), `fun streamUrl(item: VideoItem, quality: PlaybackQuality): String`, `fun fallbackUrl(item: VideoItem, quality: PlaybackQuality): String`
  - `internal fun videoSourceKeyFor(libraryId: String): String` — `"jellyfin:{connectionId}"` for a well-formed id starting `jellyfin:`, else `"mochil"`.
  - `internal fun videoContinueWatchingFor(items: List<VideoItem>, libraryId: String, limit: Int = 12): List<VideoItem>` — the resume-rail filter as a pure function, so it is testable without a server.
  - `internal class MochilVideoSource(credential: DeviceCredential, client: VideoClient = VideoClient()) : VideoSource`, `key = "mochil"`.
  - `internal class VideoSourceRegistry(private val credential: () -> DeviceCredential?, private val client: VideoClient = VideoClient(), private val otherSource: (key: String) -> VideoSource? = { null }) { fun sourceFor(libraryId: String): VideoSource? }` — same instance while the credential is unchanged, a fresh one when it changes, `null` when there is no credential; anything that is not the Mochil key is delegated to `otherSource`, which task 2 fills in.

- [x] **Step 1: Write the failing key test**

```kotlin
package net.kdhmedia.mochil.video.source

import org.junit.Assert.assertEquals
import org.junit.Test

class VideoSourceKeysTest {
    @Test fun `a mochil library id belongs to the mochil source`() {
        assertEquals("mochil", videoSourceKeyFor("movies"))
        assertEquals("mochil", videoSourceKeyFor(""))
        assertEquals("mochil", videoSourceKeyFor("my-jellyfin-shelf"))
    }

    @Test fun `a jellyfin library id carries its connection`() {
        assertEquals("jellyfin:abc123", videoSourceKeyFor("jellyfin:abc123:view-movies"))
    }

    @Test fun `a malformed jellyfin id falls back to mochil`() {
        assertEquals("mochil", videoSourceKeyFor("jellyfin:"))
        assertEquals("mochil", videoSourceKeyFor("jellyfin::view"))
        assertEquals("mochil", videoSourceKeyFor("jellyfin"))
    }
}
```

- [x] **Step 2: Run it to watch it fail**

Run: `scripts/android.sh :app:testDirectDebugUnitTest --tests 'net.kdhmedia.mochil.video.source.VideoSourceKeysTest'`
Expected: FAIL, `unresolved reference: videoSourceKeyFor`.

- [x] **Step 3: Write `videoSourceKeyFor` and the interface**

In `VideoSource.kt`: the `VideoSource` interface exactly as in Interfaces, and

```kotlin
internal fun videoSourceKeyFor(libraryId: String): String {
    if (!libraryId.startsWith(JELLYFIN_SOURCE_PREFIX)) return MOCHIL_SOURCE_KEY
    val rest = libraryId.substring(JELLYFIN_SOURCE_PREFIX.length)
    val separator = rest.indexOf(':')
    if (separator <= 0 || separator == rest.length - 1) return MOCHIL_SOURCE_KEY
    return JELLYFIN_SOURCE_PREFIX + rest.substring(0, separator)
}
```

The two guards are what make `jellyfin::view`, `jellyfin:` and a bare `jellyfin` fall back to `mochil` rather than producing an id that can never resolve.

- [x] **Step 4: Run it to watch it pass**

Run: `scripts/android.sh :app:testDirectDebugUnitTest --tests 'net.kdhmedia.mochil.video.source.VideoSourceKeysTest'`
Expected: PASS, 3 tests.

- [x] **Step 5: Write the failing adapter test**

`MochilVideoSourceTest.kt`: a `DeviceCredential("https://cloud.example", "device-1", "tok")` and assertions that the adapter is a pass-through — `subtitleUrl("movies", "film 1", 2)` equals `"/api/android/v1/video-subtitles/movies/film%201/2.vtt"` (whatever `subtitlePath` returns today: assert against `VideoClient().subtitlePath(...)` so the test pins equality, not a guess), `fallbackUrl` is the HLS path when both paths exist and empty when they do not, `streamUrl` with `PlaybackQuality.Maximum` returns the direct stream and with a capped quality returns the `/{value}/index.m3u8` variant, `artworkUrl("") == ""`, `artworkAuthorization == "Bearer tok"`.

- [x] **Step 6: Run it to watch it fail**

Run: `scripts/android.sh :app:testDirectDebugUnitTest --tests 'net.kdhmedia.mochil.video.source.MochilVideoSourceTest'`
Expected: FAIL, `unresolved reference: MochilVideoSource`.

- [x] **Step 7: Implement `MochilVideoSource`**

Every method is a one-line delegation to `VideoClient` with the stored credential. `streamUrl` is `absolute(credential, if (quality == PlaybackQuality.Maximum) item.streamPath.ifBlank { item.hlsPath } else playbackPath(item.hlsPath, quality))`. `fallbackUrl` mirrors today's rule at `VideoViewModel.kt:105`: HLS only when quality is `Maximum` and both paths are non-blank. `continueWatching(libraryId)` calls `client.continueWatching(credential)` and applies today's filter moved out of `loadRoot` (`VideoViewModel.kt:246-248`): same library, not dismissed, `resumeSeconds > 0`, `progressFraction < .95f`, `playable`, `take(12)`.

- [x] **Step 8: Run it to watch it pass**

Run: `scripts/android.sh :app:testDirectDebugUnitTest --tests 'net.kdhmedia.mochil.video.source.MochilVideoSourceTest'`
Expected: PASS.

- [x] **Step 9: Write the failing registry test**

`VideoSourceRegistryTest.kt`: with a credential provider returning the sample credential, `sourceFor("movies")` returns a `MochilVideoSource`, two calls return the same instance, `sourceFor("jellyfin:abc:view")` returns `null` (no Jellyfin adapter yet), and with a provider returning `null`, `sourceFor("movies")` returns `null`.

- [x] **Step 10: Implement `VideoSourceRegistry`**

A `mutableMapOf<String, VideoSource>()` keyed by `videoSourceKeyFor(libraryId)`. `"mochil"` builds `MochilVideoSource` from the credential provider and caches it; a credential that later disappears must drop the cached source (re-check the provider on each call, and return `null` when it disagrees with the cached source's existence).

- [x] **Step 11: Swap `VideoViewModel` onto the seam**

The registry rides in as an `internal constructor(application, sources)` with a public `constructor(application)` alongside — a public constructor cannot name an `internal` type, and the default factory still needs the one-argument form. The credential the old field held moves to `DeviceCredentialCache(application)::load`, which reads encrypted storage once instead of per page. Replace `client.x(saved, …)` with `source.x(…)` where `source = registry.sourceFor(libraryId) ?: return fail("This device is no longer connected.")`, and `artworkUrl`/`authorizationHeader` with `source()`-based lookups, returning `""`/`null` when there is no source. `play()` keeps building `VideoPlaybackEntry` but takes `url`/`fallbackUrl`/`subtitles` from the source. No other behaviour changes: no message text, no filter, no ordering.

- [x] **Step 12: Run the whole video suite unchanged**

Run: `scripts/android.sh :app:testDirectDebugUnitTest --tests 'net.kdhmedia.mochil.video.*'`
Expected: PASS, including `VideoPlaybackRefreshTest`, `VideoDetailsLibraryRaceTest`, `VideoEmptyArtworkTest`, `VideoProgressReporterRebaseRegressionTest`. No assertion changes. `VideoPlaybackRefreshTest` and `VideoDetailsLibraryRaceTest` used to reach into the removed `credential` field with reflection; they now pass the credential through the internal constructor (`VideoViewModel(app, VideoSourceRegistry({ credential }))`), which is the same injection with no reflection.

- [x] **Step 13: Gates and commit**

Run `scripts/android.sh :app:testDirectDebugUnitTest :app:testStoreDebugUnitTest :app:assembleDirectOptimized :app:assembleStoreOptimized :app:lintDirectOptimized :app:lintStoreOptimized`, `npm run tokens:check`, `./scripts/check-module-sizes.sh`. Goldens must be unchanged.

```bash
git add android/app/src/main/java/net/kdhmedia/mochil/video android/app/src/test/java/net/kdhmedia/mochil/video
git commit -m "Android: video behind a source seam, Mochil only"
```

---

### Task 2: A Jellyfin connection

**Files:**
- Create: `android/app/src/main/java/net/kdhmedia/mochil/jellyfin/JellyfinConnection.kt`
- Create: `android/app/src/main/java/net/kdhmedia/mochil/jellyfin/JellyfinConnectionStore.kt`
- Create: `android/app/src/main/java/net/kdhmedia/mochil/jellyfin/JellyfinTransport.kt`
- Create: `android/app/src/main/java/net/kdhmedia/mochil/jellyfin/JellyfinAuthClient.kt`
- Create: `android/app/src/main/java/net/kdhmedia/mochil/jellyfin/JellyfinError.kt`
- Modify: `android/app/src/main/java/net/kdhmedia/mochil/ui/SourceHubScreen.kt` (entry point), `ui/SettingsScreen.kt` (row under Sources)
- Test: `android/app/src/test/java/net/kdhmedia/mochil/jellyfin/JellyfinAuthClientTest.kt`
- Test: `android/app/src/test/java/net/kdhmedia/mochil/jellyfin/JellyfinConnectionStoreTest.kt`

**Interfaces:**
- Consumes: `EncryptedPayloadStore` (`auth/EncryptedPayloadStore.kt:13`, `save(ByteArray): Boolean`, `load(): ByteArray?`), the server-address normalisation rules used by `auth/LoginClient.changeServerAddress`.
- Produces:
  - `internal data class JellyfinConnection(val id: String, val name: String, val serverUrl: String, val userId: String, val deviceId: String, val accessToken: String, val lastVerifiedAt: Long = 0L)`
  - `internal interface JellyfinTransport { fun post(url: String, headers: Map<String, String>, body: String): JellyfinResponse; fun get(url: String, headers: Map<String, String>): JellyfinResponse }` with `data class JellyfinResponse(val code: Int, val body: String)` and an `IOException` for transport failure.
  - `internal class JellyfinAuthClient(transport: JellyfinTransport) { fun authenticate(serverUrl: String, username: String, password: String, deviceId: String, clientVersion: String): JellyfinConnection }` — throws `JellyfinError.Auth(message)`, `JellyfinError.Unreachable`, `JellyfinError.BadResponse`.
  - `internal class JellyfinConnectionStore(context: Context) { fun load(): List<JellyfinConnection>; fun save(connections: List<JellyfinConnection>): Boolean; fun add(connection: JellyfinConnection): List<JellyfinConnection>; fun remove(id: String): List<JellyfinConnection> }`
  - `internal fun jellyfinAuthorizationHeader(deviceId: String, clientVersion: String, token: String? = null): String` → `MediaBrowser Client="Mochil", Device="Android", DeviceId="…", Version="…"` plus `, Token="…"` when present.

- [x] **Step 1: Write the failing auth test** — a fake `JellyfinTransport` capturing the request. Assertions: success parses `AccessToken` and `User.Id`; the request header starts with `MediaBrowser Client="Mochil"` and carries the device id; a 401 throws `Auth`; a socket `IOException` throws `Unreachable`; a 200 with `{}` throws `BadResponse`; a password containing `"` and `\` round-trips through the JSON body (assert `body` parses back with `JSONObject` and `getString("Pw")` equals the original); a `serverUrl` of `https://host/jellyfin/` produces a request to `https://host/jellyfin/Users/AuthenticateByName` (one slash, no double).
- [x] **Step 2: Run it to watch it fail.** `scripts/android.sh :app:testDirectDebugUnitTest --tests '*JellyfinAuthClientTest'` → unresolved reference.
- [x] **Step 3: Implement.** `OkHttp`-backed `JellyfinTransport` (a `class OkHttpJellyfinTransport` in the same file, 10 s connect, 20 s read, no redirects to a different host). JSON body built with `JSONObject`, never string concatenation.
- [x] **Step 4: Run it to watch it pass.**
- [x] **Step 5: Write the failing store test** — add two connections, load returns both in order; `remove` deletes only the given id; a saved store contains no plaintext token in its bytes (`String(bytes).contains(token) == false`); a corrupted payload loads as an empty list instead of throwing.
- [x] **Step 6: Run it to watch it fail.**
- [x] **Step 7: Implement `JellyfinConnectionStore`** on `EncryptedPayloadStore`, JSON array, same shape as `WebDavConnectionStore`.
- [x] **Step 8: Run it to watch it pass.**
- [x] **Step 9: The dialogs.** Add `ui/JellyfinConnectionDialog.kt`: server URL, username, password, "Add". On success show the library count found; on `Auth` show the message under the fields; on `Unreachable` say the server could not be reached at that address. Wire one row in Settings → Sources labelled "Jellyfin" with the connection list, Add, Edit, Remove and Refresh. No golden yet unless the kit already has a pattern for it — the sign-in screen's test is the model.
- [x] **Step 10: Gates and commit** as in Task 1, message `Android: add a Jellyfin connection`.

---

### Task 2b: Quick Connect sign-in

The code path the official clients use, and the only sane way in on a TV remote. Two devices: Mochil shows a code,
a signed-in Jellyfin session authorizes it, Mochil gets its own token.

**Files:**
- Create: `android/app/src/main/java/net/kdhmedia/mochil/jellyfin/JellyfinQuickConnect.kt`
- Create: `android/app/src/main/java/net/kdhmedia/mochil/jellyfin/JellyfinQuickConnectPoller.kt`
- Modify: `ui/JellyfinConnectionDialog.kt` (a "Use Quick Connect" switch that swaps the fields for a code)
- Test: `android/app/src/test/java/net/kdhmedia/mochil/jellyfin/JellyfinQuickConnectTest.kt`
- Test: `android/app/src/test/java/net/kdhmedia/mochil/jellyfin/JellyfinQuickConnectPollerTest.kt`

**Interfaces:**
- Consumes: `JellyfinTransport`, `jellyfinAuthorizationHeader`, `JellyfinError`, `JellyfinConnection` (Task 2).
- Produces:
  - `internal data class QuickConnectRequest(val code: String, val secret: String)`
  - `internal class JellyfinQuickConnect(transport: JellyfinTransport) { fun initiate(serverUrl: String, deviceId: String, clientVersion: String): QuickConnectRequest; fun poll(serverUrl: String, secret: String, deviceId: String, clientVersion: String): Boolean; fun authorize(serverUrl: String, secret: String, deviceId: String, clientVersion: String): JellyfinConnection }` — `poll` returns whether the user authorized the code yet; `authorize` exchanges the secret for a token.
  - `internal fun formatQuickConnectCode(raw: String): String` → digits grouped in threes, `"627384"` → `"627 384"`.
  - `internal fun normaliseQuickConnectCode(input: String): String` → trimmed, spaces and dashes removed, upper-cased, non-alphanumerics dropped.
  - `internal const val QUICK_CONNECT_POLL_MILLIS = 5_000L`
  - `internal class JellyfinQuickConnectPoller(connect, transport, clock) { fun start(serverUrl: String): Flow<QuickConnectState>; fun cancel() }` with `sealed interface QuickConnectState { data class Waiting(code); object Authorized; data class Failed(message) }`.

- [x] **Step 1: Write the failing code-formatting test** — `formatQuickConnectCode("627384") == "627 384"`, `("62") == "62"`, `("6273849") == "627 384 9"`, `("") == ""`; `normaliseQuickConnectCode(" 627-384 ") == "627384"` and `("abc123") == "ABC123"`. These two are what a person types on a remote, so they get their own tests.
- [x] **Step 2: Run it to watch it fail.** `scripts/android.sh :app:testDirectDebugUnitTest --tests '*JellyfinQuickConnectTest'`
- [x] **Step 3: Write the failing client test** with a fake transport — `initiate` GETs `/QuickConnect/Initiate`, carries the MediaBrowser header with the device id, parses `Code` and `Secret`; `poll` GETs `/QuickConnect/Connect?secret={urlencoded}` and returns `false` then `true` for `Authenticated` `false` then `true`; `authorize` POSTs `/Users/AuthenticateWithQuickConnect` with body `{"Secret": …}` and **no token in the header** (the secret is the credential), and parses `AccessToken`/`User.Id`; a 401 on `initiate` throws `JellyfinError.QuickConnectDisabled`; a 401 on `authorize` throws `JellyfinError.Auth`; the secret never appears in the `code` field of the result or in any thrown message.
- [x] **Step 4: Run it to watch it fail.**
- [x] **Step 5: Implement `JellyfinQuickConnect`** over `JellyfinTransport`. Nothing logged: no `Log.*` call with a secret or a token in this file, and a test asserts the exception messages contain neither.
- [x] **Step 6: Run it to watch it pass.**
- [x] **Step 7: Write the failing poller test** with a virtual clock — a poll every `QUICK_CONNECT_POLL_MILLIS`, `Waiting` first, `Authorized` once the fake flips, `cancel()` emits nothing further, and a transport failure emits `Failed` and stops (no infinite retry loop against a dead server).
- [x] **Step 8: Run, implement, run.**
- [x] **Step 9: The dialog.** A "Use Quick Connect" switch above the URL field; when on, the password fields disappear and the code shows at display size with the text "Enter this code in Jellyfin → Quick Connect", a Cancel, and a "Refresh code" action. On `Authorized` the dialog closes as if the password had been accepted; on `QuickConnectDisabled` it switches back to password with "Quick Connect is off on this server". The code updates in place, never the dialog's scroll position.
- [x] **Step 10: Gates and commit** as before — `Android: sign in to Jellyfin by Quick Connect`.

---

### Task 3: Jellyfin libraries in the rail

**Files:**
- Create: `android/app/src/main/java/net/kdhmedia/mochil/jellyfin/JellyfinLibraries.kt`
- Modify: `android/app/src/main/java/net/kdhmedia/mochil/jellyfin/JellyfinConnectionStore.kt` (refresh hook), `ui/SettingsScreen.kt` (refresh action), `ui/LocalFirstApp.kt:50` (startup hydration)
- Test: `android/app/src/test/java/net/kdhmedia/mochil/jellyfin/JellyfinLibrariesTest.kt`

**Interfaces:**
- Consumes: `SourceLibrary`, `LibraryNavigationStore` (`catalogue/LibraryNavigationStore.kt:57`), `jellyfin:{connectionId}:{viewId}` id rule from Task 1.
- Produces: `internal fun jellyfinLibraryId(connectionId: String, viewId: String): String`; `internal fun jellyfinViews(views: List<JellyfinView>): List<SourceLibrary>` mapping `CollectionType` `movies` → `movies`, `tvshows` → `tv`, everything else dropped; `internal class JellyfinLibraryRegistry(store, connections) { fun refresh(connection: JellyfinConnection): Int; fun remove(connectionId: String) }` where `refresh` returns the number of libraries registered.

- [x] **Step 1: Write the failing mapping test** — `CollectionType = "movies"` maps to kind `movies`; `"tvshows"` to `tv`; `"music"`, `"books"`, `null` and an unknown value are dropped, and the screen shows one line "Music and book libraries are not supported yet" when at least one was dropped; ids are `jellyfin:abc:view-1`; a view's `RecursiveItemCount` becomes the library's item count so the rail header can show a total without walking the library; an empty view list registers nothing and does not clear existing entries from other connections.
- [x] **Step 2: Run it to watch it fail.**
- [x] **Step 3: Implement** the pure mapping plus a registry that replaces only its own connection's entries. Views come from `GET /Users/{userId}/Views` through `JellyfinTransport`, read with the header from Task 2.
- [x] **Step 4: Run it to watch it pass.**
- [x] **Step 5: Write the failing removal test** — `remove("abc")` deletes only `jellyfin:abc:*` ids and leaves `jellyfin:def:*` and every server library alone.
- [x] **Step 6: Run, implement, run.**
- [x] **Step 7: Wire startup hydration** so a cold start with no network shows the last known libraries, and a failed refresh keeps them rather than emptying the rail.
- [x] **Step 8: Golden** of the rail with one server library and one Jellyfin library, or an assertion on the composed list if the rail has no golden harness. Run it, then `scripts/android.sh recordDirectDebugScreenshotTest` only if the repo uses recorded goldens for this screen.
- [x] **Step 9: Gates and commit** — `Android: Jellyfin libraries in the rail`.

---

### Task 4: Browsing a Jellyfin library

**Files:**
- Create: `android/app/src/main/java/net/kdhmedia/mochil/jellyfin/JellyfinApi.kt` (endpoint builders, pure)
- Create: `android/app/src/main/java/net/kdhmedia/mochil/jellyfin/JellyfinMapping.kt` (DTO → models, pure)
- Create: `android/app/src/main/java/net/kdhmedia/mochil/jellyfin/JellyfinVideoSource.kt` (same package as the transport it drives; `VideoSourceRegistry` reaches it through `otherSource`)
- Modify: `video/source/VideoSourceRegistry.kt` (resolve a `jellyfin:{id}` key)
- Test: `android/app/src/test/java/net/kdhmedia/mochil/jellyfin/JellyfinMappingTest.kt`
- Test: `android/app/src/test/java/net/kdhmedia/mochil/jellyfin/JellyfinApiTest.kt`
- Test: `android/app/src/test/java/net/kdhmedia/mochil/jellyfin/JellyfinVideoSourceTest.kt`

**Interfaces:**
- Consumes: `VideoSource` (Task 1), `JellyfinTransport`/`jellyfinAuthorizationHeader` (Task 2), `JellyfinConnectionStore` (Task 2).
- Produces: `internal fun jellyfinItemsUrl(base: String, userId: String, viewId: String, types: String, query: String, startIndex: Int, limit: Int = 60): String` and siblings for seasons, episodes, resume and details; `internal fun jellyfinItem(json: JSONObject, connection: JellyfinConnection, libraryId: String): VideoItem`; `internal fun jellyfinShow(json: JSONObject, connection: JellyfinConnection, libraryId: String): VideoShow`; `internal class JellyfinVideoSource(connection: JellyfinConnection, transport: JellyfinTransport) : VideoSource` with `key = "jellyfin:${connection.id}"`.

- [x] **Step 1: Write the failing URL test** — `jellyfinItemsUrl("https://host", "u1", "v1", "Movie", "", 0)` equals a URL with `ParentId=v1`, `IncludeItemTypes=Movie`, `Recursive=true`, `SortBy=SortName`, `Limit=60`, `StartIndex=0`, no token parameter; with a query it adds `searchTerm=`; episode and season and resume builders each assert their own required parameters, and none of them contains `api_key` or `Token=`.
- [x] **Step 2: Run it to watch it fail.**
- [x] **Step 3: Implement the builders** with `URLEncoder` for every value.
- [x] **Step 4: Run it to watch it pass.**
- [x] **Step 5: Write the failing mapping test** — an `Items` fixture with two movies and a 300-item `TotalRecordCount` maps to `VideoItem`s with `durationSeconds` from `RunTimeTicks / 10_000_000`, `resumeSeconds` from `UserData.PlaybackPositionTicks / 10_000_000`, `finished` from `UserData.Played`, `artworkPath` an absolute Jellyfin image URL carrying `maxHeight` matched to the card size (not the original image), and `libraryId` preserved; a series maps to a `VideoShow` with `count` from `ChildCount` and `seasons` from `RecursiveItemCount` or empty; `nextOffset` is `null` when the page is the last one and `start + limit` otherwise.
- [x] **Step 6: Run, implement, run.**
- [x] **Step 7: Write the failing source test** with a fake transport serving the 300-item fixture: `videos("jellyfin:abc:v1", null, null, "", 0)` returns 60 items and `nextOffset == 60`; the second page returns 60 more; page five returns what is left; `shows` returns series; `details` returns genres and runtime; a 401 surfaces the message "Jellyfin session expired — sign in again." and no items.
- [x] **Step 8: Run, implement `JellyfinVideoSource`, run.**
- [x] **Step 9: Register it** in `VideoSourceRegistry` for keys starting `jellyfin:` by loading the connection; a connection that is gone returns `null`, not an exception.
- [x] **Step 10: Golden** of the video grid drawn from a Jellyfin fixture (two tiles) so the card chrome is proven identical to the Mochil path.
- [x] **Step 11: Gates and commit** — `Android: browse a Jellyfin library`.

---

### Task 5: Playing a Jellyfin title

Built as: the player tries the file as it is and retries once with a transcode, and a Jellyfin entry carries the header its own server needs. No `PlaybackInfo` round trip — the phone discovers what it cannot decode by failing, which is one round trip instead of two and needs no server to be trusted before playback starts. `PlaybackInfo` returns for Task 6, where `PlaySessionId` is what progress reporting uses.

**Files:**
- Modify: `jellyfin/JellyfinApi.kt` (`jellyfinHlsUrl`, `jellyfinSubtitleUrl`), `jellyfin/JellyfinVideoSource.kt` (`fallbackUrl`, `playbackHeaders`, `jellyfinMaxBitrateKbps`), `jellyfin/JellyfinMapping.kt` (`jellyfinSubtitles`)
- Modify: `video/VideoPlaybackQueue.kt` (entry `authorization`, origin scoping), `video/VideoPlayerActivity.kt` (`ResolvingDataSource` by origin), `video/VideoMediaItems.kt` (absolute subtitle URL), `video/VideoViewModel.kt` (`play()` passes the source's headers), `video/VideoModels.kt` (`VideoSubtitle.url`), `video/source/VideoSource.kt` (`playbackHeaders` default)
- Test: `jellyfin/JellyfinPlaybackTest.kt`, `video/VideoPlaybackAuthorizationTest.kt`

**Interfaces:**
- `internal fun jellyfinHlsUrl(base: String, itemId: String, deviceId: String, maxBitrate: Int? = null): String` — h264/aac over HLS, token only in the header.
- `internal fun jellyfinSubtitleUrl(base: String, itemId: String, mediaSourceId: String, index: Int, format: String = "vtt"): String`.
- `internal fun PlaybackQuality.jellyfinMaxBitrateKbps(): Int?` — `Maximum` is no ceiling.
- `VideoSource.playbackHeaders(item): Map<String, String>` — empty for Mochil, the emby header for Jellyfin.
- `VideoPlaybackEntry.authorization` travels through the queue as JSON and reaches requests only for its own `scheme://host:port`.

- [x] **Step 1: Write the failing playback test** — transcode URL names h264/aac/hls and carries no `api_key`/`Token=`; a capped quality adds `MaxStreamingBitrate`, `Maximum` does not; the fallback is a transcode of the same item, not the same file; the entry's header is the emby one and never a Mochil `Bearer`; subtitle URL points at the item's media source as WebVTT.
- [x] **Step 2: Run it to watch it fail.**
- [x] **Step 3: Implement** the URL builders and `jellyfinSubtitles`.
- [x] **Step 4: Run it to watch it pass.**
- [x] **Step 5: Write the failing header test** — headers survive the queue codec; two entries for one origin are one header; a request to another host gets nothing; a hostile header name, an empty value and an oversized value are dropped when the queue is decoded.
- [x] **Step 6: Implement with `ResolvingDataSource` over `DefaultHttpDataSource`**, resolving per `DataSpec` by origin, and run.
- [x] **Step 7: Wire the player** so a Jellyfin entry plays the static stream, falls back once to the transcode when it cannot, and brings its text subtitles with it. Image-based tracks (PGS, VOBSUB) are not listed: a transcode burns them into the picture, so they arrive without being chosen — listing them would offer a track that never appears.
- [ ] **Step 8: Device check** against a real server: one movie direct-plays, one forced transcode plays, seeking works, subtitles select. **Not done — there is no Jellyfin server on this network;** the URLs, the mapping and the header scoping are pinned by tests instead.
- [x] **Step 9: Gates and commit** — `Android: play from Jellyfin`.

---

### Task 6: Progress, watched state, resume row

Built as: a Jellyfin title's position goes to the server through `JellyfinProgressSink`, from the one place the player
already writes progress, and Mochil's own path is untouched. No `VideoProgressSink` interface over both: the Mochil path
carries a revision, a journal and a conflict protocol that a shared interface would flatten into the lowest common
denominator, and the branch is one `if`.

**Files:**
- Add: `jellyfin/JellyfinSessionClient.kt`, `jellyfin/JellyfinProgressSink.kt`, `jellyfin/JellyfinPlaybackProgress.kt`
- Modify: `jellyfin/JellyfinApi.kt` (`jellyfinSessionUrl`, `jellyfinAuthHeaders`, `jellyfinPlayedUrl`, `jellyfinHideFromResumeUrl`), `jellyfin/JellyfinVideoSource.kt` (`sinkFor`/`dismissContinueWatching`)
- Modify: `video/VideoPlayerActivity.kt` (the branch in `saveProgress`, `finish()` on close)
- Test: `jellyfin/JellyfinProgressTest.kt`, `jellyfin/JellyfinPlaybackProgressTest.kt`

**Interfaces:**
- `internal fun ticksFromMillis(ms: Long): Long` — Jellyfin counts 100 ns ticks.
- `JellyfinSessionClient.playing/progress/stopped(itemId, mediaSourceId, playSessionId, positionMs, …)` — `POST /Sessions/Playing[/Progress|/Stopped]`, token in the header, an `IOException` swallowed.
- `JellyfinProgressSink` — one session id per playback, generated locally; start once, then progress, then stop.
- `JellyfinPlaybackProgress.report(libraryId, itemId, position, finished)` / `.finish()` — decides whether the item is Jellyfin's, stops the item a queue has moved past at the position it reached, and ends the session when the player closes.

- [x] **Step 1: Write the failing report test** — ticks from milliseconds; the three session URLs; a body naming the item, the session and the position, with no token in the URL or the body; a paused report; a network failure that never reaches the player.
- [x] **Step 2: Run it to watch it fail.**
- [x] **Step 3: Implement `JellyfinSessionClient` and `JellyfinProgressSink`** and run.
- [x] **Step 4: Write the failing handoff test** — a Mochil library sends nothing; the first report starts and the second moves; the next item in a queue stops the previous one where it got to; a finished item is stopped and plays again from a fresh session; closing stops once; a signed-out library is silent.
- [x] **Step 5: Implement `JellyfinPlaybackProgress`** and wire it into the player's single progress write.
- [x] **Step 6: Resume row** — no work needed: the rail already asks `source.continueWatching(current.libraryId)`, and `VideoSourceRegistry` already routes a `jellyfin:` library to its own source. The plan's "merge two servers into one rail" assumed one window could mix them; a window is one library, so the rail is one server's.
- [x] **Step 7: Dismiss** — `POST /Users/{id}/Items/{item}/HideFromResume?hide=true`, and a refusal is swallowed: the tile is already gone on the phone, and a server that did not take the report is not worth interrupting a grid for.
- [x] **Step 8: Watched state** — already `POST`/`DELETE /Users/{id}/PlayedItems/{item}`, now built in `JellyfinApi` with the rest of the URLs.
- [ ] **Step 9: Device check** — not done; no Jellyfin server on this network. The reports, their bodies and the queue handoff are pinned by tests.
- [x] **Step 10: Gates and commit** — `Android: report Jellyfin playback progress`.

---

## Not in this plan

- Jellyfin music, books and photos.
- Downloads/offline copies of Jellyfin titles.
- The Android TV browse path.
- AIOStreams or any Stremio addon.
- Multiple Jellyfin users per connection (one connection = one user).