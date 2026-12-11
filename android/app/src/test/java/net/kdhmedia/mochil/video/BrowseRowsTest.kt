package net.kdhmedia.mochil.video

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * The rules of the poster-row page, which the phone and the television both draw: which tab opens, which catalogs are
 * rows, what the person hid or reordered, and what sits above the rows.
 */
class BrowseRowsTest {
    private fun catalog(id: String, name: String) = VideoCatalog("jellyfin:s:$id", name, "movies", 5)

    private val popular = catalog("popular", "Popular")
    private val trending = catalog("trending", "Trending")
    private val netflix = catalog("netflix", "Netflix")
    private val year = catalog("year", "By Year")
    private val language = catalog("lang", "Language")
    private val all = listOf(popular, year, trending, language, netflix)

    private fun item(id: String) = VideoItem(id, "jellyfin:s:popular", id, "", 0, 0, 0.0, "", "/s", "", 0.0, emptyList())

    // --- tab selection ---

    @Test fun `Series opens when asked for and the server has series`() = assertTrue(browseSeriesTab(true, hasMovies = true, hasSeries = true))

    @Test fun `a Series request falls back to Movies when the server has no series`() = assertFalse(browseSeriesTab(true, hasMovies = true, hasSeries = false))

    @Test fun `a server with only series opens on Series whatever was asked`() = assertTrue(browseSeriesTab(false, hasMovies = false, hasSeries = true))

    @Test fun `a server with nothing opens on Movies and shows nothing`() = assertFalse(browseSeriesTab(true, hasMovies = false, hasSeries = false))

    // --- which catalogs are rows ---

    @Test fun `filter catalogs are behind Filters and never rows`() {
        val page = browsePage(all)

        assertEquals(listOf(popular, trending, netflix), page.rows)
        assertEquals(listOf(year, language), page.filters)
    }

    @Test fun `by default every row shows in the server's order`() {
        val page = browsePage(all, BrowseRowSettings())

        assertEquals(page.rows, page.editable)
        assertEquals(listOf("Popular", "Trending", "Netflix"), page.rows.map { it.name })
    }

    @Test fun `a hidden row leaves the page but stays in the list that edits it`() {
        val page = browsePage(all, BrowseRowSettings(hidden = setOf(trending.libraryId)))

        assertEquals(listOf(popular, netflix), page.rows)
        assertEquals(listOf(popular, trending, netflix), page.editable)
    }

    @Test fun `a saved order wins and a catalog the server added later follows it`() {
        val settings = BrowseRowSettings(order = listOf(netflix.libraryId, popular.libraryId))

        val page = browsePage(all, settings)

        assertEquals(listOf(netflix, popular, trending), page.rows)
    }

    @Test fun `a saved id the server no longer has is ignored`() {
        val settings = BrowseRowSettings(hidden = setOf("gone"), order = listOf("gone", trending.libraryId))

        assertEquals(listOf(trending, popular, netflix), browsePage(all, settings).rows)
    }

    @Test fun `hiding a filter catalog changes nothing, they were never rows`() {
        val page = browsePage(all, BrowseRowSettings(hidden = setOf(year.libraryId)))

        assertEquals(listOf(year, language), page.filters)
        assertEquals(3, page.rows.size)
    }

    // --- changing the choice ---

    @Test fun `toggling hides a row and toggling again shows it`() {
        val hidden = BrowseRowSettings().toggled(popular.libraryId)
        assertEquals(setOf(popular.libraryId), hidden.hidden)
        assertEquals(emptySet<String>(), hidden.toggled(popular.libraryId).hidden)
    }

    @Test fun `moving a row stores the whole order so a later catalog cannot slip between`() {
        val editable = browsePage(all).editable

        val moved = BrowseRowSettings().moved(editable, netflix.libraryId, -2)

        assertEquals(listOf(netflix, popular, trending).map { it.libraryId }, moved.order)
        assertEquals(listOf(netflix, popular, trending), browsePage(all, moved).rows)
    }

