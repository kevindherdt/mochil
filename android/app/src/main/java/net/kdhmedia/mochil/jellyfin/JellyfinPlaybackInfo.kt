package net.kdhmedia.mochil.jellyfin

import net.kdhmedia.mochil.video.source.VideoPlaybackPreparation
import net.kdhmedia.mochil.video.source.VideoPlaybackVersion
import net.kdhmedia.mochil.video.videoPlaybackOrigin
import org.json.JSONArray
import org.json.JSONObject

/**
 * What a server says about playing one title, and how that becomes a stream.
 *
 * AIOStreams resolves versions inside `PlaybackInfo` and keeps them in a memo: its stream endpoint answers
 * `404 No playable stream` for a title nothing has asked about yet, and it hides a debrid source that needs request
 * headers unless the request asked for them (`packages/server/src/routes/jellyfin/playback.ts`). So this call is not
 * an optimisation, it is the only way to get a URL that plays.
 *
 * Nothing here knows how to reach a server: the reply in, a playable target out, so every rule below is asserted
 * without a socket.
 */

/** Most request headers a version may carry: the player's queue carries no more, so more would be dropped silently. */
private const val MAX_PLAYBACK_HEADERS = 4

/**
 * One reply: the play session the versions belong to, the versions, and — when there is nothing to play — the
 * server's own reason.
 */
internal data class JellyfinPlaybackInfo(
    val playSessionId: String,
    val errorCode: String,
    val mediaSources: List<JellyfinMediaSource>,
) {
    /** The versions a person could be offered: a notice row says "nothing found", it is not a version. */
    val playableSources: List<JellyfinMediaSource> get() = mediaSources.filter { it.playable }

    /**
     * The version [wanted] names when the server still offers it, else the first that plays.
     *
     * Never a hard-coded first element: the whole list reaches the caller, because which version to play is a choice
     * the person watching makes.
     */
    fun source(wanted: String? = null): JellyfinMediaSource? =
        playableSources.firstOrNull { !wanted.isNullOrBlank() && it.id == wanted } ?: playableSources.firstOrNull()
}

/**
 * One version, as the server's `buildMediaSource()` describes it.
 *
 * [path] is the resolved link — a debrid host, or the server's own proxy — [id] names it in the play session, and
 * [requiredHttpHeaders] are what that link's own host expects. There is no `DirectStreamUrl` in this DTO: a version
 * with no path of its own is fetched from the server's stream endpoint, and only a server that named neither a path
 * nor an id has nothing to play.
 */
internal data class JellyfinMediaSource(
    val id: String,
    val name: String,
    val path: String,
    val container: String,
    val bitrate: Int,
    val sizeBytes: Long,
    val height: Int,
    val requiredHttpHeaders: Map<String, String>,
    val transcodingUrl: String,
    /**
     * A row the server shows instead of a file: `aiostreams.notice`, a path under `/notice`, or the `Placeholder` stub
     * that means "load versions".
     */
    val notice: Boolean,
) {
    val playable: Boolean get() = !notice && (path.isNotBlank() || id.isNotBlank())

    /** What a version chooser calls this one. */
    val label: String get() = name.ifBlank { container.ifBlank { "Video" } }
}

/**
 * The body AIOStreams reads its playback flags from — the only place it reads them.
 *
 * `EnableRequiredHttpHeaders` is what makes a debrid source needing request headers playable at all; without it the
 * reply is `NoCompatibleStream` and no version plays. `IsPlayback` asks for the resolved list rather than the stubs an
 * item page lists. `SkipSubtitles` keeps a play from waiting on a subtitle search. [maxBitrateKbps] is the quality
 * ceiling the user set, and is left out when they asked for the file as it is.
 */
internal fun jellyfinPlaybackInfoBody(maxBitrateKbps: Int? = null): String = JSONObject()
    .put("EnableRequiredHttpHeaders", true)
    .put("IsPlayback", true)
    .put("SkipSubtitles", true)
    .apply { maxBitrateKbps?.takeIf { it > 0 }?.let { put("MaxStreamingBitrate", it) } }
    .toString()

/**
 * Reads a `PlaybackInfo` reply.
 *
 * An error body is worth reading too: the server answers `404` with `ErrorCode: NotAllowed` and, when it found nothing
 * to play, `200` with `ErrorCode: NoCompatibleStream`, and the second is the sentence the user needs.
 */
internal fun jellyfinPlaybackInfo(body: String): JellyfinPlaybackInfo {
    val root = runCatching { JSONObject(body) }.getOrElse { throw JellyfinError.BadResponse() }
    val values = root.optJSONArray("MediaSources")
    val sources = if (values == null) emptyList() else List(values.length()) { index ->
        jellyfinMediaSource(values.optJSONObject(index))
    }
    return JellyfinPlaybackInfo(
        playSessionId = root.optString("PlaySessionId").trim().take(200),
        errorCode = root.optString("ErrorCode").trim().take(80),
        mediaSources = sources,
    )
}

