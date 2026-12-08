# Jellyfin as a video source in the Android app

**Status: DRAFT 8 Dec 2026, waiting for Kevin's approval.** Facts checked against `b6e0e61d`.
Scope agreed with Kevin: **video only** — movies, series, seasons, episodes, resume and watched state.

## Intent

A person who runs Jellyfin, and nothing else, installs Mochil and sees their films and shows in the app's own
UI. They do not need a Mochil server. Kevin also gets a large real library (hundreds of titles) to test the grid,
paging, detail pages and the player against, without building one by hand.

The app already promises this shape: `docs/ANDROID_STANDALONE_SOURCES.md` says browsing and players "do not
branch on a specific backend", and names the normalized source layer as stage 1. OPDS and WebDAV were built
that way. Jellyfin is the third adapter, and the first one that has to feed the *video* surfaces instead of a
document browser.

## Goals

- Add a Jellyfin server on the phone (URL + username/password), credentials encrypted on the device.
- Sign in without typing a password too, as the other Jellyfin clients do: **Quick Connect** — the app shows a
  6-digit code, you enter it in a Jellyfin session you are already signed into, and the app gets its own token.
  This is the default on TV and available on the phone, and it is also how a passwordless or two-factor account
  gets in at all.
- Its movie and TV libraries appear in the existing library rail with the existing kinds (`movies`, `tv`), and
  open in the existing video UI: grid, shows, seasons, episodes, details, search, player, subtitles.
- Playback works against the Jellyfin server directly: direct play when the file is compatible, an HLS
  transcode when it is not or when the person picks a lower quality.
- Position and watched state are written back to Jellyfin, so the phone and a TV in the same house agree.
- Works with no Mochil server at all, and next to one.

## Non-goals (v1)

- Jellyfin music, books and photo libraries. They are hidden, with one line saying they are not supported yet.
- Downloads/offline copies of Jellyfin titles. The player streams.
- Android TV's browse path (`TvLibraryRoute`). The adapter sits under `VideoViewModel`, so TV can be wired to it
  in a later step without a second adapter.
- Writing anything to the Jellyfin server other than progress and watched state.
- Authorizing *other* devices from Mochil (the reverse direction of Quick Connect, which the official Android app
  offers and Jellyfin Android TV does not).
- AIOStreams/Stremio addons. Different protocol; separate project.

## Anti-goals

- A second browse screen that mirrors the grid, the detail page or the player for Jellyfin. Two implementations
  of one screen is how the surfaces drift apart, and the project doc rules it out.
- Jellyfin credentials or access tokens in a URL, a log line, a diagnostic export or a filename.
- Requiring a Mochil server so the phone can talk to Jellyfin.
- Pretending to be a Mochil server, or a Jellyfin client that reports features it does not implement.

## Constraints

- `VideoViewModel` reads one credential once at construction (`video/VideoViewModel.kt:22`) and builds a
  `VideoClient()` directly (`:23`). Everything below it assumes `DeviceCredential(serverUrl, deviceId, token)`.
- The library rail is server-driven: `CatalogueClient.libraries(credential)` (`catalogue/CatalogueClient.kt:14`),
  with a device-side store for standalone libraries (`catalogue/LibraryNavigationStore.kt:57`).
  `ui/LibraryScreen.kt:163` picks the video screen purely from `LibrarySummary.kind`.
- Artwork for authenticated servers goes through `authenticatedArtworkRequest` (`ui/AuthenticatedArtwork.kt:30`),
  which already injects headers into Coil.
- Media3 1.11.1 with HLS, and OkHttp 5 are already dependencies (`app/build.gradle.kts:202-208`).
- Writes are revision-checked today (`video/VideoProgressClient.kt:21`): an offline buffer plus a revision per
  item exists (`video/VideoProgressJournal.kt`, `video/VideoProgressReporter.kt:24`). Jellyfin has no revisions.
- CI gates: `:app:testDirectDebugUnitTest`, `:app:testStoreDebugUnitTest`, lint on both optimised flavours, plus
  `npm run tokens:check`, lucide check and the module-size check. One commit per step, a preview APK per step.

## Approaches