    @Test fun `moving past either end stops at the end`() {
        val editable = browsePage(all).editable

        assertEquals(editable.map { it.libraryId }, BrowseRowSettings().moved(editable, popular.libraryId, -1).order.ifEmpty { editable.map { it.libraryId } })
        assertEquals(popular.libraryId, BrowseRowSettings().moved(editable, popular.libraryId, 99).order.last())
    }

    @Test fun `moving a row that is not listed changes nothing`() {
        val settings = BrowseRowSettings(hidden = setOf("x"))

        assertEquals(settings, settings.moved(browsePage(all).editable, "missing", 1))
    }

    // --- the page top to bottom ---

    @Test fun `Continue Playing is the first entry, then one entry per visible row`() {
        val entries = browseEntries(browsePage(all), listOf(item("a")))

        assertTrue(entries.first() is BrowseEntry.Continue)
        assertEquals(listOf("continue", "row:${popular.libraryId}", "row:${trending.libraryId}", "row:${netflix.libraryId}"), entries.map { it.key })
    }

    @Test fun `with nothing to resume the page starts at the first row`() {
        val entries = browseEntries(browsePage(all), emptyList())

        assertEquals(BrowseEntry.Row(popular), entries.first())
    }

    @Test fun `every row hidden leaves only Continue Playing`() {
        val page = browsePage(all, BrowseRowSettings(hidden = setOf(popular, trending, netflix).map { it.libraryId }.toSet()))

        assertEquals(listOf("continue"), browseEntries(page, listOf(item("a"))).map { it.key })
    }

    // --- search ---

    @Test fun `search asks the open tab first, skips filter catalogs and keeps hidden rows`() {
        val shows = catalog("shows", "Shows")
        val targets = browseSearchTargets(listOf(popular, year, netflix), listOf(shows, language), seriesFirst = true)

        assertEquals(listOf(shows, popular, netflix), targets)
    }

    @Test fun `a catalog listed on both tabs is asked once`() {
        assertEquals(listOf(popular), browseSearchTargets(listOf(popular), listOf(popular), seriesFirst = false))
    }

    @Test fun `moving a row on one tab preserves the other tab's saved order`() {
        // Movies catalogs
        val movie1 = catalog("m1", "Movie 1")
        val movie2 = catalog("m2", "Movie 2")
        val movie3 = catalog("m3", "Movie 3")
        // Series catalogs
        val series1 = catalog("s1", "Series 1")
        val series2 = catalog("s2", "Series 2")
        val series3 = catalog("s3", "Series 3")

        // Initial settings: both tabs in server order
        val initialSettings = BrowseRowSettings(
            order = listOf(movie1.libraryId, movie2.libraryId, movie3.libraryId,
                           series1.libraryId, series2.libraryId, series3.libraryId)
        )

        // Movies tab editable
        val moviesEditable = listOf(movie1, movie2, movie3)
        // Series tab editable
        val seriesEditable = listOf(series1, series2, series3)

        // Step 1: Reorder movies - move movie3 to top
        val afterMovieMove = initialSettings.moved(moviesEditable, movie3.libraryId, -2)
        assertEquals(listOf(movie3, movie1, movie2).map { it.libraryId },
            afterMovieMove.order.take(3)) // Movies section should be [m3, m1, m2]

        // Step 2: Reorder series - move series3 to top
        val afterSeriesMove = afterMovieMove.moved(seriesEditable, series3.libraryId, -2)

        // Movies order should be preserved: [m3, m1, m2]
        // Series order should be [s3, s1, s2]
        assertEquals(listOf(movie3, movie1, movie2, series3, series1, series2).map { it.libraryId },
            afterSeriesMove.order)

        // Verify the page shows the correct order for each tab
        val moviesPage = browsePage(moviesEditable, afterSeriesMove)
        assertEquals(listOf(movie3, movie1, movie2), moviesPage.rows)

        val seriesPage = browsePage(seriesEditable, afterSeriesMove)
        assertEquals(listOf(series3, series1, series2), seriesPage.rows)
    }
}
