package net.kdhmedia.mochil.jellyfin

import android.content.Context
import java.io.IOException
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
     * Nothing to do here: Jellyfin's resume list is the server's own and has no "dismiss". The item stays on the rail
     * until it is watched or the server prunes it, which is the behaviour its own clients have.
     */
    override fun dismissContinueWatching(item: VideoItem) = Unit

    override fun setWatched(item: VideoItem, watched: Boolean) {
        val url = "$base/Users/${connection.userId}/PlayedItems/${item.id}"
        val response = try {
            if (watched) transport.post(url, headers, "{}") else transport.delete(url, headers)
        } catch (failure: IOException) {
            throw JellyfinError.Unreachable(failure)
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

    /** A static stream has no second form to retry; the player's own recovery handles a stall. */
    override fun fallbackUrl(item: VideoItem, quality: PlaybackQuality): String = ""

    private fun viewId(libraryId: String): String = jellyfinViewId(libraryId) ?: throw JellyfinError.BadResponse()

    private fun read(url: String): JSONObject {
        val response = try {
            transport.get(url, headers)
        } catch (failure: IOException) {
            throw JellyfinError.Unreachable(failure)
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
) {
    private var cached: JellyfinVideoSource? = null

    fun sourceFor(key: String): VideoSource? {
        if (!key.startsWith(JELLYFIN_SOURCE_PREFIX)) return null
        val id = key.substring(JELLYFIN_SOURCE_PREFIX.length).substringBefore(':')
        if (id.isBlank()) return null
        val connection = runCatching { connections() }.getOrNull()?.firstOrNull { it.id == id } ?: return null
        cached?.let { if (it.connection == connection) return it }
        return runCatching { JellyfinVideoSource(connection, transport) }.getOrNull()?.also { cached = it }
    }
}

internal fun jellyfinVideoSources(context: Context, transport: JellyfinTransport = OkHttpJellyfinTransport()): JellyfinVideoSources =
    JellyfinVideoSources({ JellyfinConnectionStore(context.applicationContext).list() }, transport)