**A. Put Jellyfin behind a `VideoSource` seam under the existing `VideoViewModel` (chosen).**
`VideoViewModel` asks a registry for the source of the selected library; `MochilVideoSource` keeps today's
`VideoClient` calls and `JellyfinVideoSource` is new. The screen, the grids, the detail page, the player, the
subtitles and the progress journal are untouched.
*Cost:* a refactor of `VideoViewModel` and the progress client into an interface, touching tested code, before
any Jellyfin code exists. *Benefit:* one UI forever, and every future video feature lands on both backends.

**B. A separate Jellyfin screen, like `WebDavScreen`.** Fast to show something, and the first week is cheap.
*Cost:* duplicates grid, paging, detail, player, subtitles and progress. The WebDAV screen is a document browser
precisely because it is *not* the same experience; video is the same experience with a different backend.

**C. Proxy Jellyfin through the Mochil server.** The server already speaks the Jellyfin API in the other
direction (`internal/web/jellyfin_http.go`), so this looks free.
*Cost:* nobody gets it who does not run a Mochil server, which is the whole point of the request. Rejected.

## Design

### 1. Connection and storage

One Jellyfin connection record per server, stored as a list like WebDAV's (`webdav/WebDavConnectionStore.kt`
pattern, on `auth/EncryptedPayloadStore.kt:13`):

```
JellyfinConnection(id, name, serverUrl, userId, deviceId, accessToken, lastVerifiedAt)
```

- Adding: `POST {serverUrl}/Users/AuthenticateByName` with the `Authorization: MediaBrowser` client header,
  body `{"Username": …, "Pw": …}`. Response carries `AccessToken` and `User.Id`; both are stored encrypted.
- The URL is normalised once (`auth/ServerAddress.kt` rules): https or http on a private address, no trailing
  slash, no credentials in it.
- **Quick Connect**, the same flow the official clients use: `GET /QuickConnect/Initiate` returns a `Code` (six
  digits) and a `Secret`; the dialog shows the code in large type and polls `GET /QuickConnect/Connect?secret=…`
  every 5 s; when `Authenticated` turns true, `POST /Users/AuthenticateWithQuickConnect` with that `Secret`
  returns the access token and user id, and the connection is stored like any other. A server with the feature
  switched off answers 401 on `Initiate`; the dialog then says Quick Connect is disabled on this server and falls
  back to the password fields rather than failing the whole add. The `Secret` is a short-lived pairing secret that
  the Jellyfin API itself requires in the query string — it is not the access token, it dies with the pairing, and
  it is never logged. The access token still only ever travels in the header.
- A failed authentication is a message in the dialog, not a crash. An expired token on later requests (401)
  clears playback, shows "Jellyfin session expired — sign in again", and keeps the connection so the URL is not
  retyped.

### 2. Libraries in the rail

`GET /Users/{userId}/Views` returns the server's libraries. Map `CollectionType`:

| Jellyfin `CollectionType` | Mochil `LibrarySummary.kind` | id |
|---|---|---|
| `movies` | `movies` | `jellyfin:{connId}:{viewId}` |
| `tvshows` | `tv` | `jellyfin:{connId}:{viewId}` |
| anything else | hidden in v1 | — |

The registered summaries are written to `LibraryNavigationStore` (`catalogue/LibraryNavigationStore.kt:57`) on
add, on refresh and at startup when the store is cold, so the rail is populated with no server and no network
call on the cold path. Removing the connection removes only its summaries. A connected Mochil server keeps its
own libraries; the two lists merge, Jellyfin entries after the server's.

The selected library id carries its connection, so nothing else has to know which backend a library belongs to.

### 3. The seam

```kotlin
interface VideoSource {
    val key: String                                   // "mochil" | "jellyfin:{connId}"
    fun videos(libraryId: String, show: VideoShow?, season: Int?, query: String, offset: Int): VideoPage<VideoItem>
    fun shows(libraryId: String, query: String, offset: Int): VideoPage<VideoShow>
    fun details(libraryId: String, show: String?, itemId: String?): VideoTitleDetails
    fun resume(limit: Int): List<VideoItem>
    fun stream(entry: VideoPlaybackEntry, quality: PlaybackQuality): String
    fun subtitleUrl(libraryId: String, itemId: String, index: Int): String
    fun artworkUrl(path: String): String
    val artworkAuthHeader: String?
}
```

