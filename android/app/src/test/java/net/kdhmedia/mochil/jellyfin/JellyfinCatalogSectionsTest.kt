package net.kdhmedia.mochil.jellyfin

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * A server's screen is its catalogs grouped by the server's own `CollectionType`, the way Media server' `collectionTypeFor()`
 * computes it: `movies`, `tvshows`, or nothing at all for a mixed catalog.
 *
 * Two things here are load-bearing. The order inside a group is the server's order, because the same list must read the
 * same on every screen. And a group with no catalogs is not drawn, because a heading over nothing reads as a broken
 * server rather than a server without that kind of catalog.
 *
 * `boxsets` is the exception that proves it: its entries are `BoxSet` folders the movie grid cannot list (Media server
 * answers `IncludeItemTypes=Movie` there with an empty page), so such a catalog is counted as unsupported rather than
 * drawn as a heading that opens nothing.
 */
class JellyfinCatalogSectionsTest {

    @Test
    fun `views are grouped by collection type in a fixed order`() {
        val sections = jellyfinVideoSections(
            "abc",
            listOf(
                JellyfinView("films", "Films", "movies"),
                JellyfinView("shows", "Shows", "tvshows"),
            ),
        )

        assertEquals(listOf("Movies", "Series"), sections.map { it.title })
        assertEquals(
            listOf(listOf("Films"), listOf("Shows")),
            sections.map { section -> section.catalogs.map { it.name } },
        )
    }

    @Test
    fun `a collection catalog is counted as unsupported instead of drawn empty`() {
        // A BoxSet is a folder, not a movie: the grid this app has would ask for movies and get an empty page back.
        assertNull(jellyfinSectionKey("boxsets"))
        assertNull(jellyfinSectionKey("BoxSets"))

        val views = listOf(
            JellyfinView("films", "Films", "movies"),
            JellyfinView("bundles", "Bundles", "boxsets"),
        )

        assertEquals(listOf("Movies"), jellyfinVideoSections("abc", views).map { it.title })
        assertEquals(1, jellyfinDroppedLibraries(views))
    }

    @Test
    fun `the server decides the order and the section does not sort`() {
        val sections = jellyfinVideoSections(
            "abc",
            listOf(
                JellyfinView("trending", "Trending Series", "tvshows"),
                JellyfinView("popular", "Popular", "movies"),
                JellyfinView("netflix", "Netflix", "movies"),
                JellyfinView("latest", "Latest Movies", "movies"),
            ),
        )

        assertEquals(listOf("Movies", "Series"), sections.map { it.title })
        assertEquals(listOf("Popular", "Netflix", "Latest Movies"), sections.first().catalogs.map { it.name })
        assertEquals(listOf("Trending Series"), sections.last().catalogs.map { it.name })
    }

    @Test
    fun `a section with no views is not drawn`() {
        val sections = jellyfinVideoSections("abc", listOf(JellyfinView("shows", "Shows", "tvshows", 7)))

        assertEquals(1, sections.size)
        assertEquals(JELLYFIN_SECTION_SERIES, sections.single().title)
    }

    @Test
    fun `a mixed catalog stands under its own name`() {
        val sections = jellyfinVideoSections(
            "abc",
            listOf(
                JellyfinView("films", "Films", "movies"),
                JellyfinView("anime", "Anime", null),
                JellyfinView("mystery", "Mystery Shelf", ""),
            ),
        )

        assertEquals(listOf("Movies", "Anime", "Mystery Shelf"), sections.map { it.title })
        assertEquals(listOf("Anime"), sections[1].catalogs.map { it.name })
    }

    @Test
    fun `a server the app cannot browse draws nothing`() {
        assertTrue(jellyfinVideoSections("abc", listOf(JellyfinView("music", "Music", "music"))).isEmpty())
        assertTrue(jellyfinVideoSections("abc", emptyList<JellyfinView>()).isEmpty())
    }

    @Test
    fun `a row opens the catalog under its own library id`() {
        val sections = jellyfinVideoSections("abc", listOf(JellyfinView("films", "Films", "movies", 41)))

        val catalog = sections.single().catalogs.single()
        // The id still parses back to the connection, so the existing per-catalog query is reused untouched.
        assertEquals("jellyfin:abc:films", catalog.libraryId)
        assertEquals("jellyfin:abc", net.kdhmedia.mochil.video.source.videoSourceKeyFor(catalog.libraryId))
        assertEquals("Films", catalog.name)
        assertEquals(41, catalog.count)
    }

    @Test
    fun `a series catalog opens on shows and everything else on a grid`() {
        assertEquals("tv", jellyfinCatalogKind("tvshows"))
        assertEquals("tv", jellyfinCatalogKind("TvShows"))
        assertEquals("movies", jellyfinCatalogKind("movies"))
        assertEquals("movies", jellyfinCatalogKind(null))
    }
}
