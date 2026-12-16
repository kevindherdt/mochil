package net.kdhmedia.mochil.video

import net.kdhmedia.mochil.playback.PlaybackQuality
import net.kdhmedia.mochil.video.source.VideoPlaybackVersion
import net.kdhmedia.mochil.video.source.VideoSource
import org.json.JSONArray
import org.json.JSONObject

internal data class VideoPlaybackEntry(
    val libraryId: String,
    val itemId: String,
    val title: String,
    val url: String,
    val fallbackUrl: String,
    val positionMs: Long,
    val durationSeconds: Double,
    val subtitles: String,
    val revision: String = "",
    val progressRevision: Long = 0,
    val finished: Boolean = false,
    /**
     * Headers the player must send for this entry's own origin, which is how a library that is not the Mochil server
     * authenticates its stream. They are scoped to [url]'s scheme, host and port and go to nothing else.
     */
    val authorization: Map<String, String> = emptyMap(),
    /**
     * The versions the server listed for this title, encoded by [encodeVideoPlaybackVersions] — empty when the source
     * has nothing to choose between. It travels with the entry because the server's answer is only valid inside the
     * play session that created it, and asking again in the player would resolve a second link for the same title.
     */
    val versions: String = "",
    /**
     * Headers scoped to [fallbackUrl]'s origin, when the retry link is not on [url]'s origin — for example a debrid
     * direct link falling back to the Jellyfin server's own transcode. They go to nothing else.
     */
    val fallbackAuthorization: Map<String, String> = emptyMap(),
)

internal data class VideoPlaybackQueue(val entries: List<VideoPlaybackEntry>, val currentIndex: Int, val startOverrideMs: Long? = null)

/**
 * The queue the player is handed for [current] and what follows it.
 *
 * A source that answers from the item alone — the Mochil server — keeps every entry [videoPlaybackWindow] gave it, so a
 * season autoplays. A source that has to ask its server about a title first gets only that title: each of those
 * questions resolves a debrid link server-side, and asking six of them before the first frame is a slower start for a
 * queue nothing is watching yet. The next episode is resolved when it is played.
 *
 * Runs network I/O when [VideoSource.requiresPlaybackPreparation] is true, so call it off the main thread: it throws
 * the source's own error, with its own sentence, when the title cannot be played.
 */
internal fun videoPlaybackQueue(
    items: List<VideoItem>,
    current: VideoItem,
    source: VideoSource,
    quality: PlaybackQuality,
    version: String? = null,
): VideoPlaybackQueue {
    val (window, currentIndex) = videoPlaybackWindow(items, current)
    val candidates = if (source.requiresPlaybackPreparation) listOf(current) else window
    val currentKey = videoPlaybackIdentityKey(current.libraryId, current.id)
    val entries = candidates.mapNotNull { item ->
        // A chosen version names one of the versions the source lists, so the source resolves that one. It is only ever
        // applied to the title it was chosen for: the rest of a season keeps the server's own ranking.
        val chosen = if (item.id == current.id) version?.takeIf(String::isNotBlank) else null
        val prepared = source.preparePlayback(item, quality, chosen)
        // An entry without a URL plays nothing and cannot be decoded back out of the queue, so it is not queued.
        if (prepared.url.isBlank()) return@mapNotNull null
        VideoPlaybackEntry(
            libraryId = item.libraryId,
            itemId = item.id,
            title = item.displayTitle,
            revision = item.revision,
            url = prepared.url,
            fallbackUrl = prepared.fallbackUrl,
            positionMs = (item.resumeSeconds * 1_000).toLong().coerceAtLeast(0),
            durationSeconds = item.durationSeconds,
            subtitles = item.encodedVideoSubtitles(),
            progressRevision = item.progressRevision,
            finished = item.finished,
            // A Jellyfin entry plays with the headers its own URL's host expects; the player scopes them to that origin.
            authorization = prepared.headers,
            versions = encodeVideoPlaybackVersions(prepared.versions),
            fallbackAuthorization = prepared.fallbackHeaders,
        )
    }
    val index = entries.indexOfFirst { videoPlaybackIdentityKey(it.libraryId, it.itemId) == currentKey }
    return if (index < 0) VideoPlaybackQueue(emptyList(), 0) else VideoPlaybackQueue(entries, index)
}

internal fun VideoPlaybackQueue.startPositionMs(): Long = startOverrideMs ?: entries[currentIndex].let {
    if (it.finished) 0L else it.positionMs
}

