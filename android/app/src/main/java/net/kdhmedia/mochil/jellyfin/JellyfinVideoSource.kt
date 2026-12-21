package net.kdhmedia.mochil.jellyfin

import android.content.Context
import java.io.IOException
import java.util.concurrent.Executor
import net.kdhmedia.mochil.playback.PlaybackQuality
import net.kdhmedia.mochil.video.VideoItem
import net.kdhmedia.mochil.video.VideoPage
import net.kdhmedia.mochil.video.VideoShow
import net.kdhmedia.mochil.video.VideoTitleDetails
import net.kdhmedia.mochil.video.source.JELLYFIN_SOURCE_PREFIX
import net.kdhmedia.mochil.video.source.VideoPlaybackPreparation
import net.kdhmedia.mochil.video.source.VideoPlaybackVersion
import net.kdhmedia.mochil.video.source.VideoSource
import org.json.JSONObject

/**
 * A Jellyfin server, behind the same [VideoSource] the Mochil server sits behind.
 *
 * The grid, the show page, the player and the progress reporter were written once above that interface, so a Jellyfin
 * library gets them without a second copy: this class only turns view ids into URLs, URLs into payloads, and payloads
 * into the app's own models.
 *
 * The access token travels in [artworkAuthorization] for artwork and in the request header for everything else. It is
 * never a query parameter (`docs/ANDROID_STANDALONE_SOURCES.md`).
 */
/**
 * The ceiling a transcode runs under, derived from the quality the app already asks for.
 *
 * A phone on wifi plays what the file is; a capped quality slows a transcode instead of filling the buffer with
 * megabytes the user did not ask for.
 */
internal fun PlaybackQuality.jellyfinMaxBitrateKbps(): Int? = when (this) {
    PlaybackQuality.Maximum -> null
    PlaybackQuality.High -> 8_000
    PlaybackQuality.Medium -> 4_000
    PlaybackQuality.Low -> 1_500
}

