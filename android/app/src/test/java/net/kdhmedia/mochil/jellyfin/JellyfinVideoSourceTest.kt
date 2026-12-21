package net.kdhmedia.mochil.jellyfin

import net.kdhmedia.mochil.playback.PlaybackQuality
import net.kdhmedia.mochil.video.VideoItem
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner

/**
 * The Jellyfin source as the grid and the player use it: pages, shows, details and the two failure modes that matter
 * (an expired key and a server that answers with junk).
 */
@RunWith(RobolectricTestRunner::class)
class JellyfinVideoSourceTest {

    private class RecordingTransport(private val answer: (String) -> JellyfinResponse) : JellyfinTransport {
        val urls = mutableListOf<String>()
        val headers = mutableListOf<Map<String, String>>()
        val bodies = mutableListOf<String>()
        /** When set, a POST is answered from its body: PlaybackInfo replies differ by whether `AllVersions` was asked. */
        var postAnswer: ((String) -> JellyfinResponse)? = null
        override fun get(url: String, headers: Map<String, String>): JellyfinResponse =
            answer(url).also { urls += url; this.headers += headers }
        override fun post(url: String, headers: Map<String, String>, body: String): JellyfinResponse =
            (postAnswer?.invoke(body) ?: answer(url)).also { urls += url; this.headers += headers; bodies += body }
        override fun delete(url: String, headers: Map<String, String>): JellyfinResponse =
            answer(url).also { urls += url; this.headers += headers }
    }

    private val connection = JellyfinConnection(
        id = "abc",
        name = "jelly.example",
        serverUrl = "https://jelly.example/",
        userId = "user-1",
        deviceId = "device-1",
        accessToken = "token-1",
    )
    private val libraryId = "jellyfin:abc:v1"

    /** 300 movies, pages of 60 at a time: five pages, the fifth one offers nothing after it. */
    private fun moviePage(url: String): String {
        val start = Regex("[?&]StartIndex=(\\d+)").find(url)?.groupValues?.get(1)?.toInt() ?: 0
        val limit = Regex("[?&]Limit=(\\d+)").find(url)?.groupValues?.get(1)?.toInt() ?: 60
        val items = JSONArray()
        for (index in start until minOf(start + limit, 300)) {
            items.put(
                JSONObject()
                    .put("Id", "m$index")
                    .put("Name", "Movie $index")
                    .put("RunTimeTicks", 7_200_000_000L)
                    .put("ImageTags", JSONObject().put("Primary", "t$index")),
            )
        }
        return JSONObject().put("Items", items).put("TotalRecordCount", 300).toString()
    }

    private fun source(transport: JellyfinTransport) = JellyfinVideoSource(connection, transport)

    @Test
    fun `the first page is sixty items and offers the next`() {
        val transport = RecordingTransport { JellyfinResponse(200, moviePage(it)) }
        val page = source(transport).videos(libraryId)
        assertEquals(60, page.items.size)
        assertEquals(60, page.nextOffset)
        assertEquals("Movie 0", page.items.first().title)
        assertTrue(transport.urls.single(), transport.urls.single().contains("StartIndex=0"))
    }

    @Test
    fun `a poster row asks for twenty titles and for the catalog's own search`() {
        val transport = RecordingTransport { JellyfinResponse(200, moviePage(it)) }

        val page = source(transport).browseVideos(libraryId, limit = 20, query = "heat")

        assertEquals(20, page.items.size)
        val url = transport.urls.single()
        assertTrue(url, url.contains("Limit=20"))
        assertTrue(url, url.contains("StartIndex=0"))
        assertTrue(url, url.contains("searchTerm=heat"))
        assertTrue(url, url.contains("ParentId=v1"))
    }

    @Test
    fun `the last page offers nothing after it`() {
        val transport = RecordingTransport { JellyfinResponse(200, moviePage(it)) }
        val page = source(transport).videos(libraryId, offset = 240)
        assertEquals(60, page.items.size)
        assertNull(page.nextOffset)
        assertEquals("m240", page.items.first().id)
    }