- `MochilVideoSource` is today's `VideoClient` behind this interface. Its behaviour must not change.
- `JellyfinVideoSource` is new; it takes the resolved `JellyfinConnection`.
- `VideoSourceRegistry` resolves a library id to a source and caches by key. It is a plain class with a pure
  `sourceKeyFor(libraryId)` rule, so the resolution is unit-testable without Android.
- `VideoViewModel` keeps its generation/cancellation logic (`VideoRequestGeneration`, `VideoSearchDebounce`) and
  only swaps its client for the resolved source in `open()`.
- Progress goes behind a second, smaller seam: `VideoProgressSink.save(entry, position, duration, finished)`.
  `MochilProgressSink` is the existing revision-checked client unchanged; `JellyfinProgressSink` is new. The
  journal (`VideoProgressJournal`) stays the offline buffer for both, keyed by `sourceKey + itemId`.

### 4. Field mapping

| Mochil concept | Jellyfin call |
|---|---|
| movies list | `GET /Users/{uid}/Items?ParentId={view}&IncludeItemTypes=Movie&Recursive=true&SortBy=SortName` |
| shows list | same with `IncludeItemTypes=Series`, `Fields=ProductionYear,Overview,ChildCount` |
| seasons | `GET /Shows/{seriesId}/Seasons?userId={uid}` |
| episodes | `GET /Shows/{seriesId}/Episodes?seasonId={sid}&userId={uid}` |
| search | `searchTerm=` on the same `Items` call, scoped to the library |
| details | `GET /Users/{uid}/Items/{id}` with `Fields=Genres,Overview,People,RunTimeTicks,OfficialRating,CommunityRating` |
| resume row | `GET /Users/{uid}/Items/Resume?MediaTypes=Video&Limit={n}` |
| watched | `PlayedItems` POST/DELETE from `UserData.Played` |
| runtime | `RunTimeTicks / 10_000` minutes |
| cast portrait | `{server}/Items/{personId}/Images/Primary?maxHeight=…` |

Paging is `StartIndex` + `Limit`. Fixed page size 60, matching the Mochil API's page size, so the grid's paging
tests keep their numbers.

### 5. Tokens never in a URL

Every request carries `Authorization: MediaBrowser Token="{accessToken}"`. Artwork goes through Coil with the
same header (the `authenticatedArtworkRequest` path). Playback is the one exception Media3 makes hard: its
`DefaultHttpDataSource` cannot set headers per item from a plain URL, so the player gets a `DataSource.Factory`
that adds the header for the Jellyfin origin only — an OkHttp-backed factory, not a `?api_key=` in the URL.
Thumbnails, subtitles and progress therefore all stay header-authenticated; a leak in a log line only ever shows
an item id.

### 6. Playback

1. `GET /Items/{id}/PlaybackInfo?userId={uid}` → `MediaSources[]`, `PlaySessionId`.
2. If the first media source `SupportsDirectPlay` and a direct stream URL exists, play
   `/Videos/{itemId}/stream?static=true&mediaSourceId={msId}` — again with the header, no token in URL.
3. Otherwise, or when the person picked a bitrate cap in the quality sheet, play
   `/Videos/{itemId}/master.m3u8?mediaSourceId={msId}&videoCodec=h264&audioCodec=aac&maxStreamingBitrate={cap}`,
   which Media3 already handles for HLS.
4. Direct play failures fall back once to the HLS URL before the player shows its error, reusing
   `VideoPlaybackRecovery`. A codec the phone cannot decode is the common cause and needs no message of its own.

### 7. Subtitles

External text tracks come from
`/Videos/{itemId}/{mediaSourceId}/Subtitles/{index}/Stream.{codec}`; the existing subtitle picker lists them from
`MediaSources[0].MediaStreams` where `Type == Subtitle`. Burned-in/ASS tracks that need a transcode are listed
but disabled with "requires conversion", rather than silently failing.

### 8. Progress and watched state

