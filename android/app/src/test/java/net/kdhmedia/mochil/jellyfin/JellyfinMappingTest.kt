package net.kdhmedia.mochil.jellyfin

import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner

/**
 * Jellyfin's payloads mapped onto the models the video screens already speak. A unit slip here shows as a card with no
 * runtime, a resume bar that never moves or a poster the size of an original JPEG flown to the phone.
 */
@RunWith(RobolectricTestRunner::class)
class JellyfinMappingTest {

    private val connection = JellyfinConnection(
        id = "abc",
        name = "jelly.example",
        serverUrl = "https://jelly.example",
        userId = "user-1",
        deviceId = "device-1",
        accessToken = "token-1",
    )
    private val libraryId = "jellyfin:abc:v1"

    private fun movie(played: Boolean = false) = JSONObject(
        """
        {"Id":"m1","Name":"Alien","Type":"Movie","RunTimeTicks":72000000000,"ProductionYear":1979,
         "Overview":"A crew answers a signal.","ImageTags":{"Primary":"tag1"},
         "UserData":{"PlaybackPositionTicks":600000000,"Played":$played},
         "MediaSources":[{"MediaStreams":[{"Type":"Audio","Height":0},{"Type":"Video","Height":1080}]}]}
        """.trimIndent(),
    )

    private fun episode() = JSONObject(
        """
        {"Id":"e1","Name":"The Target","Type":"Episode","SeriesName":"The Wire","SeriesId":"s1",
         "IndexNumber":4,"ParentIndexNumber":2,"RunTimeTicks":36000000000,
         "ImageTags":{"Primary":"atag"},"UserData":{"PlaybackPositionTicks":0,"Played":false}}
        """.trimIndent(),
    )

    private fun series() = JSONObject(
        """
        {"Id":"s1","Name":"The Wire","Type":"Series","ChildCount":5,"RecursiveItemCount":60,
         "RecursiveUnplayedItemCount":50,"ProductionYear":2002,"Overview":"Baltimore.",
         "ImageTags":{"Primary":"s1tag"}}
        """.trimIndent(),
    )

    @Test
    fun `a movie carries its runtime, its place and its library`() {
        val item = jellyfinItem(movie(), connection, libraryId)
        assertEquals("m1", item.id)
        assertEquals(libraryId, item.libraryId)
        assertEquals("Alien", item.title)
        assertEquals(7200.0, item.durationSeconds, 0.001)
        assertEquals(60.0, item.resumeSeconds, 0.001)
        assertFalse(item.finished)
        assertEquals(1979, item.year)
        assertEquals("A crew answers a signal.", item.overview)
        assertEquals(1080, item.videoHeight)
        assertTrue("a static stream is what the card calls Direct Play", item.directPlay)
        assertTrue("a static stream is what the player opens", item.streamPath.isNotBlank())
    }

    @Test
    fun `a boxset is a folder, so it is tappable but offers nothing to play`() {
        // A collection is a folder of titles. The server has no /Videos/{id}/stream for it, so a stream path here would
        // be a Play button that answers 404; the card opens the members instead (VideoScreen's openOrPlay).
        val boxset = JSONObject(
            """
            {"Id":"b1","Name":"Alien Collection","Type":"BoxSet","ChildCount":4,"ImageTags":{"Primary":"btag"},
             "MediaSources":[{"MediaStreams":[{"Type":"Video","Height":1080}]}]}
            """.trimIndent(),
        )
        val item = jellyfinItem(boxset, connection, libraryId)

        assertEquals("Alien Collection", item.title)
        assertTrue("a folder is opened, and only [folder] decides that", item.folder)
        assertFalse("a folder has no file, so there is nothing to play", item.playable)
        assertEquals("", item.streamPath)
        assertTrue(item.subtitles.isEmpty())
        assertFalse(item.directPlay)
        assertTrue("the poster still loads", item.artworkPath.contains("/Items/b1/Images/Primary"))
    }

    @Test
    fun `an ordinary movie is not a folder`() {
        val item = jellyfinItem(movie(), connection, libraryId)
        assertFalse(item.folder)
        assertTrue(item.playable)
    }

    @Test
    fun `a played movie is finished`() {
        assertTrue(jellyfinItem(movie(played = true), connection, libraryId).finished)
    }

    @Test
    fun `artwork is a scaled image, not the original`() {
        val artwork = jellyfinItem(movie(), connection, libraryId).artworkPath
        assertTrue(artwork, artwork.startsWith("https://jelly.example/Items/m1/Images/Primary"))
        assertTrue(artwork, artwork.contains("maxHeight="))
        assertTrue(artwork, artwork.contains("tag=tag1"))
    }

