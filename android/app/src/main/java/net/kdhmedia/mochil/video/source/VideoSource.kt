package net.kdhmedia.mochil.video.source

import net.kdhmedia.mochil.playback.PlaybackQuality
import net.kdhmedia.mochil.video.VideoItem
import net.kdhmedia.mochil.video.VideoPage
import net.kdhmedia.mochil.video.VideoShow
import net.kdhmedia.mochil.video.VideoTitleDetails

/**
 * One backend's video catalogue, as the video screens need it.
 *
 * The grid, the show page, the player and the progress reporter are written once, above this interface: a library
 * id decides which source answers, and nothing above here branches on which backend that source talks to
 * (`docs/ANDROID_STANDALONE_SOURCES.md`). `MochilVideoSource` speaks to a Mochil server; a second implementation
 * speaks to a Jellyfin server.
 */
internal interface VideoSource {
    /** `mochil`, or `jellyfin:{connectionId}`; the same key is derived from a library id by [videoSourceKeyFor]. */
    val key: String

    fun videos(libraryId: String, show: VideoShow? = null, season: Int? = null, query: String = "", offset: Int = 0): VideoPage<VideoItem>
    fun shows(libraryId: String, query: String = "", offset: Int = 0): VideoPage<VideoShow>
    fun details(libraryId: String, show: String?, itemId: String?): VideoTitleDetails

    /** What to offer on the library's first screen; already filtered to this library and this source's rules. */
    fun continueWatching(libraryId: String): List<VideoItem>
    fun dismissContinueWatching(item: VideoItem)
    fun setWatched(item: VideoItem, watched: Boolean)

    /** An absolute URL for [path], resolving whatever the source's items carry as artwork paths. */
    fun artworkUrl(path: String): String

    /** The header artwork requests need, or null when the artwork is open. Never a query parameter. */
    val artworkAuthorization: String?

    /** The URL the player opens for [item] at [quality]. */
    fun streamUrl(item: VideoItem, quality: PlaybackQuality): String

    /** The URL to retry once when [streamUrl] fails at the player, or empty when there is nothing better to try. */
    fun fallbackUrl(item: VideoItem, quality: PlaybackQuality): String

    /**
     * Headers the player must send to fetch this item's stream and subtitles.
     *
     * Empty for the Mochil server, whose stream is fetched with the device credential the player already holds. A
     * source that authenticates per connection returns them here, and the player scopes them to the item's origin.
     */
    fun playbackHeaders(item: VideoItem): Map<String, String> = emptyMap()
}

internal const val MOCHIL_SOURCE_KEY = "mochil"
internal const val JELLYFIN_SOURCE_PREFIX = "jellyfin:"

/**
 * Which source answers for [libraryId].
 *
 * A Jellyfin library is `jellyfin:{connectionId}:{viewId}`; everything else — a server library, a saved shelf, an
 * empty id — is the Mochil source. A malformed Jellyfin id (no connection, no view) is not a source of its own: it
 * resolves to `mochil`, where it fails as an unknown library instead of pretending to be a connection that cannot
 * exist.
 */
internal fun videoSourceKeyFor(libraryId: String): String {
    if (!libraryId.startsWith(JELLYFIN_SOURCE_PREFIX)) return MOCHIL_SOURCE_KEY
    val rest = libraryId.substring(JELLYFIN_SOURCE_PREFIX.length)
    val separator = rest.indexOf(':')
    if (separator <= 0 || separator == rest.length - 1) return MOCHIL_SOURCE_KEY
    return JELLYFIN_SOURCE_PREFIX + rest.substring(0, separator)
}