- `POST /Sessions/Playing` once on start (item id, media source, play session id), then
  `/Sessions/Playing/Progress` every 10 s and on pause, then `/Sessions/Playing/Stopped` on exit. `PositionTicks`
  is seconds × 10,000,000.
- Mark watched/unwatched: `POST`/`DELETE /Users/{uid}/PlayedItems/{itemId}`.
- Offline: the existing journal keeps entries and the reporter replays them when the network is back. Jellyfin
  writes are last-write-wins; the sink refuses a write older than the newest one it already sent for that item,
  which is the whole of the revision machinery Jellyfin needs.
- The resume row merges the Mochil server's `video-progress?continue=1` list with Jellyfin's `Items/Resume`
  when both exist, Jellyfin entries after the server's, capped at 10.

### 9. Settings surface

One row in Settings → Sources: "Jellyfin · {name}" with the same add/edit/remove dialogs as WebDAV, rebuilt on
the kit card and tokens (the sign-in screen is the template). The dialog says what is stored and that the phone
talks to the server directly. A "Refresh libraries" action re-runs step 2.

### 10. Scale: hundreds of titles

- 60 per page with the existing infinite scroll; no full-library fetch.
- Artwork at `maxHeight=…` sized to the card, decoded at the card size, so a 2,000-item library costs the same
  per screen as a 20-item one.
- The library count in the rail comes from `TotalRecordCount` on the first page, so the header's status tabs
  show real totals without walking the library.
- Search is server-side (`searchTerm`), debounced by the existing `VideoSearchDebounce`, and cancels the
  in-flight page (`VideoRequestGeneration`) — the rule that a new generation clears `loadingMore` applies.

## Steps (one commit and one preview APK each)

1. **Seam, no new backend.** Extract `VideoSource`, `MochilVideoSource`, `VideoSourceRegistry`,
   `VideoProgressSink`, with `sourceKeyFor` and resolution as pure functions and tests first. Behaviour identical;
   all existing video tests green without edits except call sites. Goldens unchanged.
2. **Connection and sign-in.** `JellyfinConnection`, encrypted store, `AuthenticateByName`, a `JellyfinTransport`
   interface so tests use a fake, and the add/edit/remove dialogs on the kit — then Quick Connect on the same
   dialog as a second way in, with the code, the 5 s poll and the disabled-server answer. Two commits.
   Tests: success, bad password, unreachable host, token expiry, removal keeps nothing, Quick Connect code
   parsed and formatted, poll until authorized, disabled server, cancel stops the poll.
3. **Libraries in the rail.** Views mapping, registration into `LibraryNavigationStore`, removal, startup
   hydration, unsupported types hidden. Test the mapping and the id round-trip; a golden of the rail with a
   Jellyfin library beside a server one.
4. **Browse.** `JellyfinVideoSource` list/shows/seasons/episodes/search/details/resume, mapped to the existing
   models, against a fake transport with a 300-item fixture. Golden: the video grid drawn from Jellyfin data.
5. **Play.** Playback info, direct play, HLS fallback, subtitles, header-only auth via the data source factory.
   Test URL building and the fallback decision as pure functions; a device check on a real server.
6. **Progress and watched.** Session start/progress/stop, played toggles, journal replay, merged resume row.
   Tests: tick maths, last-write-wins, offline replay, resume merge order.

## Gates

Every step: `:app:testDirectDebugUnitTest`, `:app:testStoreDebugUnitTest`, then
`:app:assembleDirectOptimized -PmochilPreview=N` and lint on both flavours, as separate invocations. Plus
`npm run tokens:check`, `node scripts/gen-lucide-kt.mjs --check` and `scripts/check-module-sizes.sh` — the new
package is `jellyfin/` and stays under the module-size cap, or it is split. No Go change is expected, so the Go
suite runs once at the end anyway.

## What is left to the builder

- Whether to keep `VideoClient` public for the TV path or route TV through the seam in the same commit.
- The exact `Fields=` list per call, and whether one `Items` call can serve both the grid and the show header.
- Bitrate steps for the quality sheet when the backend is Jellyfin (Mochil's `PlaybackQuality` names are the
  app's, the mapper is ours).
- Iconography for a Jellyfin-backed library in the rail, or none at all.