internal class JellyfinVideoSource(
    internal val connection: JellyfinConnection,
    private val transport: JellyfinTransport,
) : VideoSource {

    private val base = jellyfinBase(connection.serverUrl)

    private val headers = mapOf(
        "X-Emby-Authorization" to jellyfinAuthorizationHeader(
            connection.deviceId,
            jellyfinClientVersion(),
            connection.accessToken,
        ),
        "Accept" to "application/json",
    )

    override val key: String = JELLYFIN_SOURCE_PREFIX + connection.id

    override val artworkAuthorization: String?
        get() = headers["X-Emby-Authorization"]

    override fun videos(
        libraryId: String,
        show: VideoShow?,
        season: Int?,
        query: String,
        offset: Int,
    ): VideoPage<VideoItem> {
        val url = if (show != null) {
            jellyfinEpisodesUrl(base, connection.userId, show.itemId, season, offset)
        } else {
            // `ParentId` is the catalog to browse, or the collection a grid was opened into: a Jellyfin `BoxSet` lists
            // its films through the same request, so a second level needs no second call shape.
            jellyfinItemsUrl(base, connection.userId, viewId(libraryId), JELLYFIN_ITEM_TYPES, query, offset)
        }
        val body = read(url)
        val items = jellyfinItems(body).map { jellyfinItem(it, connection, libraryId) }
        return VideoPage(items, jellyfinNextOffset(body.optInt("TotalRecordCount", 0), offset, items.size))
    }

    override fun shows(libraryId: String, query: String, offset: Int): VideoPage<VideoShow> {
        val url = jellyfinItemsUrl(base, connection.userId, viewId(libraryId), "Series", query, offset)
        val body = read(url)
        val shows = jellyfinItems(body).map { jellyfinShow(it, connection, libraryId) }
        return VideoPage(shows, jellyfinNextOffset(body.optInt("TotalRecordCount", 0), offset, shows.size))
    }

    override fun browseVideos(libraryId: String, limit: Int, query: String): VideoPage<VideoItem> {
        val body = read(jellyfinItemsUrl(base, connection.userId, viewId(libraryId), JELLYFIN_ITEM_TYPES, query, 0, limit))
        val items = jellyfinItems(body).map { jellyfinItem(it, connection, libraryId) }
        return VideoPage(items, jellyfinNextOffset(body.optInt("TotalRecordCount", 0), 0, items.size))
    }

    override fun browseShows(libraryId: String, limit: Int, query: String): VideoPage<VideoShow> {
        val body = read(jellyfinItemsUrl(base, connection.userId, viewId(libraryId), "Series", query, 0, limit))
        val shows = jellyfinItems(body).map { jellyfinShow(it, connection, libraryId) }
        return VideoPage(shows, jellyfinNextOffset(body.optInt("TotalRecordCount", 0), 0, shows.size))
    }

    override fun details(libraryId: String, show: String?, itemId: String?): VideoTitleDetails {
        val id = itemId ?: show ?: throw JellyfinError.BadResponse()
        return jellyfinDetails(read(jellyfinDetailsUrl(base, connection.userId, id)), connection)
    }

    override fun continueWatching(libraryId: String): List<VideoItem> =
        jellyfinItems(read(jellyfinResumeUrl(base, connection.userId, viewId(libraryId))))
            .map { jellyfinItem(it, connection, libraryId) }
            // Jellyfin keeps an item on its resume list until it is played; the last few percent are credits.
            .filter { it.resumeSeconds > 0 && it.resumeSeconds < it.durationSeconds * 0.95 }

    /**
     * Off the server's resume row, without marking it watched: the user is saying "not this one", not "I saw it".
     *
     * A failure is swallowed. The tile is already gone on this phone, and a report the server did not take is a worse
     * thing to interrupt a grid for than a tile that comes back.
     */
    override fun dismissContinueWatching(item: VideoItem) {
        runCatching {
            transport.post(jellyfinHideFromResumeUrl(base, connection.userId, item.id), headers, "{}")
        }
    }

    override fun setWatched(item: VideoItem, watched: Boolean) {
        val url = jellyfinPlayedUrl(base, connection.userId, item.id)
        val response = try {
            if (watched) transport.post(url, headers, "{}") else transport.delete(url, headers)
        } catch (failure: IOException) {
            throw JellyfinError.Unreachable(failure, connection.serverUrl)
        }
        when (response.code) {
            401, 403 -> throw JellyfinError.Auth("Jellyfin session expired — sign in again.")
            in 200..299 -> Unit
            else -> throw JellyfinError.BadResponse()
        }
    }

    override fun artworkUrl(path: String): String = when {
        path.isBlank() -> ""
        path.startsWith("http://", true) || path.startsWith("https://", true) -> path
        else -> "$base/${path.trimStart('/')}"
    }

    /**
     * Where this title sits on the server, for a grid: `playable` only needs a non-blank path.
     *
     * The URL that actually plays is resolved per title by [preparePlayback]; nothing opens this one, because this
     * server can only answer it after it has been asked which version to serve.
     */
    override fun streamUrl(item: VideoItem, quality: PlaybackQuality): String =
        item.streamPath.ifBlank { jellyfinStreamUrl(base, item.id) }

    /**
     * Nothing to retry blindly: a direct stream that fails is a failure.
     *
     * The one second URL this server can offer is a transcode, and it names it in the version it just described
     * (`TranscodingUrl`), which [preparePlayback] reads. The old `/master.m3u8` guess answered `501 Transcoding is not
     * available` here and spent a retry before the same error.
     */
    override fun fallbackUrl(item: VideoItem, quality: PlaybackQuality): String = ""

    /** This server names a version and a play session per title, so nothing is playable until it has been asked. */
    override val requiresPlaybackPreparation: Boolean = true

    /**
     * Asks the server which version to play, and returns the link for that version.
     *
     * One network round trip, so it runs off the main thread (`VideoViewModel.play`). [version] names one of the
     * `MediaSource`s a previous call listed; without it the server's first playable version plays.
     */
    override fun preparePlayback(
        item: VideoItem,
        quality: PlaybackQuality,
        version: String?,
    ): VideoPlaybackPreparation = jellyfinPlaybackPreparation(
        info = playbackInfo(item.id, quality, version),
        itemId = item.id,
        base = base,
        authorization = playbackHeaders(item),
        version = version,
    )

    /**
     * The chooser's list. It asks for every copy first (`AllVersions`), which makes the server search again
     * and can fail or come back empty where the plain request would have answered from the list it already holds. So
     * the plain request is the fallback — when the full one throws or has no playable copy — and the better of the two
     * wins: a full answer with fewer copies than the plain one is not an improvement. Only when both fail does the
     * person see the server's reason.
     */
    override fun listVersions(item: VideoItem, quality: PlaybackQuality): List<VideoPlaybackVersion> {
        val all = runCatching { versionRows(item, quality, allVersions = true) }
        val full = all.getOrNull()
        val plain = runCatching { versionRows(item, quality, allVersions = false) }
        val simple = plain.getOrNull()
        return when {
            full == null && simple == null -> throw all.exceptionOrNull() ?: plain.exceptionOrNull()!!
            full == null -> simple!!
            simple == null -> full
            else -> if (simple.count { it.playable } > full.count { it.playable }) simple else full
        }
    }

    private fun versionRows(item: VideoItem, quality: PlaybackQuality, allVersions: Boolean): List<VideoPlaybackVersion> =
        jellyfinPlaybackPreparation(
            info = playbackInfo(item.id, quality, null, allVersions = allVersions),
            itemId = item.id,
            base = base,
            authorization = playbackHeaders(item),
            version = null,
        ).versions

    /**
     * The reply that makes a title playable, or the sentence explaining why it is not.
     *
     * The body carries the flags the server reads for whether a header-gated debrid source is offered at all
     * (`jellyfinPlaybackInfoBody`). An error body is read too: `404 NotAllowed` and `NoCompatibleStream` both arrive as
     * a readable reason, and reading it is what keeps a specific failure from being reported as a generic one.
     */
    private fun playbackInfo(
        itemId: String,
        quality: PlaybackQuality,
        version: String?,
        allVersions: Boolean = false,
    ): JellyfinPlaybackInfo {
        val url = jellyfinPlaybackInfoUrl(base, itemId, version.orEmpty())
        val response = try {
            transport.post(url, headers, jellyfinPlaybackInfoBody(quality.jellyfinMaxBitrateKbps(), allVersions))
        } catch (failure: IOException) {
            throw JellyfinError.Unreachable(failure, connection.serverUrl)
        }
        val info = runCatching { jellyfinPlaybackInfo(response.body) }.getOrNull()
        return when (response.code) {
            401, 403 -> throw JellyfinError.Auth("Jellyfin session expired — sign in again.")
            in 200..299 -> info ?: throw JellyfinError.BadResponse()
            else -> throw JellyfinError.NoCompatibleStream(
                info?.takeIf { it.errorCode.isNotBlank() }?.let { jellyfinNoStreamMessage(it) }
                    ?: "The server refused to play this title (HTTP ${response.code}).",
            )
        }
    }

    /**
     * The token this connection streams with, and nothing else: the player scopes it to the server's own origin.
     *
     * `Accept` is left out on purpose — a request that asks for JSON is a request that gets an error page instead of a
     * byte range.
     */
    override fun playbackHeaders(item: VideoItem): Map<String, String> =
        mapOf("X-Emby-Authorization" to headers.getValue("X-Emby-Authorization"))

    private fun viewId(libraryId: String): String = jellyfinViewId(libraryId) ?: throw JellyfinError.BadResponse()

    private fun read(url: String): JSONObject {
        val response = try {
            transport.get(url, headers)
        } catch (failure: IOException) {
            throw JellyfinError.Unreachable(failure, connection.serverUrl)
        }
        return when (response.code) {
            401, 403 -> throw JellyfinError.Auth("Jellyfin session expired — sign in again.")
            in 200..299 -> runCatching { JSONObject(response.body) }.getOrElse { throw JellyfinError.BadResponse() }
            else -> throw JellyfinError.BadResponse()
        }
    }
}