    @Test
    fun `an item listing asks for collections as well as films`() {
        // A `boxsets` view holds BoxSet folders, and `/Items` drops every entry whose type was not requested, so a
        // films-only request would answer a collection catalog empty and its grid would never open. A films view
        // cannot return a BoxSet instead: items are scoped by ParentId.
        val transport = RecordingTransport { JellyfinResponse(200, moviePage(it)) }
        source(transport).videos(libraryId)
        source(transport).browseVideos(libraryId, limit = 20)

        transport.urls.forEach { url ->
            val query = java.net.URI(url).rawQuery.orEmpty()
            assertEquals("Movie,BoxSet", java.net.URLDecoder.decode(Regex("IncludeItemTypes=([^&]*)").find(query)!!.groupValues[1], "UTF-8"))
            assertEquals("v1", java.net.URLDecoder.decode(Regex("ParentId=([^&]*)").find(query)!!.groupValues[1], "UTF-8"))
        }
    }

    @Test
    fun `a series listing asks for series, not episodes`() {
        val body = JSONObject()
            .put("Items", JSONArray().put(JSONObject().put("Id", "s1").put("Name", "The Wire").put("ChildCount", 5).put("RecursiveItemCount", 60)))
            .put("TotalRecordCount", 1)
            .toString()
        val transport = RecordingTransport { JellyfinResponse(200, body) }
        val page = source(transport).shows(libraryId)
        assertTrue(transport.urls.single(), transport.urls.single().contains("IncludeItemTypes=Series"))
        assertEquals("The Wire", page.items.single().name)
        assertEquals(60, page.items.single().count)
    }

    @Test
    fun `details read the series the show page named`() {
        val body = """
            {"Id":"s1","Name":"The Wire","Genres":["Crime"],"RunTimeTicks":33000000000,"OfficialRating":"TV-MA"}
        """.trimIndent()
        val transport = RecordingTransport { JellyfinResponse(200, body) }
        val details = source(transport).details(libraryId, show = "s1", itemId = null)
        assertEquals(listOf("Crime"), details.genres)
        assertEquals(55, details.runtimeMinutes)
        assertEquals("TV-MA", details.certification)
        assertEquals("https://jelly.example/Users/user-1/Items/s1", transport.urls.single())
    }

    @Test
    fun `every request carries the key in a header and never in the URL`() {
        val transport = RecordingTransport { JellyfinResponse(200, moviePage(it)) }
        val source = source(transport)
        source.videos(libraryId)
        source.continueWatching(libraryId)
        assertTrue(transport.urls.none { it.contains("token-1") })
        assertTrue(transport.headers.all { (it["X-Emby-Authorization"] ?: "").contains("Token=\"token-1\"") })
    }

    @Test
    fun `a 401 says the session expired`() {
        val transport = RecordingTransport { JellyfinResponse(401, "") }
        val failure = runCatching { source(transport).videos(libraryId) }.exceptionOrNull()
        assertEquals("Jellyfin session expired — sign in again.", failure?.message)
    }

    @Test
    fun `a server that answers with something else is reported, not drawn`() {
        val transport = RecordingTransport { JellyfinResponse(200, "<html>not jellyfin</html>") }
        val failure = runCatching { source(transport).videos(libraryId) }.exceptionOrNull()
        assertTrue(failure is JellyfinError.BadResponse)
    }

    @Test
    fun `artwork is resolved against the server and a title is playable before it is asked about`() {
        val transport = RecordingTransport { JellyfinResponse(200, moviePage(it)) }
        val source = source(transport)
        val item = source.videos(libraryId).items.first()
        assertEquals("https://jelly.example/Images/x.png", source.artworkUrl("/Images/x.png"))
        assertEquals(item.streamPath, source.streamUrl(item, PlaybackQuality.Maximum))
        assertTrue(item.playable)
        assertTrue(item.streamPath, item.streamPath.startsWith("https://jelly.example/Videos/m0/stream"))
        assertTrue(
            "this server names the version to play per title, so nothing plays until it has been asked",
            source.requiresPlaybackPreparation,
        )
        assertEquals(
            "a direct stream that fails is a failure; the old master.m3u8 guess answered 501 here",
            "",
            source.fallbackUrl(item, PlaybackQuality.Low),
        )
        assertTrue(source.artworkAuthorization.orEmpty().contains("Token=\"token-1\""))
    }

