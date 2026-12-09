package net.kdhmedia.mochil.jellyfin

import java.util.concurrent.Executor
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/** Handing a queue's positions to the player's own progress call, and only for the servers that keep them. */
class JellyfinPlaybackProgressTest {
    private val connection = JellyfinConnection(
        id = "abc",
        name = "jelly.example",
        serverUrl = "https://jelly.example",
        userId = "user-1",
        deviceId = "device-1",
        accessToken = "token-1",
    )

    private class Recording : JellyfinTransport {
        val calls = mutableListOf<Pair<String, String>>()
        override fun get(url: String, headers: Map<String, String>) = JellyfinResponse(200, "{}")
        override fun post(url: String, headers: Map<String, String>, body: String): JellyfinResponse {
            calls += url to body
            return JellyfinResponse(204, "")
        }

        override fun delete(url: String, headers: Map<String, String>) = JellyfinResponse(204, "")
    }

    /** Reports are queued in production; a test drains them itself so it can see what was queued and when. */
    private val direct = Executor { it.run() }

    private fun progress(transport: JellyfinTransport) =
        JellyfinPlaybackProgress(JellyfinVideoSources({ listOf(connection) }, transport, direct))

    private fun queuedProgress(transport: JellyfinTransport, queue: MutableList<Runnable>) =
        JellyfinPlaybackProgress(JellyfinVideoSources({ listOf(connection) }, transport, Executor { queue += it }))

    private fun actions(transport: Recording) = transport.calls.map { it.first.substringAfter("/Sessions/Playing") }

    @Test
    fun `a mochil library keeps its position with mochil`() {
        val transport = Recording()
        val progress = progress(transport)
        assertFalse(progress.handles("videos"))
        progress.report("videos", "m1", 60_000, finished = false)
        assertTrue("nothing is sent to Jellyfin for a Mochil item", transport.calls.isEmpty())
    }

    @Test
    fun `one report starts a session and the next one moves it`() {
        val transport = Recording()
        val progress = progress(transport)
        progress.report("jellyfin:abc:library", "m1", 0, finished = false)
        progress.report("jellyfin:abc:library", "m1", 30_000, finished = false)
        assertEquals(listOf("", "/Progress"), actions(transport))
        assertEquals(300_000_000L, JSONObject(transport.calls.last().second).getLong("PositionTicks"))
    }

    @Test
    fun `the next item in a queue stops the one that was playing at the position it reached`() {
        val transport = Recording()
        val progress = progress(transport)
        progress.report("jellyfin:abc:library", "m1", 0, finished = false)
        progress.report("jellyfin:abc:library", "m1", 120_000, finished = false)
        progress.report("jellyfin:abc:library", "m2", 0, finished = false)

        assertEquals(listOf("", "/Progress", "/Stopped", ""), actions(transport))
        val stopped = JSONObject(transport.calls[2].second)
        assertEquals("the first item stops where it had got to, not at zero", "m1", stopped.getString("ItemId"))
        assertEquals(1_200_000_000L, stopped.getLong("PositionTicks"))
        assertEquals("m2", JSONObject(transport.calls[3].second).getString("ItemId"))
    }

    @Test
    fun `a finished item is stopped, and playing it again starts over`() {
        val transport = Recording()
        val progress = progress(transport)
        progress.report("jellyfin:abc:library", "m1", 0, finished = false)
        progress.report("jellyfin:abc:library", "m1", 7_000_000, finished = true)
        progress.report("jellyfin:abc:library", "m1", 0, finished = false)

        assertEquals(listOf("", "/Stopped", ""), actions(transport))
    }

    @Test
    fun `closing the player stops the session once`() {
        val transport = Recording()
        val progress = progress(transport)
        progress.report("jellyfin:abc:library", "m1", 45_000, finished = false)
        progress.finish()
        progress.finish()
        assertEquals(listOf("", "/Stopped"), actions(transport))
        assertEquals(450_000_000L, JSONObject(transport.calls.last().second).getLong("PositionTicks"))
    }

    @Test
    fun `a report runs off the thread that asks for it`() {
        val transport = Recording()
        val queue = mutableListOf<Runnable>()
        val progress = queuedProgress(transport, queue)
        progress.report("jellyfin:abc:library", "m1", 5_000, finished = false)

        // The caller is ExoPlayer's position callback on the main thread: a socket write here is a crash, not a delay.
        assertTrue("nothing is sent while the caller waits", transport.calls.isEmpty())
        assertEquals("the report is handed to the queue instead", 1, queue.size)
        queue.removeAt(0).run()
        assertEquals(listOf(""), actions(transport))
    }

    @Test
    fun `a burst of positions costs one write carrying the newest one`() {
        val transport = Recording()
        val queue = mutableListOf<Runnable>()
        val progress = queuedProgress(transport, queue)
        progress.report("jellyfin:abc:library", "m1", 0, finished = false)
        queue.removeAt(0).run()

        progress.report("jellyfin:abc:library", "m1", 1_000, finished = false)
        progress.report("jellyfin:abc:library", "m1", 2_000, finished = false)
        progress.report("jellyfin:abc:library", "m1", 3_000, finished = false)

        assertEquals("three positions, one write", 1, queue.size)
        queue.removeAt(0).run()
        assertEquals(listOf("", "/Progress"), actions(transport))
        assertEquals(30_000_000L, JSONObject(transport.calls.last().second).getLong("PositionTicks"))
    }

    @Test
    fun `a library whose connection is gone reports nothing and does not throw`() {
        val transport = Recording()
        val progress = JellyfinPlaybackProgress(JellyfinVideoSources({ emptyList() }, transport, direct))
        progress.report("jellyfin:gone:library", "m1", 10_000, finished = false)
        progress.finish()
        assertTrue(transport.calls.isEmpty())
    }
}
