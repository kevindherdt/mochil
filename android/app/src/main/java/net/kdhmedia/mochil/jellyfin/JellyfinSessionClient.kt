package net.kdhmedia.mochil.jellyfin

import java.io.IOException
import org.json.JSONObject

/** Jellyfin counts time in ticks of 100 ns; the player counts milliseconds. */
internal fun ticksFromMillis(ms: Long): Long = ms.coerceAtLeast(0L) * 10_000L

/**
 * Tells the server where playback is, which is what fills its resume row and its watched state.
 *
 * Three reports: the session starts, it moves, it stops. They carry the item, the position and the session id, and no
 * token — the token is a header, like every other request this package makes.
 */
internal class JellyfinSessionClient(
    private val connection: JellyfinConnection,
    private val transport: JellyfinTransport,
) {
    private val headers get() = jellyfinAuthHeaders(connection.deviceId, connection.accessToken)

    fun playing(itemId: String, mediaSourceId: String, playSessionId: String, positionMs: Long, paused: Boolean) {
        send(jellyfinSessionUrl(base, "Playing"), itemId, mediaSourceId, playSessionId, positionMs, paused)
    }

    fun progress(itemId: String, mediaSourceId: String, playSessionId: String, positionMs: Long, paused: Boolean) {
        send(jellyfinSessionUrl(base, "Progress"), itemId, mediaSourceId, playSessionId, positionMs, paused)
    }

    fun stopped(itemId: String, mediaSourceId: String, playSessionId: String, positionMs: Long) {
        send(jellyfinSessionUrl(base, "Stopped"), itemId, mediaSourceId, playSessionId, positionMs, paused = false)
    }

    /** A report is a courtesy to the server: a failure is dropped, never thrown at the player. */
    private fun send(
        url: String,
        itemId: String,
        mediaSourceId: String,
        playSessionId: String,
        positionMs: Long,
        paused: Boolean,
    ) {
        val body = JSONObject()
            .put("ItemId", itemId)
            .put("MediaSourceId", mediaSourceId.ifBlank { itemId })
            .put("PlaySessionId", playSessionId)
            .put("PositionTicks", ticksFromMillis(positionMs))
            .put("CanSeek", true)
            .put("IsPaused", paused)
            .put("IsMuted", false)
            .toString()
        runCatching { transport.post(url, headers, body) }
            .onFailure { if (it !is IOException) throw it }
    }

    private val base: String get() = connection.serverUrl
}
