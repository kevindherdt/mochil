package net.kdhmedia.mochil.video

import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Test

/**
 * "Continue Playing" on a server's browse tab is what is part-way through in any catalog of that tab: films under
 * Movies, one card per show under Series, and never an error because one view was down.
 */
class VideoBrowseContinueTest {
    private fun catalog(id: String) = VideoCatalog(libraryId = id, name = id, kind = "movies", count = 1)

    private fun item(id: String, show: String = "") = VideoItem(
        id, "lib", id, show, 0, 0, 3600.0, "", "/s", "", 1800.0, emptyList(),
    )

    private fun resume(series: Boolean, vararg answers: Pair<String, List<VideoItem>>) = runBlocking {
        val byCatalog = answers.toMap()
        videoBrowseContinue(answers.map { catalog(it.first) }, series) { byCatalog.getValue(it.libraryId) }
    }

    @Test
    fun `the Movies tab keeps films and drops episodes`() {
        val rows = resume(false, "a" to listOf(item("heat"), item("e1", show = "Show")))

        assertEquals(listOf("heat"), rows.map { it.id })
    }

    @Test
    fun `the Series tab keeps one card per show`() {
        val rows = resume(true, "a" to listOf(item("e1", "Show"), item("e2", "Show"), item("f", "Other"), item("heat")))

        assertEquals(listOf("e1", "f"), rows.map { it.id })
    }

    @Test
    fun `a title in two catalogs appears once and catalog order is kept`() {
        val rows = resume(false, "a" to listOf(item("heat"), item("ronin")), "b" to listOf(item("ronin"), item("alien")))

        assertEquals(listOf("heat", "ronin", "alien"), rows.map { it.id })
    }

    @Test
    fun `a catalog that fails does not take the row down`() = runBlocking {
        val rows = videoBrowseContinue(listOf(catalog("dead"), catalog("ok")), series = false) {
            if (it.libraryId == "dead") error("HTTP 500") else listOf(item("heat"))
        }

        assertEquals(listOf("heat"), rows.map { it.id })
    }

    @Test
    fun `the row is capped`() {
        val rows = runBlocking {
            videoBrowseContinue(listOf(catalog("a")), series = false, limit = 3) { (1..10).map { n -> item("m$n") } }
        }

        assertEquals(3, rows.size)
    }
}