/**
 * Which saved server answers for a `jellyfin:{connectionId}` key.
 *
 * The saved connection is read on every lookup rather than cached at sign-in: a token that was replaced, or a server
 * that was signed out, must take effect on the next page, not on the next app start. One source is kept while it still
 * matches the saved connection, so a page's several requests share its headers.
 */
internal class JellyfinVideoSources(
    private val connections: () -> List<JellyfinConnection>,
    private val transport: JellyfinTransport = OkHttpJellyfinTransport(),
    private val reports: Executor = progressReports(),
) {
    private var cached: JellyfinVideoSource? = null

    fun sourceFor(key: String): VideoSource? {
        val connection = connectionFor(key) ?: return null
        cached?.let { if (it.connection == connection) return it }
        return runCatching { JellyfinVideoSource(connection, transport) }.getOrNull()?.also { cached = it }
    }

    /** Where the player reports a title's position: the same connection, read fresh so a sign-out takes effect. */
    fun sinkFor(key: String): JellyfinProgressSink? {
        val connection = connectionFor(key) ?: return null
        return runCatching {
            JellyfinProgressSink(JellyfinSessionClient(connection, transport), reports = reports)
        }.getOrNull()
    }

    private fun connectionFor(key: String): JellyfinConnection? {
        if (!key.startsWith(JELLYFIN_SOURCE_PREFIX)) return null
        val id = key.substring(JELLYFIN_SOURCE_PREFIX.length).substringBefore(':')
        if (id.isBlank()) return null
        return runCatching { connections() }.getOrNull()?.firstOrNull { it.id == id }
    }
}

internal fun jellyfinVideoSources(context: Context, transport: JellyfinTransport = OkHttpJellyfinTransport()): JellyfinVideoSources =
    JellyfinVideoSources({ JellyfinConnectionStore(context.applicationContext).list() }, transport)