private fun jellyfinMediaSource(value: JSONObject?): JellyfinMediaSource {
    if (value == null) return JellyfinMediaSource("", "", "", "", 0, 0L, 0, emptyMap(), "", notice = true)
    val path = value.optString("Path").trim()
    val type = value.optString("Type")
    return JellyfinMediaSource(
        id = value.optString("Id").trim().take(512),
        name = value.optString("Name").trim().take(240),
        path = path,
        container = value.optString("Container").trim().take(24),
        bitrate = value.optInt("Bitrate", 0).coerceAtLeast(0),
        sizeBytes = value.optLong("Size", 0L).coerceAtLeast(0L),
        height = jellyfinHeight(value.optJSONArray("MediaStreams")),
        requiredHttpHeaders = jellyfinRequiredHeaders(value.optJSONObject("RequiredHttpHeaders")),
        transcodingUrl = value.optString("TranscodingUrl").trim(),
        notice = jellyfinIsNotice(value, path) || type.equals("Placeholder", ignoreCase = true),
    )
}

/** A notice row: the server's "nothing found" line, whose path is its `/notice` page rather than a file. */
private fun jellyfinIsNotice(value: JSONObject, path: String): Boolean {
    val extension = value.optJSONObject("aiostreams")
    if (extension != null && extension.has("notice") && !extension.isNull("notice")) return true
    if (path.isBlank()) return false
    val plain = path.substringBefore('?')
    val uriPath = runCatching { java.net.URI(plain).path }.getOrNull().orEmpty()
    return uriPath.startsWith("/notice") || plain.startsWith("/notice")
}

/** The first video track's height, which is what a version chooser labels a 1080p copy by. */
private fun jellyfinHeight(streams: JSONArray?): Int {
    if (streams == null) return 0
    for (index in 0 until streams.length()) {
        val stream = streams.optJSONObject(index) ?: continue
        if (!stream.optString("Type").equals("Video", ignoreCase = true)) continue
        return stream.optInt("Height", 0).coerceAtLeast(0)
    }
    return 0
}

/** The headers a version's own host expects, filtered to values a request can actually carry. */
private fun jellyfinRequiredHeaders(json: JSONObject?): Map<String, String> {
    if (json == null) return emptyMap()
    val headers = LinkedHashMap<String, String>()
    for (name in json.keys()) {
        if (headers.size == MAX_PLAYBACK_HEADERS) break
        val value = json.optString(name)
        if (name.isBlank() || name.length > 64 || value.isEmpty() || value.length > 2_048) continue
        if (name.any { it == '\n' || it == '\r' || it == ':' }) continue
        if (value.any { it == '\n' || it == '\r' }) continue
        headers[name] = value
    }
    return headers
}

/**
 * The stream to open for one title, and the headers that may travel to its host.
 *
 * The server's token is the server's own: a version whose link resolves to a debrid host gets that link's
 * `RequiredHttpHeaders` and never `X-Emby-Authorization`, while a link on the server's origin (its own proxy) keeps the
 * token. [videoPlaybackOrigin] is the same unit the player scopes headers by, so what is decided here is what is sent.
 *
 * A version with no path of its own falls back to the server's stream endpoint, named by the version id and the play
 * session this reply created — never by the item id passed off as a media source id.
 */
internal fun jellyfinPlaybackPreparation(
    info: JellyfinPlaybackInfo,
    itemId: String,
    base: String,
    authorization: Map<String, String>,
    version: String? = null,
): VideoPlaybackPreparation {
    val source = info.source(version) ?: throw JellyfinError.NoCompatibleStream(jellyfinNoStreamMessage(info))
    val url = source.path.ifBlank { jellyfinStreamUrl(base, itemId, source.id, info.playSessionId) }
    val headers = LinkedHashMap(source.requiredHttpHeaders)
    if (videoPlaybackOrigin(url) == videoPlaybackOrigin(jellyfinBase(base))) headers.putAll(authorization)
    return VideoPlaybackPreparation(
        url = url,
        fallbackUrl = jellyfinAbsoluteUrl(base, source.transcodingUrl),
        headers = headers,
        versions = info.playableSources.map {
            VideoPlaybackVersion(id = it.id, label = it.label, height = it.height, sizeBytes = it.sizeBytes)
        },
    )
}

/** A link the server wrote relative to itself, made absolute; anything already absolute is left alone. */
internal fun jellyfinAbsoluteUrl(base: String, path: String): String = when {
    path.isBlank() -> ""
    path.startsWith("http://", true) || path.startsWith("https://", true) -> path
    else -> jellyfinBase(base).trimEnd('/') + "/" + path.trimStart('/')
}

/** Why nothing plays, in the server's own words when it gave a reason. */
internal fun jellyfinNoStreamMessage(info: JellyfinPlaybackInfo): String = when {
    info.errorCode.equals("NoCompatibleStream", ignoreCase = true) ->
        "The server found no compatible stream for this title."
    info.errorCode.isNotBlank() ->
        "The server could not play this title (${info.errorCode.take(60)})."
    else -> "The server found no compatible stream for this title."
}