    @Test
    fun `a source resolves only keys that name its own server`() {
        val transport = RecordingTransport { JellyfinResponse(200, moviePage(it)) }
        val sources = JellyfinVideoSources({ listOf(connection) }, transport)
        assertNull(sources.sourceFor("jellyfin:def"))
        assertNull(sources.sourceFor("mochil"))
        assertEquals("jellyfin:abc", sources.sourceFor("jellyfin:abc")?.key)
        assertEquals("jellyfin:abc", sources.sourceFor("jellyfin:abc:extra")?.key)
    }

    private val movie = VideoItem(
        id = "m1", libraryId = libraryId, title = "The Odyssey", show = "", season = 0, episode = 0,
        durationSeconds = 7080.0, artworkPath = "", streamPath = "", hlsPath = "", resumeSeconds = 0.0,
        subtitles = emptyList(),
    )

    private fun copies(vararg ids: String): String {
        val sources = ids.joinToString(",") { """{"Id":"$it","Name":"$it","Path":"https://cdn.example/$it"}""" }
        return """{"PlaySessionId":"ps-1","MediaSources":[$sources]}"""
    }

    private val refusal = """{"ErrorCode":"NoCompatibleStream","MediaSources":[]}"""

    private fun versionsFrom(full: JellyfinResponse, plain: JellyfinResponse): Pair<List<String>, List<Boolean>> {
        val transport = RecordingTransport { JellyfinResponse(200, "{}") }
        transport.postAnswer = { body -> if (body.contains("AllVersions")) full else plain }
        val rows = source(transport).listVersions(movie, PlaybackQuality.Maximum)
        return rows.map { it.id } to transport.bodies.map { it.contains("AllVersions") }
    }

    @Test
    fun `the chooser asks for every copy first, then the plain list, and keeps the fuller one`() {
        val (ids, asked) = versionsFrom(JellyfinResponse(200, copies("a", "b", "c")), JellyfinResponse(200, copies("a")))
        assertEquals(listOf("a", "b", "c"), ids)
        assertEquals(listOf(true, false), asked)
    }

    @Test
    fun `a refused full request falls back to the plain one`() {
        val (ids, _) = versionsFrom(JellyfinResponse(404, refusal), JellyfinResponse(200, copies("a", "b")))
        assertEquals(listOf("a", "b"), ids)
    }

    @Test
    fun `a full reply that is only a notice falls back to the plain one`() {
        val notice = """{"PlaySessionId":"ps-1","MediaSources":[{"Id":"n","Name":"Media server","Type":"Placeholder","aiostreams":{"notice":"nothing"}}]}"""
        val (ids, _) = versionsFrom(JellyfinResponse(200, notice), JellyfinResponse(200, copies("a", "b")))
        assertEquals(listOf("a", "b"), ids)
    }

    @Test
    fun `a full reply with fewer copies than the plain one loses to it`() {
        val (ids, _) = versionsFrom(JellyfinResponse(200, copies("a")), JellyfinResponse(200, copies("a", "b", "c")))
        assertEquals(listOf("a", "b", "c"), ids)
    }

    @Test
    fun `when both requests fail the server's reason reaches the person`() {
        val transport = RecordingTransport { JellyfinResponse(200, "{}") }
        transport.postAnswer = { JellyfinResponse(404, refusal) }
        val failure = assertThrows(JellyfinError.NoCompatibleStream::class.java) {
            source(transport).listVersions(movie, PlaybackQuality.Maximum)
        }
        assertTrue(failure.message.orEmpty().contains("no compatible stream"))
        assertEquals(2, transport.bodies.size)
    }
}
