package net.kdhmedia.mochil.jellyfin

import net.kdhmedia.mochil.playback.PlaybackQuality
import net.kdhmedia.mochil.video.VideoItem
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * Playing a Jellyfin title: what URL the player is handed, what it retries with, what subtitle tracks come with it,
 * and which server a header belongs to.
 */
class JellyfinPlaybackTest {
    private val connection = JellyfinConnection(
        id = "abc",
        name = "jelly.example",
        serverUrl = "https://jelly.example/",
        userId = "user-1",
        deviceId = "device-1",
        accessToken = "token-1",
    )

    private class Recording(private val body: String = "{}") : JellyfinTransport {
        val calls = mutableListOf<String>()
        override fun get(url: String, headers: Map<String, String>): JellyfinResponse {
            calls += url
            return JellyfinResponse(200, body)
        }

        override fun post(url: String, headers: Map<String, String>, body: String): JellyfinResponse {
            calls += url
            return JellyfinResponse(200, body)
        }

        override fun delete(url: String, headers: Map<String, String>) = JellyfinResponse(204, "")
    }

    private fun source(transport: JellyfinTransport = Recording()) = JellyfinVideoSource(connection, transport)

    private fun item(stream: String = "https://jelly.example/Videos/m1/stream.mp4") = VideoItem(
        id = "m1",
        libraryId = "jellyfin:abc:v1",
        title = "Blade Runner",
        show = "",
        season = 0,
        episode = 0,
        durationSeconds = 7080.0,
        artworkPath = "",
        streamPath = stream,
        hlsPath = "",
        resumeSeconds = 0.0,
        subtitles = emptyList(),
    )

    @Test
    fun `a transcode url names the codecs a phone decodes and never carries the token`() {
        val url = jellyfinHlsUrl("https://jelly.example", "m1", "device-1")
        assertTrue(url.startsWith("https://jelly.example/Videos/m1/master.m3u8?"))
        assertTrue("h264 is what every phone decodes", url.contains("VideoCodec=h264"))
        assertTrue(url.contains("AudioCodec=aac"))
        assertTrue("hls is the only protocol the player retries with", url.contains("TranscodingProtocol=hls"))
        assertTrue(url.contains("DeviceId=device-1"))
        assertFalse("the token is a header, never a query parameter", url.contains("api_key"))
        assertFalse(url.contains("token-1"))
        assertFalse(url.contains("Token="))
    }

    @Test
    fun `a capped quality puts a ceiling on the transcode and maximum does not`() {
        assertNull(PlaybackQuality.Maximum.jellyfinMaxBitrateKbps())
        assertEquals(8_000, PlaybackQuality.High.jellyfinMaxBitrateKbps())
        assertEquals(4_000, PlaybackQuality.Medium.jellyfinMaxBitrateKbps())
        assertEquals(1_500, PlaybackQuality.Low.jellyfinMaxBitrateKbps())

        val capped = jellyfinHlsUrl("https://jelly.example", "m1", "device-1", PlaybackQuality.Low.jellyfinMaxBitrateKbps())
        assertTrue(capped.contains("MaxStreamingBitrate=1500"))
        val open = jellyfinHlsUrl("https://jelly.example", "m1", "device-1", PlaybackQuality.Maximum.jellyfinMaxBitrateKbps())
        assertFalse("a maximum quality streams at whatever the file is", open.contains("MaxStreamingBitrate"))
    }

    @Test
    fun `the fallback is a transcode of the same item, not the same file again`() {
        val source = source()
        val item = item()
        val fallback = source.fallbackUrl(item, PlaybackQuality.Maximum)
        assertEquals(jellyfinHlsUrl("https://jelly.example/", "m1", "device-1"), fallback)
        assertNotEquals(item.streamPath, fallback)
        assertTrue(fallback.contains("master.m3u8"))
    }

    @Test
    fun `a jellyfin entry plays with its own header and not the mochil bearer`() {
        val headers = source().playbackHeaders(item())
        assertEquals(1, headers.count { it.key.equals("X-Emby-Authorization", ignoreCase = true) })
        val emby = headers.entries.first { it.key.equals("X-Emby-Authorization", ignoreCase = true) }.value
        assertTrue("the connection's token travels in the emby header", emby.contains("token-1"))
        assertFalse(headers.values.any { it.startsWith("Bearer ", ignoreCase = true) })
        assertFalse("a stream request must not ask for JSON", headers.keys.any { it.equals("Accept", ignoreCase = true) })
    }

