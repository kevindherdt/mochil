package net.kdhmedia.mochil.video

internal data class VideoNextPage(
    val shows: VideoPage<VideoShow> = VideoPage(emptyList(), null),
    val items: VideoPage<VideoItem> = VideoPage(emptyList(), null),
    val watching: List<VideoItem> = emptyList(),
)

internal fun VideoItem.withWatched(watched: Boolean) = copy(
    resumeSeconds = if (watched) durationSeconds else 0.0,
    finished = watched,
    dismissed = false,
)

internal fun videoWatchedDelta(previous: Boolean, watched: Boolean): Int = when {
    watched && !previous -> 1
    !watched && previous -> -1
    else -> 0
}
