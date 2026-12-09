package net.kdhmedia.mochil.jellyfin

import net.kdhmedia.mochil.video.source.JELLYFIN_SOURCE_PREFIX

/**
 * Reports a Jellyfin title's position while the player owns it, and only while it owns it.
 *
 * The player hands every progress write here, whether or not it belongs to a Jellyfin library; the first thing this does
 * is answer that question. A queue moves from one item to the next, so the item that is no longer playing is stopped at
 * the position it had reached, not at zero: the resume row reads what the server was last told.
 */
internal class JellyfinPlaybackProgress(private val sources: JellyfinVideoSources) {
    private var libraryId: String? = null
    private var sink: JellyfinProgressSink? = null
    private val positions = HashMap<String, Long>()
    private var playing: String? = null

    /** True when [libraryId] names a Jellyfin library, i.e. when the position is the server's to keep. */
    fun handles(libraryId: String): Boolean = libraryId.startsWith(JELLYFIN_SOURCE_PREFIX)

    fun report(libraryId: String, itemId: String, positionMs: Long, finished: Boolean) {
        if (!handles(libraryId)) return
        val sink = sinkFor(libraryId) ?: return
        positions[itemId] = positionMs
        if (playing != null && playing != itemId) stop(playing!!)
        if (playing != itemId) {
            playing = itemId
            sink.start(itemId, positionMs)
            return
        }
        if (finished) {
            sink.stop(itemId, positionMs)
            playing = null
        } else {
            sink.progress(itemId, positionMs, paused = false)
        }
    }

    /** The player is closing: the session ends here rather than being left open on the server. */
    fun finish() {
        playing?.let { stop(it) }
    }

    private fun stop(itemId: String) {
        sink?.stop(itemId, positions[itemId] ?: 0L)
        if (playing == itemId) playing = null
    }

    private fun sinkFor(key: String): JellyfinProgressSink? {
        if (sink != null && libraryId == key) return sink
        sink = sources.sinkFor(key)
        libraryId = key
        return sink
    }
}