    @Test
    fun `a subtitle url points at the item's own media source as webvtt`() {
        val url = jellyfinSubtitleUrl("https://jelly.example/", "m1", "source-7", 3)
        assertEquals("https://jelly.example/Videos/m1/source-7/Subtitles/3/Stream.vtt", url)
    }

    @Test
    fun `only text subtitles are offered as tracks`() {
        val json = JSONObject(
            """
            {"Id":"m1","Name":"Blade Runner","Type":"Movie","MediaSources":[{"Id":"source-7","MediaStreams":[
              {"Type":"Video","Index":0,"Height":1080},
              {"Type":"Subtitle","Index":2,"IsTextSubtitleStream":true,"Language":"eng","DisplayTitle":"English",
               "IsDefault":true},
              {"Type":"Subtitle","Index":3,"IsTextSubtitleStream":true,"Language":"nld","Title":"Dutch"},
              {"Type":"Subtitle","Index":4,"IsTextSubtitleStream":false,"Language":"eng","DisplayTitle":"English PGS"},
              {"Type":"Subtitle","Index":5,"IsTextSubtitleStream":true,"Language":"fre"}
            ]}]}
            """.trimIndent(),
        )

        val tracks = jellyfinSubtitles(json, "https://jelly.example", "m1")

        assertEquals(listOf(2, 3, 5), tracks.map { it.index })
        assertEquals("English", tracks[0].title)
        assertTrue("a default track stays the default", tracks[0].default)
        assertEquals("Dutch", tracks[1].title)
        assertEquals("fre", tracks[2].language)
        assertTrue(
            "an image track would offer text the player cannot draw",
            tracks.none { it.index == 4 },
        )
        assertEquals(
            "https://jelly.example/Videos/m1/source-7/Subtitles/3/Stream.vtt",
            tracks[1].url,
        )
    }

    @Test
    fun `an item without media sources offers no tracks rather than failing the grid`() {
        assertTrue(jellyfinSubtitles(JSONObject("""{"Id":"m1"}"""), "https://jelly.example", "m1").isEmpty())
    }

    @Test
    fun `watched state and dismissal are the server's own endpoints`() {
        assertEquals(
            "https://jelly.example/Users/user-1/PlayedItems/m1",
            jellyfinPlayedUrl("https://jelly.example/", "user-1", "m1"),
        )
        assertEquals(
            "https://jelly.example/Users/user-1/Items/m1/HideFromResume?hide=true",
            jellyfinHideFromResumeUrl("https://jelly.example", "user-1", "m1"),
        )
    }

    @Test
    fun `dismissing a title takes it off the server's resume row without calling it watched`() {
        val transport = Recording()
        source(transport).dismissContinueWatching(item())
        assertEquals(
            listOf("https://jelly.example/Users/user-1/Items/m1/HideFromResume?hide=true"),
            transport.calls,
        )
        assertTrue("dismissing is not watching", transport.calls.none { it.contains("PlayedItems") })
    }

    @Test
    fun `a dismissal the server refuses is silent, because the tile is already gone here`() {
        val refusing = object : JellyfinTransport {
            override fun get(url: String, headers: Map<String, String>) = JellyfinResponse(500, "")
            override fun post(url: String, headers: Map<String, String>, body: String) =
                throw java.io.IOException("offline")

            override fun delete(url: String, headers: Map<String, String>) = JellyfinResponse(500, "")
        }
        source(refusing).dismissContinueWatching(item())
    }

    @Test
    fun `the mapped item keeps its subtitle tracks through the video source`() {
        val json = JSONObject(
            """
            {"Id":"m1","Name":"Blade Runner","Type":"Movie","RunTimeTicks":70800000000,
             "MediaSources":[{"Id":"source-7","MediaStreams":[
               {"Type":"Video","Index":0,"Height":1080},
               {"Type":"Subtitle","Index":2,"IsTextSubtitleStream":true,"Language":"eng","DisplayTitle":"English"}
             ]}]}
            """.trimIndent(),
        )
        val item = jellyfinItem(json, connection, "jellyfin:abc:v1")
        assertEquals(1, item.subtitles.size)
        assertTrue(item.subtitles.single().url.endsWith("/Subtitles/2/Stream.vtt"))
    }
}
