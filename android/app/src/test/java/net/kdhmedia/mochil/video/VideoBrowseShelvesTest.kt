package net.kdhmedia.mochil.video

import java.util.concurrent.atomic.AtomicInteger
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.toList
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * A server's browse page is one row per catalog, and the rules here are what keep that from becoming nine requests
 * behind one spinner or a heading over an empty row.
 *
 * Three things are load-bearing: every catalog is asked exactly once (a row that re-asked on every emission would turn
 * a page into a request storm), a catalog that fails or answers empty is absent from the page instead of drawn as a
 * broken row, and a row appears as soon as it lands even while another catalog is still out — the slowest view does not
 * get to hold up the page.
 */
class VideoBrowseShelvesTest {

    private fun catalog(id: String, name: String) = VideoCatalog(libraryId = id, name = name, kind = "movies", count = 1)

    private fun item(id: String, libraryId: String) = VideoItem(
        id = id,
        libraryId = libraryId,
        title = id,
        show = "",
        season = 0,
        episode = 0,
        durationSeconds = 0.0,
        artworkPath = "",
        streamPath = "/stream",
        hlsPath = "",
        resumeSeconds = 0.0,
        subtitles = emptyList(),
    )

    @Test
    fun `no more than three catalogs are out at once however many there are`() = runBlocking {
        val catalogs = (1..9).map { catalog("c$it", "Row $it") }
        val running = AtomicInteger()
        val peak = AtomicInteger()

        val emissions = videoBrowseShelves(catalogs) { row ->
            peak.accumulateAndGet(running.incrementAndGet(), ::maxOf)
            kotlinx.coroutines.delay(20)
            running.decrementAndGet()
            VideoBrowseShelf(row, items = listOf(item(row.libraryId, row.libraryId)))
        }.toList()

        assertEquals(9, emissions.last().size)
        assertTrue("peak ${peak.get()}", peak.get() in 1..3)
    }

    @Test
    fun `one request per catalog and one row per catalog that answered`() = runBlocking {
        val catalogs = listOf(catalog("popular", "Popular"), catalog("netflix", "Netflix"), catalog("hbo", "HBO Max"))
        val asked = AtomicInteger()

        val emissions = videoBrowseShelves(catalogs) { row ->
            asked.incrementAndGet()
            VideoBrowseShelf(row, items = listOf(item(row.libraryId, row.libraryId)))
        }.toList()

        assertEquals("each catalog is asked exactly once", 3, asked.get())
        assertEquals(3, emissions.size)
        assertEquals(
            "rows stay in the server's catalog order however they land",
            listOf("popular", "netflix", "hbo"),
            emissions.last().map { it.catalog.libraryId },
        )
    }

    @Test
    fun `a catalog that fails draws no row and leaves the others alone`() = runBlocking {
        val catalogs = listOf(catalog("popular", "Popular"), catalog("netflix", "Netflix"), catalog("hbo", "HBO Max"))

        val emissions = videoBrowseShelves(catalogs) { row ->
            if (row.libraryId == "netflix") error("HTTP 500 from the view")
            VideoBrowseShelf(row, items = listOf(item(row.libraryId, row.libraryId)))
        }.toList()

        assertEquals(listOf("popular", "hbo"), emissions.last().map { it.catalog.libraryId })
    }

    @Test
    fun `a catalog that answers empty draws no row`() = runBlocking {
        val catalogs = listOf(catalog("popular", "Popular"), catalog("empty", "Empty view"))

        val emissions = videoBrowseShelves(catalogs) { row ->
            VideoBrowseShelf(row, items = emptyList())
        }.toList()

        assertTrue("no rows at all is an empty page, not a heading over nothing", emissions.isEmpty())
    }

    @Test
    fun `a row is drawn before a slow catalog answers`() = runBlocking {
        val slow = CompletableDeferred<Unit>()
        val flow = videoBrowseShelves(listOf(catalog("popular", "Popular"), catalog("slow", "Slow view"))) { row ->
            if (row.libraryId == "slow") slow.await()
            VideoBrowseShelf(row, items = listOf(item(row.libraryId, row.libraryId)))
        }

        val first = withTimeout(5_000) { flow.first() }

        assertEquals(
            "the page paints with the rows that landed instead of waiting for the slowest view",
            listOf("popular"),
            first.map { it.catalog.libraryId },
        )
        slow.complete(Unit)
        Unit
    }
}
