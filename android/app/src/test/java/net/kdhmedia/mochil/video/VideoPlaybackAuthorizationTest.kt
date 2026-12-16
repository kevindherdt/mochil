package net.kdhmedia.mochil.video

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * A queue can hold entries from more than one server, so a header has to be attached to the entry it belongs to and
 * to nothing else.
 */
class VideoPlaybackAuthorizationTest {
    private val emby = mapOf("X-Emby-Authorization" to "MediaBrowser Token=\"token-1\"")

    private fun entry(
        url: String,
        headers: Map<String, String> = emptyMap(),
    ) = VideoPlaybackEntry(
        libraryId = "library",
        itemId = "item",
        title = "Episode",
        url = url,
        fallbackUrl = "",
        positionMs = 0,
        durationSeconds = 100.0,
        subtitles = "",
        authorization = headers,
    )

    @Test
    fun `headers survive the queue and come back on the entry that carried them`() {
        val queue = VideoPlaybackQueue(listOf(entry("https://jelly.example/Videos/m1/stream", emby), entry("https://mochil.test/api/stream")), currentIndex = 0)
        val decoded = decodeVideoPlaybackQueue(encodeVideoPlaybackQueue(queue))
        assertEquals(emby, decoded?.entries?.first()?.authorization)
        assertTrue("the Mochil entry carries no header of its own", decoded?.entries?.last()?.authorization.isNullOrEmpty())
    }

    @Test
    fun `an origin is scheme, host and port and nothing else`() {
        assertEquals("https://jelly.example:443", videoPlaybackOrigin("https://jelly.example/Videos/m1/stream?x=1"))
        assertEquals("https://jelly.example:8920", videoPlaybackOrigin("https://Jelly.Example:8920/Items"))
        assertEquals("http://192.168.1.5:8096", videoPlaybackOrigin("http://192.168.1.5:8096/Videos/1"))
        assertNull("a relative url has no origin to trust", videoPlaybackOrigin("/Videos/1/stream"))
        assertNull(videoPlaybackOrigin(""))
    }

    @Test
    fun `each header travels only to the server that asked for it`() {
        val scoped = videoPlaybackHeadersByOrigin(
            listOf(
                entry("https://jelly.example/Videos/m1/stream", emby),
                entry("https://mochil.test/api/stream", mapOf("Authorization" to "Bearer device-token")),
                entry("not a url", mapOf("Authorization" to "Bearer leak")),
            ),
        )
        assertEquals(emby, scoped["https://jelly.example:443"])
        assertEquals(mapOf("Authorization" to "Bearer device-token"), scoped["https://mochil.test:443"])
        assertEquals(2, scoped.size)
        assertTrue("an unparseable url contributes no header", scoped.values.none { "Bearer leak" in it.values })
    }

    @Test
    fun `two entries for one origin are one header, and a later entry wins`() {
        val scoped = videoPlaybackHeadersByOrigin(
            listOf(
                entry("https://jelly.example/a", mapOf("X-Emby-Authorization" to "old")),
                entry("https://jelly.example/b", mapOf("X-Emby-Authorization" to "new")),
            ),
        )
        assertEquals(mapOf("X-Emby-Authorization" to "new"), scoped["https://jelly.example:443"])
    }

    @Test
    fun `fallback headers reach only the fallback origin and survive the queue`() {
        val entry = entry("https://debrid.example/a", mapOf("X-Api-Key" to "debrid-key")).copy(
            fallbackUrl = "https://jelly.example/Videos/m1/stream",
            fallbackAuthorization = emby,
        )
        val decoded = decodeVideoPlaybackQueue(encodeVideoPlaybackQueue(VideoPlaybackQueue(listOf(entry), 0)))

        assertEquals(emby, decoded?.entries?.single()?.fallbackAuthorization)
        val scoped = videoPlaybackHeadersByOrigin(decoded!!.entries)
        assertEquals(emby, scoped["https://jelly.example:443"])
        assertEquals(mapOf("X-Api-Key" to "debrid-key"), scoped["https://debrid.example:443"])
    }

    @Test
    fun `a header a request cannot carry is dropped when the queue is decoded`() {
        val hostile = """
            {"entries":[{"library":"l","item":"i","title":"t","url":"https://jelly.example/x","headers":"",
              "position_ms":0,"duration_seconds":1.0,"subtitles":"",
              "auth":{"X-Emby-Authorization":"Token=\"ok\"","Bad\nName":"v","Empty":"","X-Toolong":"${"v".repeat(3_000)}"}}],
             "current":0}
        """.trimIndent()
        val decoded = decodeVideoPlaybackQueue(hostile) ?: error("the queue should decode")
        val headers = decoded.entries.single().authorization
        assertEquals(mapOf("X-Emby-Authorization" to "Token=\"ok\""), headers)
    }
}
