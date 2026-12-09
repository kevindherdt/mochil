package net.kdhmedia.mochil.video

import android.net.Uri
import androidx.media3.common.C
import androidx.media3.common.MediaItem
import androidx.media3.common.MimeTypes
import net.kdhmedia.mochil.auth.DeviceCredential

/** Converts catalogue playback entries into Media3 items and attached text tracks. */
internal fun VideoPlaybackEntry.toVideoMediaItem(
    credential: DeviceCredential?,
    sourceUrl: String = url,
): MediaItem = MediaItem.Builder()
    .setUri(sourceUrl)
    .setMediaId(videoPlaybackIdentityKey(libraryId, itemId))
    .setSubtitleConfigurations(subtitleConfigurations(credential))
    .build()

private fun VideoPlaybackEntry.subtitleConfigurations(
    credential: DeviceCredential?,
): List<MediaItem.SubtitleConfiguration> {
    return subtitles.lineSequence().mapNotNull { encoded ->
        val parts = encoded.split('\t')
        val index = parts.getOrNull(0)?.toIntOrNull() ?: return@mapNotNull null
        // A source that serves its own subtitle files puts an absolute URL in the fifth field; a Mochil library leaves
        // it blank and the track is fetched through the Mochil server, which needs a credential to reach.
        val absolute = parts.getOrNull(4)?.takeIf(String::isNotBlank)
        val uri = absolute ?: credential?.let {
            it.serverUrl + VideoClient().subtitlePath(libraryId, itemId, index)
        } ?: return@mapNotNull null
        MediaItem.SubtitleConfiguration.Builder(Uri.parse(uri))
            .setMimeType(if (absolute != null && absolute.endsWith(".srt", true)) MimeTypes.APPLICATION_SUBRIP else MimeTypes.TEXT_VTT)
            .setLanguage(parts.getOrNull(1)?.takeIf(String::isNotBlank))
            .setLabel(parts.getOrNull(2)?.takeIf(String::isNotBlank))
            .setSelectionFlags(if (parts.getOrNull(3).toBoolean()) C.SELECTION_FLAG_DEFAULT else 0)
            .build()
    }.toList()
}
