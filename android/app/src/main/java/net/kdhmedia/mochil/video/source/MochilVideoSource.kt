package net.kdhmedia.mochil.video.source

import net.kdhmedia.mochil.auth.DeviceCredential
import net.kdhmedia.mochil.playback.PlaybackQuality
import net.kdhmedia.mochil.video.VideoClient
import net.kdhmedia.mochil.video.VideoItem
import net.kdhmedia.mochil.video.VideoPage
import net.kdhmedia.mochil.video.VideoShow
import net.kdhmedia.mochil.video.VideoTitleDetails

/** What a library's first screen offers, from the server's continue-watching list. */
internal const val CONTINUE_WATCHING_LIMIT = 12

/**
 * The Mochil server behind [VideoSource]. Every method is the call `VideoViewModel` used to make directly, with the
 * credential it used to hold: the seam must not change a path, a page size or an error string.
 */
internal class MochilVideoSource(
    val saved: DeviceCredential,
    private val client: VideoClient = VideoClient(),
) : VideoSource {
    override val key: String = MOCHIL_SOURCE_KEY

    override fun videos(libraryId: String, show: VideoShow?, season: Int?, query: String, offset: Int): VideoPage<VideoItem> =
        client.videos(saved, libraryId, show, season, query, offset)

    override fun shows(libraryId: String, query: String, offset: Int): VideoPage<VideoShow> =
        client.shows(saved, libraryId, query, offset)

    override fun details(libraryId: String, show: String?, itemId: String?): VideoTitleDetails =
        client.details(saved, libraryId, show, itemId)

    override fun continueWatching(libraryId: String): List<VideoItem> =
        videoContinueWatchingFor(client.continueWatching(saved), libraryId)

    override fun dismissContinueWatching(item: VideoItem) = client.dismissContinueWatching(saved, item)

    override fun setWatched(item: VideoItem, watched: Boolean) = client.setWatched(saved, item, watched)

    override fun artworkUrl(path: String): String = client.absolute(saved, path)

    override val artworkAuthorization: String = "Bearer ${saved.token}"

    override fun streamUrl(item: VideoItem, quality: PlaybackQuality): String =
        client.absolute(saved, if (quality == PlaybackQuality.Maximum) item.streamPath.ifBlank { item.hlsPath } else client.playbackPath(item.hlsPath, quality))

    override fun fallbackUrl(item: VideoItem, quality: PlaybackQuality): String =
        if (quality == PlaybackQuality.Maximum && item.streamPath.isNotBlank() && item.hlsPath.isNotBlank()) client.absolute(saved, item.hlsPath) else ""
}

/**
 * The server's resume list, narrowed to one library and to things that are worth resuming: started, not finished,
 * not dismissed, and playable. Order is the server's, which is newest first.
 */
internal fun videoContinueWatchingFor(items: List<VideoItem>, libraryId: String, limit: Int = CONTINUE_WATCHING_LIMIT): List<VideoItem> =
    items
        .filter { it.libraryId == libraryId && !it.dismissed && it.resumeSeconds > 0 && it.progressFraction < .95f && it.playable }
        .take(limit)
