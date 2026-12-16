package net.kdhmedia.mochil.jellyfin

import net.kdhmedia.mochil.video.source.VideoPlaybackPreparation
import net.kdhmedia.mochil.video.source.VideoPlaybackVersion
import java.util.Locale
import net.kdhmedia.mochil.video.videoPlaybackOrigin
import org.json.JSONArray
import org.json.JSONObject

/**
 * What a server says about playing one title, and how that becomes a stream.
 *
 * The server resolves versions inside `PlaybackInfo` and keeps them in a memo: its stream endpoint answers
 * `404 No playable stream` for a title nothing has asked about yet, and it hides a debrid source that needs request
 * headers unless the request asked for them. So this call is not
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
    /** What the server's own extension says about this copy, which is what tells two of them apart in a chooser. */
    val facts: JellyfinSourceFacts = JellyfinSourceFacts(),
) {
    val playable: Boolean get() = !notice && (path.isNotBlank() || id.isNotBlank())

    /** What a version chooser calls this one. */
    val label: String get() = name.ifBlank { container.ifBlank { "Video" } }
}

/**
 * The `aiostreams` extension object a server attaches to each source, reduced to what a person choosing a version
 * reads.
 *
 * Every field is optional in practice: an aggregator that knows nothing about a release sends the object with its
 * arrays empty, and a row built from it then shows fewer lines rather than empty separators. [notice] is the server's
 * sentence on a row that is not a copy of the title at all.
 */
internal data class JellyfinSourceFacts(
    val resolution: String = "",
    val quality: String = "",
    val visualTags: List<String> = emptyList(),
    val audioTags: List<String> = emptyList(),
    val audioChannels: List<String> = emptyList(),
    val languages: List<String> = emptyList(),
    val subtitleLanguages: List<String> = emptyList(),
    val releaseGroup: String = "",
    val indexer: String = "",
    val service: String = "",
    val notice: String = "",
    /** Whether the debrid service already holds the file (so it plays at once); null when the server did not say. */
    val cached: Boolean? = null,
)

/**
 * The request body a server reads its playback flags from — the only place it reads them.
 *
 * `EnableRequiredHttpHeaders` is what makes a debrid source needing request headers playable at all; without it the
 * reply is `NoCompatibleStream` and no version plays. `IsPlayback` asks for the resolved list rather than the stubs an
 * item page lists. `SkipSubtitles` keeps a play from waiting on a subtitle search. [maxBitrateKbps] is the quality
 * ceiling the user set, and is left out when they asked for the file as it is.
 *
 * [allVersions] sets `AllVersions`, which lifts the server's limit on how many versions one reply lists. Only the
 * chooser asks for it: playing a title needs one version, and every row of the list carries a link and headers.
 */
internal fun jellyfinPlaybackInfoBody(maxBitrateKbps: Int? = null, allVersions: Boolean = false): String = JSONObject()
    .put("EnableRequiredHttpHeaders", true)
    .put("IsPlayback", true)
    .put("SkipSubtitles", true)
    .apply { maxBitrateKbps?.takeIf { it > 0 }?.let { put("MaxStreamingBitrate", it) } }
    .apply { if (allVersions) put("AllVersions", true) }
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
        facts = jellyfinSourceFacts(value),
    )
}

/**
 * The `aiostreams` extension, read defensively: every field may be missing, and a value the server sent as something
 * other than a string or an array of strings contributes nothing.
 */
private fun jellyfinSourceFacts(value: JSONObject): JellyfinSourceFacts {
    val extension = value.optJSONObject("aiostreams") ?: return JellyfinSourceFacts()
    return JellyfinSourceFacts(
        resolution = extension.optString("resolution").trim().take(24),
        quality = extension.optString("quality").trim().take(24),
        visualTags = jellyfinTextList(extension.optJSONArray("visualTags")),
        audioTags = jellyfinTextList(extension.optJSONArray("audioTags")),
        audioChannels = jellyfinTextList(extension.optJSONArray("audioChannels")),
        languages = jellyfinTextList(extension.optJSONArray("languages")),
        subtitleLanguages = jellyfinSubtitleLanguages(value.optJSONArray("MediaStreams")),
        releaseGroup = extension.optString("releaseGroup").trim().take(40),
        indexer = extension.optString("indexer").trim().take(40),
        service = extension.optString("service").trim().take(40),
        notice = extension.optString("notice").trim().take(240),
        cached = if (extension.isNull("cached")) null else extension.optBoolean("cached"),
    )
}

/** At most four short labels from one array, each one a token a row can show. */
private fun jellyfinTextList(values: JSONArray?): List<String> {
    if (values == null) return emptyList()
    val labels = LinkedHashSet<String>()
    for (index in 0 until values.length()) {
        val label = values.optString(index).trim().take(24)
        if (label.isNotBlank() && labels.size < 4) labels.add(label)
    }
    return labels.toList()
}

/** The languages this version carries subtitles in, uppercased so `eng` and `en` both read as a code. */
private fun jellyfinSubtitleLanguages(values: JSONArray?): List<String> {
    if (values == null) return emptyList()
    val languages = LinkedHashSet<String>()
    for (index in 0 until values.length()) {
        val stream = values.optJSONObject(index) ?: continue
        if (!stream.optString("Type").equals("Subtitle", ignoreCase = true)) continue
        val language = stream.optString("Language").trim().uppercase().take(8)
        if (language.isNotBlank() && languages.size < 4) languages.add(language)
    }
    return languages.toList()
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
    val url = jellyfinVersionUrl(info, itemId, base, source)
    val fallbackUrl = jellyfinAbsoluteUrl(base, source.transcodingUrl)
    return VideoPlaybackPreparation(
        url = url,
        fallbackUrl = fallbackUrl,
        headers = jellyfinVersionHeaders(base, authorization, source, url),
        fallbackHeaders = jellyfinVersionHeaders(base, authorization, source, fallbackUrl),
        versions = jellyfinVersionRows(info, itemId, base, authorization),
    )
}

