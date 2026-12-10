package net.kdhmedia.mochil.jellyfin

import java.util.UUID
import java.util.concurrent.Executor
import java.util.concurrent.LinkedBlockingQueue
import java.util.concurrent.ThreadPoolExecutor
import java.util.concurrent.TimeUnit

/**
 * Sends one play session's position to Jellyfin, once per playback, without ever standing between the user and the
 * picture.
 *
 * The session id is generated here rather than asked for: Jellyfin issues one with `PlaybackInfo`, and this app plays a
 * URL it built itself, so there is no pre-flight to take it from. The server accepts a client-chosen id for progress
 * reporting and the position lands on the item, which is what the resume row reads. A transcode started from the
 * fallback URL gets its own id on the server side, so the two can appear as separate sessions in the server's
 * dashboard — the position is still recorded once, for the item.
 *
 * Every write runs on [reports], never on the caller's thread: the caller is the player's own position callback, which
 * ExoPlayer delivers on the main thread, and a request built here would put a TLS handshake and a socket write in front
 * of the next frame. Android answers that with `NetworkOnMainThreadException` — a crash at the first second of every
 * Jellyfin title, which is exactly what happened before this ran here. So the reports run in order on one background
 * thread and a report that cannot be sent is dropped: a position is a courtesy to the server, not a promise to the
 * viewer.
 */
internal class JellyfinProgressSink(
    private val client: JellyfinSessionClient,
    private val newSessionId: () -> String = { UUID.randomUUID().toString() },
    private val reports: Executor = progressReports(),
) {
    private val lock = Any()
    private val sessions = HashMap<String, String>()
    private val reported = HashSet<String>()

    /** The newest position waiting to be written for each item, so a burst of reports costs one request, not one each. */
    private val moving = HashMap<String, Moving>()

    private class Moving(var positionMs: Long, var paused: Boolean)

    /** Called when an item starts, and again after a seek that the player treats as a restart. */
    fun start(itemId: String, positionMs: Long) {
        reports.execute {
            val sessionId = synchronized(lock) { sessions.getOrPut(itemId) { newSessionId() } }
            val first = synchronized(lock) { reported.add(itemId) }
            send {
                if (first) client.playing(itemId, itemId, sessionId, positionMs, paused = false)
                else client.progress(itemId, itemId, sessionId, positionMs, paused = false)
            }
        }
    }

    /** The position moved, or stopped moving. Paused playback is a report of its own: the server shows it. */
    fun progress(itemId: String, positionMs: Long, paused: Boolean) {
        val alreadyQueued = synchronized(lock) {
            val pending = moving[itemId]
            if (pending != null) {
                pending.positionMs = positionMs
                pending.paused = paused
                true
            } else {
                moving[itemId] = Moving(positionMs, paused)
                false
            }
        }
        if (alreadyQueued) return
        reports.execute {
            val pending = synchronized(lock) { moving.remove(itemId) } ?: return@execute
            val sessionId = synchronized(lock) {
                sessions.getOrPut(itemId) { newSessionId().also { reported += itemId } }
            }
            send { client.progress(itemId, itemId, sessionId, pending.positionMs, pending.paused) }
        }
    }

    /** The player closed or the item finished. The session is over, so the next play starts a new one. */
    fun stop(itemId: String, positionMs: Long) {
        synchronized(lock) { moving.remove(itemId) }
        reports.execute {
            val sessionId = synchronized(lock) {
                reported -= itemId
                sessions.remove(itemId)
            } ?: newSessionId()
            send { client.stopped(itemId, itemId, sessionId, positionMs) }
        }
    }

    /**
     * A report that fails has nowhere to report to: there is no caller on this thread and no frame to protect, so the
     * failure is dropped the way [JellyfinSessionClient] drops its own I/O failures.
     */
    private inline fun send(report: () -> Unit) {
        runCatching { report() }
    }
}

/**
 * One background thread for progress reports, alive only while reports are arriving.
 *
 * The thread is a daemon and goes away after half a minute of quiet, so it never holds the process open after the
 * player is closed; a report still queued when the app is killed is lost, which costs the server a position it already
 * has from the preceding write.
 */
internal fun progressReports(): Executor = ThreadPoolExecutor(
    1,
    1,
    30,
    TimeUnit.SECONDS,
    LinkedBlockingQueue(),
) { runnable -> Thread(runnable, "jellyfin-progress").also { it.isDaemon = true } }
    .apply { allowCoreThreadTimeOut(true) }
