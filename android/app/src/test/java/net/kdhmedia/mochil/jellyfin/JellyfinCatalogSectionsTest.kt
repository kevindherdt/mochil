package net.kdhmedia.mochil.jellyfin

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * A server's screen is its catalogs grouped by the server's own `CollectionType`, the way the server's `collectionTypeFor()`
 * computes it: `movies`, `tvshows`, `boxsets`, or nothing at all for a mixed catalog.
 *
 * Two things here are load-bearing. The order inside a group is the server's order, because the same list must read the
 * same on every screen. And a group with no catalogs is not drawn, because a heading over nothing reads as a broken
 * server rather than a server without that kind of catalog.
 *
 * `boxsets` is drawn like any other group now: its entries are `BoxSet` folders, the grid asks for `Movie,BoxSet` so it
 * lists them, and opening one lists the collection's members under `ParentId=<boxset id>`. A `boxsets` catalog was
 * counted as unsupported while that second level did not exist, because a movies-only request answers such a view
 * empty (`pageFilter` in the server's `/Items` handler).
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
    fun `a collection catalog is drawn under Collections and is not counted as unsupported`() {
        // A `boxsets` view lists `BoxSet` folders, not films. The grid asks for both types, so the view is a screen
        // now; before that second level existed this catalog was dropped instead of drawn as a heading over nothing.
        assertEquals(JellyfinSectionKey.Group(JELLYFIN_SECTION_COLLECTIONS), jellyfinSectionKey("boxsets"))
        assertEquals(JellyfinSectionKey.Group(JELLYFIN_SECTION_COLLECTIONS), jellyfinSectionKey("BoxSets"))

        val views = listOf(
            JellyfinView("films", "Films", "movies"),
            JellyfinView("bundles", "Bundles", "boxsets"),
            JellyfinView("music", "Music", "music"),
        )

        val sections = jellyfinVideoSections("abc", views)
        assertEquals(listOf("Movies", "Collections"), sections.map { it.title })
        assertEquals(listOf("Bundles"), sections.last().catalogs.map { it.name })
        // Music is still unsupported; the collection catalog no longer is.
        assertEquals(1, jellyfinDroppedLibraries(views))
        assertEquals(listOf("films", "bundles"), jellyfinDrawableViews(views).map { it.id })
    }

    @Test
    fun `Collections comes after Movies and Series and before a mixed catalog`() {
        val sections = jellyfinVideoSections(
            "abc",
            listOf(
                JellyfinView("anime", "Anime", null),
                JellyfinView("bundles", "Bundles", "boxsets"),
                JellyfinView("shows", "Shows", "tvshows"),
                JellyfinView("films", "Films", "movies"),
                JellyfinView("more", "More Bundles", "boxsets"),
            ),
        )

        assertEquals(listOf("Movies", "Series", "Collections", "Anime"), sections.map { it.title })
        // Server order is kept inside the group, and two collection catalogs share one row.
        assertEquals(listOf("Bundles", "More Bundles"), sections[2].catalogs.map { it.name })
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
        // A collection catalog opens the same grid its members are listed in, so both levels share one screen.
        assertEquals("movies", jellyfinCatalogKind("boxsets"))
        assertEquals("movies", jellyfinCatalogKind("BoxSets"))
        assertEquals("movies", jellyfinCatalogKind(null))
    }
}