/**
 * Every row a version chooser shows for this reply, in the order the server sent them.
 *
 * That order is the user's own formatter ranking, so it is kept exactly: sorting by size or bitrate would override the
 * one thing the server was asked to decide. Notice rows are kept as rows too — they are how the server says it found
 * nothing, and dropping them would leave an empty list with no sentence. A reply with no rows at all still gets one,
 * because a chooser with nothing in it and no text explains nothing.
 */
internal fun jellyfinVersionRows(
    info: JellyfinPlaybackInfo,
    itemId: String,
    base: String,
    authorization: Map<String, String>,
): List<VideoPlaybackVersion> {
    val rows = info.mediaSources.mapNotNull { jellyfinVersionRow(info, itemId, base, authorization, it) }
    if (rows.isNotEmpty()) return rows
    val message = jellyfinNoStreamMessage(info)
    return listOf(VideoPlaybackVersion(id = "", label = message, notice = message))
}

private fun jellyfinVersionRow(
    info: JellyfinPlaybackInfo,
    itemId: String,
    base: String,
    authorization: Map<String, String>,
    source: JellyfinMediaSource,
): VideoPlaybackVersion? {
    if (!source.playable) {
        val text = listOf(source.facts.notice, source.name, source.container).firstOrNull { it.isNotBlank() }
            ?: return null
        return VideoPlaybackVersion(id = source.id, label = text, notice = text)
    }
    val url = jellyfinVersionUrl(info, itemId, base, source)
    val fallbackUrl = jellyfinAbsoluteUrl(base, source.transcodingUrl)
    return VideoPlaybackVersion(
        id = source.id,
        label = source.label,
        height = source.height,
        sizeBytes = source.sizeBytes,
        details = jellyfinVersionDetails(source),
        cached = source.facts.cached,
        url = url,
        fallbackUrl = fallbackUrl,
        headers = jellyfinVersionHeaders(base, authorization, source, url),
        fallbackHeaders = jellyfinVersionHeaders(base, authorization, source, fallbackUrl),
    )
}

/**
 * The link one version plays: its own path resolved against the server when the server wrote it relative, else the
 * stream endpoint named by its id and this play session.
 */
private fun jellyfinVersionUrl(
    info: JellyfinPlaybackInfo,
    itemId: String,
    base: String,
    source: JellyfinMediaSource,
): String = jellyfinAbsoluteUrl(base, source.path).ifBlank { jellyfinStreamUrl(base, itemId, source.id, info.playSessionId) }

/**
 * What [url]'s own host may receive: the required headers for the host that version's path points at, and the
 * server's authorization only on the server's own origin. A debrid link falling back to the server's transcode gets
 * the server token there and never the debrid key.
 */
private fun jellyfinVersionHeaders(
    base: String,
    authorization: Map<String, String>,
    source: JellyfinMediaSource,
    url: String,
): Map<String, String> {
    if (url.isBlank()) return emptyMap()
    val headers = LinkedHashMap<String, String>()
    val baseOrigin = videoPlaybackOrigin(jellyfinBase(base))
    val urlOrigin = videoPlaybackOrigin(url)
    val pathOrigin = if (source.path.isBlank()) baseOrigin else videoPlaybackOrigin(jellyfinAbsoluteUrl(base, source.path))
    if (urlOrigin != null && urlOrigin == pathOrigin) headers.putAll(source.requiredHttpHeaders)
    if (urlOrigin != null && urlOrigin == baseOrigin) headers.putAll(authorization)
    return headers
}

/**
 * What tells two versions apart, one line per kind of fact, in the order a person decides by: picture, sound, subtitles,
 * size, and where the release came from. A missing kind is a missing line — never an empty separator or raw JSON.
 */
private fun jellyfinVersionDetails(source: JellyfinMediaSource): List<String> {
    val facts = source.facts
    val picture = buildList {
        add(facts.resolution.ifBlank { if (source.height > 0) "${source.height}p" else "" })
        add(facts.quality)
        addAll(facts.visualTags)
    }
    val sound = buildList {
        addAll(facts.audioTags)
        addAll(facts.audioChannels)
        addAll(facts.languages)
    }
    val subtitles = if (facts.subtitleLanguages.isEmpty()) "" else
        "Subtitles " + facts.subtitleLanguages.joinToString(", ")
    val size = buildList {
        if (source.sizeBytes > 0) add(jellyfinByteLabel(source.sizeBytes))
        if (source.bitrate > 0) add(String.format(Locale.US, "%.1f Mb/s", source.bitrate / 1_000_000.0))
    }
    val origin = listOf(facts.indexer, facts.service, facts.releaseGroup)
    return listOf(
        picture.joinLabels(),
        sound.joinLabels(),
        subtitles,
        size.joinToString(" · "),
        origin.joinLabels(),
    ).filter { it.isNotBlank() }
}

/** A row's labels on one line, with the empty ones dropped so a missing fact leaves no dangling separator. */
private fun List<String>.joinLabels(): String = filter { it.isNotBlank() }.joinToString(" · ")

private fun jellyfinByteLabel(bytes: Long): String = when {
    bytes >= 1L shl 30 -> String.format(Locale.US, "%.1f GB", bytes / 1_073_741_824.0)
    bytes >= 1L shl 20 -> String.format(Locale.US, "%.0f MB", bytes / 1_048_576.0)
    else -> String.format(Locale.US, "%.0f KB", bytes / 1024.0)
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
