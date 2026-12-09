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
            jellyfinItemsUrl(base, connection.userId, viewId(libraryId), "Movie", query, offset)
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

    /** One file, streamed as-is: a home server on the LAN does not need to transcode for this phone. */
    override fun streamUrl(item: VideoItem, quality: PlaybackQuality): String = item.streamPath.ifBlank { jellyfinStreamUrl(base, item.id) }

    /**
     * The transcode the player retries with when the file as it is does not play: HEVC in MKV, AC3 audio, a subtitle
     * format the phone's decoder refuses. One retry, then the player's own recovery takes over.
     */
    override fun fallbackUrl(item: VideoItem, quality: PlaybackQuality): String =
        jellyfinHlsUrl(base, item.id, connection.deviceId, quality.jellyfinMaxBitrateKbps())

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
