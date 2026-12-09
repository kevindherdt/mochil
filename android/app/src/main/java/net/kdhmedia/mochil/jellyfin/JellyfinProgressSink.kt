package net.kdhmedia.mochil.jellyfin

import java.util.UUID

/**
 * Sends one play session's position to Jellyfin, once per playback, without ever standing between the user and the
 * picture.
 *
 * The session id is generated here rather than asked for: Jellyfin issues one with `PlaybackInfo`, and this app plays a
 * URL it built itself, so there is no pre-flight to take it from. The server accepts a client-chosen id for progress
 * reporting and the position lands on the item, which is what the resume row reads. A transcode started from the
 * fallback URL gets its own id on the server side, so the two can appear as separate sessions in the server's
 * dashboard — the position is still recorded once, for the item.
 */
internal class JellyfinProgressSink(
    private val client: JellyfinSessionClient,
    private val newSessionId: () -> String = { UUID.randomUUID().toString() },
) {
    private val sessions = HashMap<String, String>()
    private val reported = HashSet<String>()

    /** Called when an item starts, and again after a seek that the player treats as a restart. */
    @Synchronized
    fun start(itemId: String, positionMs: Long) {
        val sessionId = sessions[itemId] ?: newSessionId().also { sessions[itemId] = it }
        if (reported.add(itemId)) client.playing(itemId, itemId, sessionId, positionMs, paused = false)
        else client.progress(itemId, itemId, sessionId, positionMs, paused = false)
    }

    /** The position moved, or stopped moving. Paused playback is a report of its own: the server shows it. */
    @Synchronized
    fun progress(itemId: String, positionMs: Long, paused: Boolean) {
        val sessionId = sessions.getOrPut(itemId) { newSessionId().also { reported += itemId } }
        client.progress(itemId, itemId, sessionId, positionMs, paused)
    }

    /** The player closed or the item finished. The session is over, so the next play starts a new one. */
    @Synchronized
    fun stop(itemId: String, positionMs: Long) {
        val sessionId = sessions.remove(itemId) ?: newSessionId()
        reported -= itemId
        client.stopped(itemId, itemId, sessionId, positionMs)
    }
}
