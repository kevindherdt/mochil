package net.kdhmedia.mochil.video

import android.content.Context
import net.kdhmedia.mochil.video.source.VideoPlaybackVersion

/**
 * Which copy of a title plays, remembered per item as `{libraryId}/{itemId}` → media-source id.
 *
 * The library is part of the key because the same numeric item id can come from two different Jellyfin views, and a
 * choice made in one is meaningless in the other.
 *
 * A stored choice is only worth keeping while the server still lists that copy: [prune] returns it when it is one of the
 * rows just fetched and drops the entry when it is not, so a link that went away is forgotten instead of being
 * preselected into a player that cannot open it.
 */
internal class VideoVersionChoices(context: Context) {
    private val store = context.getSharedPreferences("video-version-choices", Context.MODE_PRIVATE)

    /** The remembered media-source id for this item, or null when none is stored. */
    fun remembered(libraryId: String, itemId: String): String? =
        store.getString(key(libraryId, itemId), null)?.takeIf { it.isNotBlank() }

    /** The remembered id when the server still lists it; the entry is dropped and null returned when it does not. */
    fun prune(libraryId: String, itemId: String, versions: List<VideoPlaybackVersion>): String? {
        val chosen = remembered(libraryId, itemId) ?: return null
        if (versions.any { it.playable && it.id == chosen }) return chosen
        forget(libraryId, itemId)
        return null
    }

    fun remember(libraryId: String, itemId: String, versionId: String) {
        if (itemId.isBlank() || versionId.isBlank()) return
        store.edit().putString(key(libraryId, itemId), versionId).apply()
    }

    fun forget(libraryId: String, itemId: String) {
        store.edit().remove(key(libraryId, itemId)).apply()
    }

    private fun key(libraryId: String, itemId: String) = "$libraryId/$itemId"
}
