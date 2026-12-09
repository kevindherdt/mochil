package net.kdhmedia.mochil.jellyfin

import java.net.URI
import java.net.URLDecoder
import java.nio.charset.StandardCharsets
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * Every Jellyfin request is a URL this file pins, because the shape of that URL is the difference between "the library
 * shows up" and "an empty grid with no error": the wrong `Recursive`, the missing `ParentId` and the sort order are all
 * silent on the wire.
 *
 * The token rule is asserted here too: no builder may put it in the query, so nothing that ends up in a URL, a log or a
 * redirect can carry it.
 */
class JellyfinApiTest {

    private fun query(url: String): Map<String, String> =
        URI(url).rawQuery.orEmpty().split('&').filter(String::isNotBlank).associate {
            URLDecoder.decode(it.substringBefore('='), StandardCharsets.UTF_8) to
                URLDecoder.decode(it.substringAfter('=', ""), StandardCharsets.UTF_8)
        }

    private fun path(url: String): String = url.substringBefore('?')

    @Test
    fun `a library page names the view, the type, the order and the page`() {
        val url = jellyfinItemsUrl("https://host", "u1", "v1", "Movie", "", 0)
        val query = query(url)
        assertEquals("https://host/Users/u1/Items", path(url))
        assertEquals("v1", query["ParentId"])
        assertEquals("Movie", query["IncludeItemTypes"])
        assertEquals("true", query["Recursive"])
        assertEquals("SortName", query["SortBy"])
        assertEquals("60", query["Limit"])
        assertEquals("0", query["StartIndex"])
        assertFalse("no search term was asked for", query.containsKey("searchTerm"))
    }

    @Test
    fun `a search adds the term and keeps the page`() {
        val url = jellyfinItemsUrl("https://host", "u1", "v1", "Movie", " the wire ", 120)
        val query = query(url)
        assertEquals("the wire", query["searchTerm"])
        assertEquals("120", query["StartIndex"])
        assertEquals("60", query["Limit"])
    }

    @Test
    fun `episodes are asked for by series and season`() {
        val url = jellyfinEpisodesUrl("https://host", "u1", "s1", 2, 60)
        val query = query(url)
        assertEquals("https://host/Shows/s1/Episodes", path(url))
        assertEquals("u1", query["userId"])
        assertEquals("2", query["season"])
        assertEquals("60", query["StartIndex"])
        assertEquals("60", query["Limit"])
    }

    @Test
    fun `a series without a season asks for every episode`() {
        assertFalse("no season filter means the whole series", query(jellyfinEpisodesUrl("https://host", "u1", "s1", null, 0)).containsKey("season"))
    }

    @Test
    fun `resume asks for videos in this view`() {
        val url = jellyfinResumeUrl("https://host", "u1", "v1")
        val query = query(url)
        assertEquals("https://host/Users/u1/Items/Resume", path(url))
        assertEquals("v1", query["ParentId"])
        assertEquals("Video", query["MediaTypes"])
        assertEquals("12", query["Limit"])
    }

    @Test
    fun `details read one item`() {
        assertEquals("https://host/Users/u1/Items/m1", jellyfinDetailsUrl("https://host", "u1", "m1"))
    }

    @Test
    fun `artwork asks for a scaled image, never the original`() {
        val url = jellyfinImageUrl("https://host", "m1", "tag1", 440)
        val query = query(url)
        assertEquals("https://host/Items/m1/Images/Primary", path(url))
        assertEquals("tag1", query["tag"])
        assertEquals("440", query["maxHeight"])
        assertFalse("the original is not what a card asks for", query.containsKey("maxWidth"))
    }

    @Test
    fun `values are escaped, and no builder carries the token`() {
        val url = jellyfinItemsUrl("https://host", "u1", "v 1", "Movie", "a&b", 0)
        assertTrue(url, URI(url).rawQuery.contains("ParentId=v%201"))
        assertTrue(url, URI(url).rawQuery.contains("searchTerm=a%26b"))
        assertEquals("v 1", query(url)["ParentId"])
        listOf(
            jellyfinItemsUrl("https://host", "u1", "v1", "Movie", "", 0),
            jellyfinEpisodesUrl("https://host", "u1", "s1", 1, 0),
            jellyfinResumeUrl("https://host", "u1", "v1"),
            jellyfinDetailsUrl("https://host", "u1", "m1"),
            jellyfinImageUrl("https://host", "m1", "tag1", 440),
            jellyfinStreamUrl("https://host", "m1"),
        ).forEach { builder ->
            assertFalse(builder, builder.contains("api_key"))
            assertFalse(builder, builder.contains("Token="))
        }
    }

    @Test
    fun `the view id comes out of a library id`() {
        assertEquals("v1", jellyfinViewId("jellyfin:abc:v1"))
        assertNull(jellyfinViewId("jellyfin:abc"))
        assertNull(jellyfinViewId("movies"))
    }
}