    @Test
    fun `a listing without an image tag still names its poster`() {
        val untagged = movie().apply { remove("ImageTags") }
        val artwork = jellyfinItem(untagged, connection, libraryId).artworkPath
        assertTrue(artwork, artwork.startsWith("https://jelly.example/Items/m1/Images/Primary"))
        assertTrue(artwork, artwork.contains("maxHeight="))
        assertFalse("the tag busts the cache, it does not identify the image", artwork.contains("tag="))
    }

    @Test
    fun `a series without an image tag still names its poster`() {
        val untagged = series().apply { remove("ImageTags") }
        val artwork = jellyfinShow(untagged, connection, libraryId).artworkPath
        assertTrue(artwork, artwork.startsWith("https://jelly.example/Items/s1/Images/Primary"))
        assertFalse(artwork.contains("tag="))
    }

    @Test
    fun `a backdrop is named by its id, and a tag only busts the cache`() {
        val untagged = jellyfinItem(movie(), connection, libraryId).backdropPath
        assertTrue(untagged, untagged.startsWith("https://jelly.example/Items/m1/Images/Backdrop/0?"))
        assertTrue(untagged, untagged.contains("maxWidth="))
        assertFalse("a listing that omits the tag still has the picture", untagged.contains("tag="))

        val tagged = movie().apply { put("BackdropImageTags", JSONArray().put("bd1")) }
        assertTrue(jellyfinItem(tagged, connection, libraryId).backdropPath.contains("tag=bd1"))
    }

    @Test
    fun `an episode carries its series, season and number`() {
        val item = jellyfinItem(episode(), connection, libraryId)
        assertEquals("The Wire", item.title)
        assertEquals("The Target", item.episodeTitle)
        assertEquals("The Wire", item.show)
        assertEquals(2, item.season)
        assertEquals(4, item.episode)
        assertEquals("The Target", item.displayTitle)
    }

    @Test
    fun `a series counts the episodes under it`() {
        val show = jellyfinShow(series(), connection, libraryId)
        assertEquals("The Wire", show.name)
        assertEquals("s1", show.itemId)
        assertEquals("s1", show.sourceName)
        assertEquals(60, show.count)
        assertEquals(10, show.watchedCount)
        assertTrue("seasons are read from the server when a show is opened", show.seasons.isEmpty())
        assertEquals(2002, show.year)
        assertTrue(show.artworkPath.contains("/Items/s1/Images/Primary"))
    }

    @Test
    fun `the next page is offered only when there is one`() {
        assertEquals(60, jellyfinNextOffset(total = 300, start = 0, count = 60))
        assertEquals(240, jellyfinNextOffset(total = 300, start = 180, count = 60))
        assertNull(jellyfinNextOffset(total = 300, start = 240, count = 60))
        assertNull(jellyfinNextOffset(total = 0, start = 0, count = 0))
    }

    @Test
    fun `details read genres, runtime, rating and cast`() {
        val details = jellyfinDetails(
            JSONObject(
                """
                {"Id":"m1","Genres":["Horror","Sci-Fi"],"RunTimeTicks":72000000000,"OfficialRating":"R",
                 "CommunityRating":8.4,
                 "People":[{"Name":"Sigourney Weaver","Type":"Actor","Role":"Ripley","Id":"p1","PrimaryImageTag":"pt1"},
                           {"Name":"Ridley Scott","Type":"Director","Id":"p2"}]}
                """.trimIndent(),
            ),
            connection,
        )
        assertEquals(listOf("Horror", "Sci-Fi"), details.genres)
        assertEquals(120, details.runtimeMinutes)
        assertEquals("R", details.certification)
        assertEquals(8.4, details.rating, 0.001)
        assertEquals(1, details.cast.size)
        assertEquals("Sigourney Weaver", details.cast.first().name)
        assertEquals("Ripley", details.cast.first().character)
        assertTrue(details.cast.first().portraitPath.contains("pt1"))
    }

    @Test
    fun `a page of two movies maps in order and keeps the total`() {
        val body = JSONObject()
            .put("Items", JSONArray().put(movie()).put(movie().put("Id", "m2").put("Name", "Aliens")))
            .put("TotalRecordCount", 300)
        val items = jellyfinItems(body).map { json -> jellyfinItem(json, connection, libraryId) }
        assertEquals(listOf("m1", "m2"), items.map { it.id })
        assertEquals(listOf("Alien", "Aliens"), items.map { it.title })
    }
}
