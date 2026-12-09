package net.kdhmedia.mochil.video.source

import net.kdhmedia.mochil.auth.DeviceCredential
import net.kdhmedia.mochil.video.VideoClient

/**
 * Hands out the source that answers for a library id.
 *
 * The Mochil source is built from whatever credential the device holds now and is rebuilt when that credential
 * changes, so a new sign-in or a server switch never leaves a stale token behind. Other keys are delegated to the
 * adapter registered for them; an unregistered or unknown key is simply `null`, which the screens render as an
 * unavailable library rather than an error.
 */
internal class VideoSourceRegistry(
    private val credential: () -> DeviceCredential?,
    private val client: VideoClient = VideoClient(),
    private val otherSource: (key: String) -> VideoSource? = { null },
) {
    private var mochil: MochilVideoSource? = null

    fun sourceFor(libraryId: String): VideoSource? {
        val key = videoSourceKeyFor(libraryId)
        if (key != MOCHIL_SOURCE_KEY) return otherSource(key)
        val saved = credential()
        if (saved == null) {
            mochil = null
            return null
        }
        val cached = mochil
        if (cached != null && cached.saved == saved) return cached
        return MochilVideoSource(saved, client).also { mochil = it }
    }
}
