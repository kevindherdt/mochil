package net.kdhmedia.mochil.video

import android.content.Intent
import net.kdhmedia.mochil.diagnostics.PerformanceDiagnostics
import net.kdhmedia.mochil.video.source.VideoPlaybackVersion

/**
 * Every row the player's chooser draws for [entry], notice rows included.
 *
 * The rows were encoded into the entry when its title was resolved, so opening the chooser inside the player costs no
 * round trip: the play session that produced these links is the one already playing, and asking again would resolve a
 * second link for the same title.
 */
internal fun videoEntryVersions(entry: VideoPlaybackEntry): List<VideoPlaybackVersion> =
    decodeVideoPlaybackVersions(entry.versions)

/**
 * The versions of [entry] a person can pick between.
 *
 * A notice row is a sentence, not a copy, and a row without a link of its own would open a player on nothing; neither
 * is a choice. Two rounds trips are not needed here either: fewer than two rows means there is nothing to choose.
 */
internal fun videoPlayableVersions(entry: VideoPlaybackEntry): List<VideoPlaybackVersion> =
    videoEntryVersions(entry).filter { it.playable && it.url.isNotBlank() }

/**
 * The queue that plays [versionId] of the entry at [index] from [positionMs], or null when that entry does not list it.
 *
 * The chosen copy's own link, fallback and headers replace the ones the entry was resolved with — a different copy is a
 * different file on a possibly different host, and the headers its host may receive are the ones it was listed with. The
 * version list stays on the entry so the chooser keeps offering every copy after the switch.
 *
 * The caller restarts the player with this queue rather than swapping the media item underneath it: the queue's headers
 * are scoped to origins when the player is built, and a restarted player scopes the chosen copy's headers with the same
 * code that scoped the first one. [positionMs] becomes the start position, so the person resumes where they were.
 */
internal fun videoVersionSwitch(
    entries: List<VideoPlaybackEntry>,
    index: Int,
    versionId: String,
    positionMs: Long,
): VideoPlaybackQueue? {
    val entry = entries.getOrNull(index) ?: return null
    if (versionId.isBlank()) return null
    val version = videoPlayableVersions(entry).firstOrNull { it.id == versionId } ?: return null
    val switched = entry.copy(
        url = version.url,
        fallbackUrl = version.fallbackUrl,
        authorization = version.headers,
        fallbackAuthorization = version.fallbackHeaders,
    )
    val switchedEntries = entries.toMutableList().also { it[index] = switched }
    return VideoPlaybackQueue(switchedEntries, index, startOverrideMs = positionMs.coerceAtLeast(0L))
}

/**
 * The copies of what is playing, as the queue already carried them: no round trip, because the play session that
 * produced these links is the one running now.
 */
internal fun VideoPlayerActivity.showVersions() {
    val index = player?.currentMediaItemIndex ?: activeIndex
    val entry = playbackEntries.getOrNull(index) ?: return
    val versions = videoEntryVersions(entry)
    if (versions.none { it.playable && it.url.isNotBlank() }) {
        playerOverlay.showMessage("The server listed no other copy of this title.")
        return
    }
    playerOverlay.showVersions(versions, onPick = this::switchVersion)
}

/**
 * Plays another copy of the same title from where the person was.
 *
 * The player is restarted on a queue whose current entry is the chosen copy instead of swapping the media item
 * underneath it: the queue's headers are scoped to their origins when the player is built, and the restarted player
 * scopes the chosen copy's own headers with that same code. [VideoVersionChoices] remembers the pick, so the details
 * page preselects it next time and the one copy that failed is not offered first again.
 */
internal fun VideoPlayerActivity.switchVersion(version: VideoPlaybackVersion) {
    val current = player ?: return
    val index = current.currentMediaItemIndex.coerceIn(playbackEntries.indices)
    val position = current.currentPosition.coerceAtLeast(0L)
    val queue = videoVersionSwitch(playbackEntries, index, version.id, position) ?: return
    val entry = queue.entries[index]
    VideoVersionChoices(this).remember(entry.libraryId, entry.itemId, version.id)
    PerformanceDiagnostics.record("playback", "video_version_switch")
    closeRequested = true
    saveProgress()
    jellyfinProgress.finish()
    startActivity(
        Intent(this, VideoPlayerActivity::class.java)
            .putExtra(VideoPlayerActivity.EXTRA_QUEUE, encodeVideoPlaybackQueue(queue))
            .putExtra(VideoPlayerActivity.EXTRA_LOCAL, intent.getBooleanExtra(VideoPlayerActivity.EXTRA_LOCAL, false)),
    )
    releasePlayer()
    finish()
}
