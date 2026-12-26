package net.kdhmedia.mochil.video

import android.app.Application
import android.content.Intent
import kotlinx.coroutines.CancellationException
import net.kdhmedia.mochil.playback.PlaybackQuality
import net.kdhmedia.mochil.video.source.VideoSource

/**
 * The queue for one title, asking for the version the person chose — or, when none was named, the one they chose last
 * time while the server still lists it.
 *
 * A remembered version that has since disappeared (the title was re-resolved and its sources changed) is dropped and
 * the title plays the way the server ranks it now, rather than failing on a choice that no longer exists.
 */
internal fun VideoViewModel.preparedQueue(
    items: List<VideoItem>,
    item: VideoItem,
    source: VideoSource,
    quality: PlaybackQuality,
    version: String?,
): VideoPlaybackQueue {
    val remembered = version ?: versionChoices.remembered(item.libraryId, item.id)
    if (remembered == null) return videoPlaybackQueue(items, item, source, quality)
    return try {
        videoPlaybackQueue(items, item, source, quality, remembered)
    } catch (unplayable: Throwable) {
        if (unplayable is CancellationException || version != null) throw unplayable
        versionChoices.forget(item.libraryId, item.id)
        videoPlaybackQueue(items, item, source, quality)
    }
}

/** Starts the player for the entry a queue says is current; a queue with nothing playable opens no player. */
internal fun VideoViewModel.startPlayer(item: VideoItem, queue: VideoPlaybackQueue) {
    val entry = queue.entries.getOrNull(queue.currentIndex) ?: return
    val intent = Intent(getApplication(), VideoPlayerActivity::class.java).apply {
        putExtra(VideoPlayerActivity.EXTRA_LIBRARY_ID, item.libraryId)
        putExtra(VideoPlayerActivity.EXTRA_ITEM_ID, item.id)
        putExtra(VideoPlayerActivity.EXTRA_TITLE, item.displayTitle)
        putExtra(VideoPlayerActivity.EXTRA_URL, entry.url)
        if (entry.fallbackUrl.isNotBlank()) putExtra(VideoPlayerActivity.EXTRA_FALLBACK_URL, entry.fallbackUrl)
        putExtra(VideoPlayerActivity.EXTRA_POSITION_MS, (item.resumeSeconds * 1_000).toLong())
        putExtra(VideoPlayerActivity.EXTRA_REVISION, item.revision)
        putExtra(VideoPlayerActivity.EXTRA_PROGRESS_REVISION, item.progressRevision)
        putExtra(VideoPlayerActivity.EXTRA_FINISHED, item.finished)
        putExtra(VideoPlayerActivity.EXTRA_DURATION_SECONDS, item.durationSeconds)
        putExtra(VideoPlayerActivity.EXTRA_SUBTITLES, item.encodedVideoSubtitles())
        putExtra(VideoPlayerActivity.EXTRA_QUEUE, encodeVideoPlaybackQueue(queue))
        addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
    }
    getApplication<Application>().startActivity(intent)
}
