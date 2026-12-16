package net.kdhmedia.mochil.jellyfin

import net.kdhmedia.mochil.playback.PlaybackQuality
import net.kdhmedia.mochil.video.VideoItem
import net.kdhmedia.mochil.video.videoPlaybackHeadersByOrigin
import net.kdhmedia.mochil.video.videoPlaybackQueue
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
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

    private class Recording(private val reply: String = "{}") : JellyfinTransport {
        val calls = mutableListOf<String>()
        override fun get(url: String, headers: Map<String, String>): JellyfinResponse {
            calls += url
            return JellyfinResponse(200, reply)
        }

        // The parameter is the request body; the answer is the reply this fake was built with.
        override fun post(url: String, headers: Map<String, String>, body: String): JellyfinResponse {
            calls += url
            return JellyfinResponse(200, reply)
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

    private val playbackReply = """
        {
          "PlaySessionId": "ps-1",
          "MediaSources": [
            {"Id":"ms-1","Name":"1080p debrid","Path":"https://debrid.example/stream/abc","Container":"mkv",
             "Size":8000000000,"RequiredHttpHeaders":{"X-Api-Key":"debrid-key"},
             "MediaStreams":[{"Type":"Video","Index":0,"Height":1080}]},
            {"Id":"ms-2","Name":"720p","Path":"https://cdn.example/def","Container":"mp4",
             "MediaStreams":[{"Type":"Video","Index":0,"Height":720}]}
          ]
        }
    """.trimIndent()

    @Test
    fun `the play question asks for header-gated versions and no subtitle search`() {
        val open = JSONObject(jellyfinPlaybackInfoBody())
        assertTrue("a debrid source needing headers is only offered when asked for", open.getBoolean("EnableRequiredHttpHeaders"))
        assertTrue("the resolved versions come back, not the stubs an item page lists", open.getBoolean("IsPlayback"))
        assertTrue(open.getBoolean("SkipSubtitles"))
        assertFalse("a maximum quality streams at whatever the file is", open.has("MaxStreamingBitrate"))

        val capped = JSONObject(jellyfinPlaybackInfoBody(PlaybackQuality.Low.jellyfinMaxBitrateKbps()))
        assertEquals(1_500, capped.getInt("MaxStreamingBitrate"))
    }

    @Test
    fun `a version's own path plays and its headers never carry the server token`() {
        val transport = Recording(playbackReply)
        val prepared = source(transport).preparePlayback(item(), PlaybackQuality.Maximum)

        assertEquals(listOf("https://jelly.example/Items/m1/PlaybackInfo"), transport.calls)
        assertFalse("the token is a header, never a query parameter", transport.calls.any { it.contains("token-1") })
        assertEquals("https://debrid.example/stream/abc", prepared.url)
        assertEquals(mapOf("X-Api-Key" to "debrid-key"), prepared.headers)
        assertFalse(
            "the debrid host gets its own key and never the Jellyfin token",
            prepared.headers.keys.any { it.equals("X-Emby-Authorization", ignoreCase = true) },
        )
    }

    @Test
    fun `every version the server listed reaches the caller`() {
        val prepared = source(Recording(playbackReply)).preparePlayback(item(), PlaybackQuality.Maximum)

        assertEquals(listOf("ms-1", "ms-2"), prepared.versions.map { it.id })
        assertEquals(listOf(1080, 720), prepared.versions.map { it.height })
        assertEquals(listOf("1080p debrid", "720p"), prepared.versions.map { it.label })

        val chosen = source(Recording(playbackReply))
            .preparePlayback(item(), PlaybackQuality.Maximum, version = "ms-2")
        assertEquals("a chosen version is the one that plays", "https://cdn.example/def", chosen.url)
    }

    @Test
    fun `a version with no path streams through the play session the server named`() {
        val body = """{"PlaySessionId":"ps-1","MediaSources":[{"Id":"ms-1","Name":"1080p"}]}"""
        val prepared = source(Recording(body)).preparePlayback(item(), PlaybackQuality.Maximum)

        assertEquals(
            "https://jelly.example/Videos/m1/stream?static=true&mediaSourceId=ms-1&PlaySessionId=ps-1",
            prepared.url,
        )
        assertTrue(
            "a link on the server's own origin still authenticates",
            prepared.headers.keys.any { it.equals("X-Emby-Authorization", ignoreCase = true) },
        )
    }

    @Test
    fun `a server-origin transcode fallback carries the jellyfin authorization`() {
        val body = """
            {"PlaySessionId":"ps-1","MediaSources":[{"Id":"ms-1","Name":"1080p","Path":"https://cdn.example/movie.mkv",
             "TranscodingUrl":"/Videos/m1/stream?Static=true"}]}
        """.trimIndent()
        val queue = videoPlaybackQueue(listOf(item()), item(), source(Recording(body)), PlaybackQuality.Maximum)
        val entry = queue.entries.single()

        assertEquals("https://cdn.example/movie.mkv", entry.url)
        assertEquals("https://jelly.example/Videos/m1/stream?Static=true", entry.fallbackUrl)
        val scoped = videoPlaybackHeadersByOrigin(queue.entries)
        val server = scoped["https://jelly.example:443"].orEmpty()
        assertTrue(
            "the fallback on the server's own origin authenticates",
            server.keys.any { it.equals("X-Emby-Authorization", ignoreCase = true) },
        )
        assertTrue("with this connection's token", server.values.any { it.contains("token-1") })
        val debrid = scoped["https://cdn.example:443"].orEmpty()
        assertFalse(
            "the debrid origin never gets the Jellyfin token",
            debrid.keys.any { it.equals("X-Emby-Authorization", ignoreCase = true) },
        )
    }

    @Test
    fun `a relative media source path resolves against the server and keeps its authorization`() {
        val body = """
            {"PlaySessionId":"ps-1","MediaSources":[{"Id":"ms-1","Name":"1080p","Path":"/Videos/m1/stream?Static=true"}]}
        """.trimIndent()
        val prepared = source(Recording(body)).preparePlayback(item(), PlaybackQuality.Maximum)

        assertEquals("https://jelly.example/Videos/m1/stream?Static=true", prepared.url)
        assertTrue(
            "a server-relative path still authenticates on the server's origin",
            prepared.headers.keys.any { it.equals("X-Emby-Authorization", ignoreCase = true) },
        )
        assertEquals("https://jelly.example/Videos/m1/stream?Static=true", prepared.versions.single().url)

        val queue = videoPlaybackQueue(listOf(item()), item(), source(Recording(body)), PlaybackQuality.Maximum)
        val scoped = videoPlaybackHeadersByOrigin(queue.entries)
        assertTrue(
            scoped["https://jelly.example:443"].orEmpty().keys.any { it.equals("X-Emby-Authorization", ignoreCase = true) },
        )
    }

    @Test
    fun `the fallback is the transcode the server named, and nothing when it named none`() {
        val body = """
            {"PlaySessionId":"ps-1","MediaSources":[{"Id":"ms-1","Name":"1080p","Path":"https://cdn.example/def",
             "TranscodingUrl":"/Videos/m1/master.m3u8?MediaSourceId=ms-1&DeviceId=device-1"}]}
        """.trimIndent()
        val prepared = source(Recording(body)).preparePlayback(item(), PlaybackQuality.Maximum)
        assertEquals(
            "https://jelly.example/Videos/m1/master.m3u8?MediaSourceId=ms-1&DeviceId=device-1",
            prepared.fallbackUrl,
        )

        val directOnly = """{"PlaySessionId":"ps-1","MediaSources":[{"Id":"ms-1","Path":"https://cdn.example/def"}]}"""
        assertEquals(
            "a direct-play version has nothing to retry with",
            "",
            source(Recording(directOnly)).preparePlayback(item(), PlaybackQuality.Maximum).fallbackUrl,
        )
    }

    @Test
    fun `the chooser keeps the server's order and never prints an empty line`() {
        val body = """
            {"PlaySessionId":"ps-1","MediaSources":[
              {"Id":"ms-1","Name":"1080p debrid","Path":"https://cdn.example/a","Size":2147483648,"Bitrate":12000000,
               "aiostreams":{"resolution":"1080p","quality":"BluRay","visualTags":["HDR"],"audioTags":["DDP"],
                 "languages":["English"],"indexer":"Torrentio","releaseGroup":"GRP"}},
              {"Id":"m1","Name":"Media server","Type":"Placeholder","Container":"mp4",
               "aiostreams":{"notice":"No compatible stream"}},
              {"Id":"ms-3","Container":"mkv"}]}
        """.trimIndent()

        val rows = source(Recording(body)).preparePlayback(item(), PlaybackQuality.Maximum).versions

        assertEquals(listOf("ms-1", "m1", "ms-3"), rows.map { it.id })
        assertEquals("a source with an id and no path streams through the play session", listOf(true, false, true), rows.map { it.playable })
        assertEquals("1080p debrid", rows[0].label)
        assertTrue("the missing-field version still gets a row", rows[2].label.isNotBlank())
        assertTrue("and a link it can actually play", rows[2].url.isNotBlank())

        val facts = rows[0].details.joinToString(" · ")
        listOf("1080p", "BluRay", "HDR", "DDP", "English", "2.0 GB", "Torrentio", "GRP").forEach { fact ->
            assertTrue("the row carries $fact, got: $facts", facts.contains(fact))
        }
        rows.forEach { row ->
            assertTrue("a row never shows a blank line: ${row.details}", row.details.none { it.isBlank() })
            assertFalse("and never an empty separator: ${row.details}", row.details.joinToString(" · ").contains("·  ·"))
        }
    }

    @Test
    fun `a notice row says why nothing plays instead of pretending to be a version`() {
        val notice = """
            {"PlaySessionId":"ps-1","MediaSources":[
              {"Id":"m1","Name":"Media server","Type":"Placeholder","Protocol":"Http","Container":"mp4",
               "Path":"https://jelly.example/notice?reason=none","aiostreams":{"notice":"/notice"}}]}
        """.trimIndent()
        val failure = assertThrows(JellyfinError.NoCompatibleStream::class.java) {
            source(Recording(notice)).preparePlayback(item(), PlaybackQuality.Maximum)
        }
        assertTrue(failure.message.orEmpty().contains("no compatible stream"))

        val refused = assertThrows(JellyfinError.NoCompatibleStream::class.java) {
            source(Recording("""{"ErrorCode":"NoCompatibleStream","MediaSources":[]}"""))
                .preparePlayback(item(), PlaybackQuality.Maximum)
        }
        assertTrue(refused.message.orEmpty().contains("no compatible stream"))
    }

    @Test
    fun `a stream the server goes on to refuse is still a server failure`() {
        val failure = assertThrows(JellyfinError.NoCompatibleStream::class.java) {
            source(Recording("""{"Message":"no playable stream"}""")).preparePlayback(item(), PlaybackQuality.Maximum)
        }
        assertFalse(failure.message.orEmpty().contains("token-1"))
    }

    @Test
    fun `an expired session asks for a sign-in rather than reporting the title`() {
        val transport = object : JellyfinTransport {
            override fun get(url: String, headers: Map<String, String>) = JellyfinResponse(401, "")
            override fun post(url: String, headers: Map<String, String>, body: String) = JellyfinResponse(401, "{}")
            override fun delete(url: String, headers: Map<String, String>) = JellyfinResponse(204, "")
        }
        assertThrows(JellyfinError.Auth::class.java) {
            source(transport).preparePlayback(item(), PlaybackQuality.Maximum)
        }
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