internal fun videoPlaybackIdentityKey(libraryId: String, itemId: String): String =
    "${libraryId.length}:$libraryId${itemId.length}:$itemId"

/**
 * The versions one entry may be played as, as a JSON array.
 *
 * Empty stays empty rather than `[]` so an entry from a source that lists nothing keeps decoding to an empty list and
 * adds no bytes to the queue a player decodes before its first frame.
 */
internal fun encodeVideoPlaybackVersions(versions: List<VideoPlaybackVersion>): String {
    if (versions.isEmpty()) return ""
    return JSONArray().apply {
        versions.forEach { version ->
            put(JSONObject()
                .put("id", version.id).put("label", version.label).put("height", version.height)
                .put("size", version.sizeBytes)
                .apply {
                    // Every optional fact is left out when it is empty, so a plain version costs three keys and a rich
                    // one carries what a chooser needs to draw it without the server.
                    if (version.details.isNotEmpty()) {
                        put("details", JSONArray().apply { version.details.forEach { put(it) } })
                    }
                    if (version.notice.isNotBlank()) put("notice", version.notice)
                    version.cached?.let { put("cached", it) }
                    if (version.url.isNotBlank()) put("url", version.url)
                    if (version.fallbackUrl.isNotBlank()) put("fallback", version.fallbackUrl)
                    if (version.headers.isNotEmpty()) {
                        put("auth", JSONObject().apply { version.headers.forEach { (name, value) -> put(name, value) } })
                    }
                    if (version.fallbackHeaders.isNotEmpty()) {
                        put("fallback_auth", JSONObject().apply { version.fallbackHeaders.forEach { (name, value) -> put(name, value) } })
                    }
                })
        }
    }.toString()
}

/** Reads back what [encodeVideoPlaybackVersions] wrote; a row that is neither a version nor a notice is dropped. */
internal fun decodeVideoPlaybackVersions(encoded: String): List<VideoPlaybackVersion> {
    if (encoded.isBlank()) return emptyList()
    val values = runCatching { JSONArray(encoded) }.getOrNull() ?: return emptyList()
    return List(values.length()) { index -> values.optJSONObject(index) }
        .mapNotNull { value ->
            val id = value?.optString("id").orEmpty().take(512)
            val notice = value?.optString("notice").orEmpty().take(240)
            if (id.isBlank() && notice.isBlank()) return@mapNotNull null
            VideoPlaybackVersion(
                id = id,
                label = value.optString("label").take(240),
                height = value.optInt("height").coerceAtLeast(0),
                sizeBytes = value.optLong("size").coerceAtLeast(0),
                details = readVideoPlaybackVersionDetails(value.optJSONArray("details")),
                notice = notice,
                url = value.optString("url").take(4 * 1024),
                fallbackUrl = value.optString("fallback").take(4 * 1024),
                headers = readVideoPlaybackAuthorization(value.optJSONObject("auth")),
                fallbackHeaders = readVideoPlaybackAuthorization(value.optJSONObject("fallback_auth")),
                cached = if (value.has("cached")) value.optBoolean("cached") else null,
            )
        }
}

/** At most four short detail lines, each one a label a row can show without scrolling sideways. */
private fun readVideoPlaybackVersionDetails(values: JSONArray?): List<String> {
    if (values == null) return emptyList()
    return List(values.length()) { index -> values.optString(index).trim().take(120) }
        .filter { it.isNotBlank() }
        .take(4)
}

internal fun videoPlaybackWindow(items: List<VideoItem>, current: VideoItem, maximumEntries: Int = 50): Pair<List<VideoItem>, Int> {
    val playable = if (current.show.isBlank()) listOf(current) else items.filter { it.playable && it.show == current.show }
        .ifEmpty { listOf(current) }
    val currentIndex = playable.indexOfFirst { it.libraryId == current.libraryId && it.id == current.id }.takeIf { it >= 0 } ?: return listOf(current) to 0
    val boundedMaximum = maximumEntries.coerceAtLeast(1)
    val start = (currentIndex - 5).coerceAtLeast(0).coerceAtMost((playable.size - boundedMaximum).coerceAtLeast(0))
    val window = playable.subList(start, (start + boundedMaximum).coerceAtMost(playable.size))
    return window to (currentIndex - start)
}

