package net.kdhmedia.mochil.jellyfin

import java.io.IOException
import java.util.concurrent.Executor
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/** What the server is told about playback, in the shape it expects to read it. */
class JellyfinProgressTest {
    private val connection = JellyfinConnection(
        id = "abc",
        name = "jelly.example",
        serverUrl = "https://jelly.example/",
        userId = "user-1",
        deviceId = "device-1",
        accessToken = "token-1",
    )

    /** Progress writes are queued in production; a test drains each one as it is handed over, so the order is readable. */
    private fun sink(transport: JellyfinTransport, ids: () -> String) =
        JellyfinProgressSink(
            JellyfinSessionClient(connection, transport),
            newSessionId = ids,
            reports = Executor { it.run() },
        )

    private class Recording(private val fail: Boolean = false) : JellyfinTransport {
        val calls = mutableListOf<Triple<String, Map<String, String>, String?>>()

        override fun get(url: String, headers: Map<String, String>): JellyfinResponse {
            calls += Triple(url, headers, null)
            return JellyfinResponse(200, "{}")
        }

        override fun post(url: String, headers: Map<String, String>, body: String): JellyfinResponse {
            calls += Triple(url, headers, body)
            if (fail) throw IOException("the wifi went away")
            return JellyfinResponse(204, "")
        }

        override fun delete(url: String, headers: Map<String, String>): JellyfinResponse {
            calls += Triple(url, headers, null)
            return JellyfinResponse(204, "")
        }
    }

    @Test
    fun `milliseconds become ticks`() {
        assertEquals(0L, ticksFromMillis(0))
        assertEquals(15_000_000L, ticksFromMillis(1_500))
        assertEquals(60_000_000_000L, ticksFromMillis(6_000_000))
        assertEquals("a negative position is the start of the file", 0L, ticksFromMillis(-40))
    }

    @Test
    fun `the three session urls are the ones jellyfin listens on`() {
        assertEquals("https://jelly.example/Sessions/Playing", jellyfinSessionUrl("https://jelly.example/", "Playing"))
        assertEquals("https://jelly.example/Sessions/Playing/Progress", jellyfinSessionUrl("https://jelly.example", "Progress"))
        assertEquals("https://jelly.example/Sessions/Playing/Stopped", jellyfinSessionUrl("https://jelly.example", "Stopped"))
    }

    @Test
    fun `a start report names the item, the session and the position and carries no token`() {
        val transport = Recording()
        JellyfinSessionClient(connection, transport).playing("m1", "m1", "session-1", positionMs = 90_000, paused = false)

        val (url, headers, body) = transport.calls.single()
        assertEquals("https://jelly.example/Sessions/Playing", url)
        val json = JSONObject(body!!)
        assertEquals("m1", json.getString("ItemId"))
        assertEquals("m1", json.getString("MediaSourceId"))
        assertEquals("session-1", json.getString("PlaySessionId"))
        assertEquals("ninety seconds", 900_000_000L, json.getLong("PositionTicks"))
        assertFalse(json.getBoolean("IsPaused"))
        assertFalse("the token is a header, never part of the body", body.contains("token-1"))
        assertFalse("and never part of the url", url.contains("api_key"))
        assertTrue(headers.getValue("X-Emby-Authorization").contains("Token=\"token-1\""))
    }

    @Test
    fun `a paused report says so`() {
        val transport = Recording()
        JellyfinSessionClient(connection, transport).progress("m1", "m1", "session-1", 90_000, paused = true)
        assertTrue(JSONObject(transport.calls.single().third!!).getBoolean("IsPaused"))
        assertTrue(transport.calls.single().first.endsWith("/Progress"))
    }

    @Test
    fun `a report the network drops never reaches the player`() {
        val transport = Recording(fail = true)
        JellyfinSessionClient(connection, transport).stopped("m1", "m1", "session-1", 1_000)
        assertEquals("the request was attempted", 1, transport.calls.size)
    }

    @Test
    fun `a session starts once, then reports, then stops`() {
        val transport = Recording()
        val sink = sink(transport) { "session-1" }

        sink.start("m1", 0)
        sink.progress("m1", 30_000, paused = false)
        sink.progress("m1", 60_000, paused = true)
        sink.stop("m1", 61_000)

        assertEquals(
            listOf(
                "https://jelly.example/Sessions/Playing",
                "https://jelly.example/Sessions/Playing/Progress",
                "https://jelly.example/Sessions/Playing/Progress",
                "https://jelly.example/Sessions/Playing/Stopped",
            ),
            transport.calls.map { it.first },
        )
        assertEquals("one session id for the whole playback", setOf("session-1"), transport.calls.map { JSONObject(it.third!!).getString("PlaySessionId") }.toSet())
        assertEquals(610_000_000L, JSONObject(transport.calls.last().third!!).getLong("PositionTicks"))
    }

    @Test
    fun `playing the same title again is a new session, not a continuation of the old one`() {
        val transport = Recording()
        var next = 0
        val sink = sink(transport) { "session-${++next}" }

        sink.start("m1", 0)
        sink.stop("m1", 10_000)
        sink.start("m1", 0)

        val ids = transport.calls.map { JSONObject(it.third!!).getString("PlaySessionId") }
        assertEquals(listOf("session-1", "session-1", "session-2"), ids)
        assertTrue("the second play starts a session rather than a progress report", transport.calls[2].first.endsWith("/Sessions/Playing"))
    }

    @Test
    fun `a stop without a start still tells the server the item is not playing`() {
        val transport = Recording()
        val sink = sink(transport) { "session-9" }
        sink.stop("m1", 5_000)
        assertEquals(1, transport.calls.size)
        assertEquals("session-9", JSONObject(transport.calls.single().third!!).getString("PlaySessionId"))
    }

    @Test
    fun `two items playing in a queue keep their own sessions`() {
        val transport = Recording()
        var next = 0
        val sink = sink(transport) { "session-${++next}" }

        sink.start("m1", 0)
        sink.start("m2", 0)
        sink.stop("m1", 1_000)

        val ids = transport.calls.map { JSONObject(it.third!!).getString("PlaySessionId") to JSONObject(it.third!!).getString("ItemId") }
        assertEquals(listOf("session-1" to "m1", "session-2" to "m2", "session-1" to "m1"), ids)
        assertNotEquals(ids[0].first, ids[1].first)
    }
}
