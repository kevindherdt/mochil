package net.kdhmedia.mochil.jellyfin

import net.kdhmedia.mochil.video.VideoSection
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * The Movies/Series selector on a server's screen is one question asked of the sections the directory already built, so
 * the tab and the rows under it can never disagree.
 *
 * What matters: `Series` is exactly the series group, `Movies` is the film group plus every mixed catalog (a view the
 * server did not type holds films, and a film view that vanished from the tab would look like a lost library), and a
 * tab the server cannot fill is not offered — a control that opens an empty page is worse than no control.
 */
class JellyfinBrowseCatalogsTest {

    private fun catalog(id: String, name: String, kind: String) =
        net.kdhmedia.mochil.video.VideoCatalog(libraryId = "jellyfin:server:$id", name = name, kind = kind, count = 4)

    private val sections = listOf(
        VideoSection(
            JELLYFIN_SECTION_MOVIES,
            listOf(catalog("popular", "Popular", "movies"), catalog("netflix", "Netflix", "movies")),
        ),
        VideoSection(
            JELLYFIN_SECTION_SERIES,
            listOf(catalog("trending", "Trending", "tv"), catalog("hbo", "HBO Max", "tv")),
        ),
        VideoSection("OwnName", listOf(catalog("own", "Own Name", "mixed"))),
    )

    @Test
    fun `the Movies tab is the film group plus every mixed catalog, in the server's order`() {
        assertEquals(
            listOf("Popular", "Netflix", "Own Name"),
            jellyfinBrowseCatalogs(sections, series = false).map { it.name },
        )
    }

    @Test
    fun `collection catalogs ride the Movies tab after the film group`() {
        val withCollections = sections.dropLast(1) + listOf(
            VideoSection(JELLYFIN_SECTION_COLLECTIONS, listOf(catalog("bundles", "Bundles", "movies"))),
        ) + sections.takeLast(1)

        assertEquals(
            listOf("Popular", "Netflix", "Bundles", "Own Name"),
            jellyfinBrowseCatalogs(withCollections, series = false).map { it.name },
        )
        assertTrue("a collection catalog is not offered on the Series tab", jellyfinBrowseCatalogs(withCollections, series = true).none { it.name == "Bundles" })
    }

    @Test
    fun `the Series tab is the series group and nothing else`() {
        assertEquals(
            listOf("Trending", "HBO Max"),
            jellyfinBrowseCatalogs(sections, series = true).map { it.name },
        )
    }

    @Test
    fun `switching tabs switches the rows`() {
        val movies = jellyfinBrowseCatalogs(sections, series = false)
        val series = jellyfinBrowseCatalogs(sections, series = true)

        assertTrue(movies.none { it in series })
        assertEquals(3, movies.size)
        assertEquals(2, series.size)
    }

    @Test
    fun `a tab the server cannot fill is not offered`() {
        val filmsOnly = listOf(VideoSection(JELLYFIN_SECTION_MOVIES, listOf(catalog("popular", "Popular", "movies"))))

        assertTrue(jellyfinBrowseHasTab(filmsOnly, series = false))
        assertFalse(jellyfinBrowseHasTab(filmsOnly, series = true))
        assertFalse(jellyfinBrowseHasTab(emptyList(), series = false))
    }

    @Test
    fun `By Year and Language are filters, shelves are not`() {
        assertTrue(jellyfinIsFilterCatalog(catalog("y", " By Year ", "movies")))
        assertTrue(jellyfinIsFilterCatalog(catalog("l", "Language", "movies")))
        assertFalse(jellyfinIsFilterCatalog(catalog("p", "Popular", "movies")))
    }
}
