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

    /**
     * The first [limit] films of a catalog, optionally narrowed by [query]: what one poster row on a browse page draws.
     *
     * A row is a taste of a catalog, not a page of its grid, so a source that can ask for fewer titles should; the
     * default asks for its ordinary first page and the caller trims it.
     */
    fun browseVideos(libraryId: String, limit: Int, query: String = ""): VideoPage<VideoItem> =
        videos(libraryId, query = query)

    /** The series counterpart of [browseVideos]. */
    fun browseShows(libraryId: String, limit: Int, query: String = ""): VideoPage<VideoShow> =
        shows(libraryId, query = query)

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

    /**
     * Whether a title can only be played after asking the server about it.
     *
     * The Mochil server answers from the item alone, so a whole season is queued at once and autoplays. A source that
     * has to name a media source and a play session per title cannot: its queue is prepared title by title, and the
     * first title it cannot prepare ends the queue (see `videoPlaybackQueue`).
     */
    val requiresPlaybackPreparation: Boolean get() = false

    /**
     * The URL the player opens for [item], asking the server first when it needs to.
     *
     * Runs network I/O on a source whose [requiresPlaybackPreparation] is true: call it off the main thread. Throws
     * the source's own error, with its own sentence, when the title cannot be played.
     */
    fun preparePlayback(item: VideoItem, quality: PlaybackQuality, version: String? = null): VideoPlaybackPreparation =
        VideoPlaybackPreparation(
            url = streamUrl(item, quality),
            fallbackUrl = fallbackUrl(item, quality),
            headers = playbackHeaders(item),
        )

    /**
     * Every version of [item] the server will list, for the chooser. Unlike [preparePlayback] this asks past the
     * server's own limit on how many a reply carries; a source with one stream per title answers with that one.
     * Runs network I/O on a source whose [requiresPlaybackPreparation] is true: call it off the main thread.
     */
    fun listVersions(item: VideoItem, quality: PlaybackQuality): List<VideoPlaybackVersion> =
        preparePlayback(item, quality, null).versions
}

/**
 * One version of a title as its server lists it: what a chooser offers and what `preparePlayback` may name.
 *
 * [details] holds the facts a chooser shows beside the label, already formatted as lines in the order that tells two
 * copies apart — picture, audio, size, where it came from. A version whose server said nothing about its audio simply
 * has fewer lines; a chooser never shows an empty one. [notice] is the server's own sentence on a row that is not a
 * version at all ("nothing found"), which is shown and never chosen.
 *
 * [url] is the link this exact version plays, so picking another one never asks the server a second time; blank means
 * the source has no link of its own for it. [headers] are the ones that link's host may receive, and they are scoped to
 * its origin by the player like every other entry's.
 */
data class VideoPlaybackVersion(
    val id: String,
    val label: String,
    val height: Int = 0,
    val sizeBytes: Long = 0,
    val details: List<String> = emptyList(),
    val notice: String = "",
    val url: String = "",
    val fallbackUrl: String = "",
    val headers: Map<String, String> = emptyMap(),
    /** Headers the fallback link's host may receive when it is on another origin than [url]. */
    val fallbackHeaders: Map<String, String> = emptyMap(),
    /** Whether the service behind this copy already holds it, so it starts at once; null when the source cannot say. */
    val cached: Boolean? = null,
) {
    /** Whether this row can be played. A notice is a sentence, not a copy of the title. */
    val playable: Boolean get() = notice.isBlank() && id.isNotBlank()
}

/**
 * What the player opens for one title: the URL, the URL to retry once when it fails, the headers that URL's host may
 * receive, and every version the server offered for the chooser to show.
 */
internal data class VideoPlaybackPreparation(
    val url: String,
    val fallbackUrl: String = "",
    val headers: Map<String, String> = emptyMap(),
    val fallbackHeaders: Map<String, String> = emptyMap(),
    val versions: List<VideoPlaybackVersion> = emptyList(),
)

internal const val MOCHIL_SOURCE_KEY = "mochil"
internal const val JELLYFIN_SOURCE_PREFIX = "jellyfin:"

/**
 * Which source answers for [libraryId].
 *
 * A Jellyfin library is `jellyfin:{connectionId}:{viewId}`; a whole connection is `jellyfin:{connectionId}`.
 * Everything else — a server library, a saved shelf, an empty id — is the Mochil source. An id that names no
 * connection at all (`jellyfin:`, `jellyfin::view`) is not a source of its own: it resolves to `mochil`, where it
 * fails as an unknown library instead of pretending to be a connection that cannot exist.
 */
internal fun videoSourceKeyFor(libraryId: String): String {
    if (!libraryId.startsWith(JELLYFIN_SOURCE_PREFIX)) return MOCHIL_SOURCE_KEY
    val rest = libraryId.substring(JELLYFIN_SOURCE_PREFIX.length)
    if (rest.isEmpty()) return MOCHIL_SOURCE_KEY
    val separator = rest.indexOf(':')
    // No second segment: a whole connection (`jellyfin:{connectionId}`), which is a Jellyfin source in its own right.
    // The browse page opens with this id, so resolving it to a real source is what gives it artwork, its auth header
    // and its version chooser.
    if (separator < 0) return JELLYFIN_SOURCE_PREFIX + rest
    if (separator == 0 || separator == rest.length - 1) return MOCHIL_SOURCE_KEY
    return JELLYFIN_SOURCE_PREFIX + rest.substring(0, separator)
}
