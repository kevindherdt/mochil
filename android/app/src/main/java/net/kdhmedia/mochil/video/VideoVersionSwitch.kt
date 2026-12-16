package net.kdhmedia.mochil.video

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