internal fun encodeVideoPlaybackQueue(queue: VideoPlaybackQueue): String = JSONObject()
    .put("current", queue.currentIndex)
    .put("entries", JSONArray().apply {
        queue.entries.forEach { entry -> put(JSONObject()
            .put("library", entry.libraryId).put("item", entry.itemId).put("title", entry.title).put("revision", entry.revision)
            .put("progress_revision", entry.progressRevision).put("finished", entry.finished)
            .put("url", entry.url).put("fallback", entry.fallbackUrl).put("position_ms", entry.positionMs)
            .put("duration_seconds", entry.durationSeconds).put("subtitles", entry.subtitles)
            .put("versions", entry.versions)
            .put("auth", JSONObject().apply { entry.authorization.forEach { (name, value) -> put(name, value) } })
            .put("fallback_auth", JSONObject().apply { entry.fallbackAuthorization.forEach { (name, value) -> put(name, value) } })) }
    }).toString()

internal fun decodeVideoPlaybackQueue(encoded: String, maximumBytes: Int = 256 * 1024, maximumEntries: Int = 50): VideoPlaybackQueue? {
    if (encoded.isBlank() || encoded.toByteArray().size > maximumBytes) return null
    return runCatching {
        val root = JSONObject(encoded)
        val values = root.getJSONArray("entries")
        if (values.length() !in 1..maximumEntries) return null
        val entries = List(values.length()) { index -> values.getJSONObject(index).let { value ->
            VideoPlaybackEntry(
                libraryId = value.getString("library").take(160), itemId = value.getString("item").take(512),
                title = value.optString("title").take(240), revision = value.optString("revision").take(160), url = value.getString("url"), fallbackUrl = value.optString("fallback"),
                positionMs = value.optLong("position_ms").coerceAtLeast(0),
                durationSeconds = value.optDouble("duration_seconds").takeIf(Double::isFinite)?.coerceAtLeast(0.0) ?: 0.0,
                subtitles = value.optString("subtitles").take(32 * 1024),
                progressRevision = value.optLong("progress_revision").coerceAtLeast(0),
                finished = value.optBoolean("finished"),
                authorization = readVideoPlaybackAuthorization(value.optJSONObject("auth")),
                versions = value.optString("versions").take(64 * 1024),
                fallbackAuthorization = readVideoPlaybackAuthorization(value.optJSONObject("fallback_auth")),
            ).also { require(it.libraryId.isNotBlank() && it.itemId.isNotBlank() && it.url.isNotBlank()) }
        } }
        VideoPlaybackQueue(entries, root.optInt("current").coerceIn(entries.indices))
    }.getOrNull()
}

/** At most four headers, each a name and a value a request can actually carry. */
private fun readVideoPlaybackAuthorization(json: JSONObject?): Map<String, String> {
    if (json == null) return emptyMap()
    val headers = LinkedHashMap<String, String>()
    for (name in json.keys()) {
        if (headers.size == 4) break
        val value = json.optString(name)
        if (name.isBlank() || name.length > 64 || value.isEmpty() || value.length > 2_048) continue
        if (name.any { it == '\n' || it == '\r' || it == ':' } || value.any { it == '\n' || it == '\r' }) continue
        headers[name] = value
    }
    return headers
}

/** `scheme://host:port`, the unit a header is allowed to travel within. */
internal fun videoPlaybackOrigin(url: String): String? = runCatching {
    val uri = java.net.URI(url)
    val host = uri.host?.lowercase() ?: return null
    val scheme = uri.scheme?.lowercase() ?: return null
    val port = if (uri.port > 0) uri.port else if (scheme == "https") 443 else 80
    "$scheme://$host:$port"
}.getOrNull()

/**
 * Every entry's headers, keyed by the origin they belong to.
 *
 * One player instance plays a whole queue, and a queue never mixes origins inside one entry: this is what keeps a
 * Jellyfin token off a Mochil request and vice versa. An entry's own headers go to [VideoPlaybackEntry.url]'s origin
 * and its fallback headers to [VideoPlaybackEntry.fallbackUrl]'s origin, so a server-origin transcode retry still
 * authenticates. An entry whose URL cannot be parsed contributes nothing for that link.
 */
internal fun videoPlaybackHeadersByOrigin(entries: List<VideoPlaybackEntry>): Map<String, Map<String, String>> {
    val scoped = LinkedHashMap<String, MutableMap<String, String>>()
    fun add(url: String, headers: Map<String, String>) {
        if (headers.isEmpty()) return
        val origin = videoPlaybackOrigin(url) ?: return
        scoped.getOrPut(origin) { LinkedHashMap() }.putAll(headers)
    }
    for (entry in entries) {
        add(entry.fallbackUrl, entry.fallbackAuthorization)
        add(entry.url, entry.authorization)
    }
    return scoped
}
