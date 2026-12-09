package net.kdhmedia.mochil.video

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
)

internal data class VideoPlaybackQueue(val entries: List<VideoPlaybackEntry>, val currentIndex: Int, val startOverrideMs: Long? = null)

internal fun VideoPlaybackQueue.startPositionMs(): Long = startOverrideMs ?: entries[currentIndex].let {
    if (it.finished) 0L else it.positionMs
}

internal fun videoPlaybackIdentityKey(libraryId: String, itemId: String): String =
    "${libraryId.length}:$libraryId${itemId.length}:$itemId"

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
            .put("auth", JSONObject().apply { entry.authorization.forEach { (name, value) -> put(name, value) } })) }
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
 * Jellyfin token off a Mochil request and vice versa. An entry whose URL cannot be parsed contributes nothing.
 */
internal fun videoPlaybackHeadersByOrigin(entries: List<VideoPlaybackEntry>): Map<String, Map<String, String>> {
    val scoped = LinkedHashMap<String, MutableMap<String, String>>()
    for (entry in entries) {
        if (entry.authorization.isEmpty()) continue
        val origin = videoPlaybackOrigin(entry.url) ?: continue
        scoped.getOrPut(origin) { LinkedHashMap() }.putAll(entry.authorization)
    }
    return scoped
}
