package net.kdhmedia.mochil.catalogue

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class ConnectedLibrariesTest {

    private fun serverView(
        connectionId: String,
        viewId: String,
        name: String,
        kind: String,
        count: Int,
        connectionName: String? = "Living room",
        inferred: Boolean? = null,
        favorite: Boolean? = null,
    ) = LibrarySummary(
        id = "jellyfin-srv:$connectionId:$viewId",
        name = name,
        kind = kind,
        count = count,
        jellyfinConnectionId = connectionId,
        jellyfinConnectionName = connectionName,
        jellyfinInferredKind = inferred,
        jellyfinFavorite = favorite,
    )

    @Test
    fun `connected jellyfin views collapse into one rail entry per connection in first-view order`() {
        val connected = connectedConnectionLibraryId("conn-a")
        val libraries = listOf(
            LibrarySummary("books", "Books", "books", 12),
            serverView("conn-a", "view-movies", "Movies", "movies", 40),
            serverView("conn-b", "view-tv", "TV", "tv", 8, connectionName = "Bedroom"),
            serverView("conn-a", "view-tv", "TV", "tv", 90),
            LibrarySummary("jellyfin:device:conn-c", "On device", "movies", 3),
            LibrarySummary("after", "After", "books", 1),
        )

        val grouped = groupConnectedLibraries(libraries)

        assertEquals(
            listOf("books", connected, connectedConnectionLibraryId("conn-b"), "jellyfin:device:conn-c", "after"),
            grouped.map { it.id },
        )
        val group = grouped[1]
        assertEquals("Living room", group.name)
        assertEquals("movies", group.kind)
        assertEquals(130, group.count)
        assertEquals("conn-a", group.jellyfinConnectionId)
        // Plain and device-direct rows pass through unchanged.
        assertEquals(libraries[0], grouped[0])
        assertEquals(libraries[4], grouped[3])
        assertEquals(libraries[5], grouped[4])
        assertEquals("conn-b", grouped[2].jellyfinConnectionId)
        assertEquals("Bedroom", grouped[2].name)
        assertEquals(8, grouped[2].count)
    }

    @Test
    fun `a blank connection name falls back to Jellyfin and upgrades when a named sibling appears`() {
        val blank = groupConnectedLibraries(
            listOf(serverView("conn", "v1", "Movies", "movies", 2, connectionName = "  ")),
        )
        assertEquals(listOf("Jellyfin"), blank.map { it.name })

        val upgraded = groupConnectedLibraries(
            listOf(
                serverView("conn", "v1", "Movies", "movies", 2, connectionName = null),
                serverView("conn", "v2", "Shows", "tv", 3, connectionName = "Study"),
            ),
        )
        assertEquals(listOf("Study"), upgraded.map { it.name })
        assertEquals(listOf(5), upgraded.map { it.count })
    }

    @Test
    fun `grouping is idempotent and leaves the device-direct source untouched`() {
        val libraries = listOf(
            serverView("conn", "v1", "Movies", "movies", 2),
            LibrarySummary("jellyfin:abc", "Device", "video", 1),
        )
        val once = groupConnectedLibraries(libraries)
        assertEquals(once, groupConnectedLibraries(once))
        assertTrue(once.any { it.id == "jellyfin:abc" })
        assertFalse(isConnectedConnectionLibraryId("jellyfin:abc"))
        assertTrue(isConnectedConnectionLibraryId(connectedConnectionLibraryId("conn")))
        assertEquals("conn", connectedConnectionIdOf(connectedConnectionLibraryId("conn")))
        assertNull(connectedConnectionIdOf("jellyfin:abc"))
    }

    @Test
    fun `hub sections keep fixed order, skip inferred from shows and omit empty sections`() {
        val libraries = listOf(
            serverView("conn", "favorites-movies", "Favorite movies", "movies", 1, favorite = true),
            serverView("conn", "favorites-shows", "Favorite shows", "tv", 8, favorite = true),
            serverView("conn", "view-shows", "Shows", "tv", 20),
            serverView("conn", "view-files", "TorBox", "tv", 105, inferred = true),
            serverView("conn", "view-movies", "Movies", "movies", 40),
        )

        val sections = connectionHubSections(libraries)

        assertEquals(listOf("Favorites", "Movies", "Shows", "Files"), sections.map { it.title })
        assertEquals(listOf("Favorite movies", "Favorite shows"), sections[0].libraries.map { it.name })
        assertEquals(listOf("Movies"), sections[1].libraries.map { it.name })
        assertEquals(listOf("Shows"), sections[2].libraries.map { it.name })
        assertEquals(listOf("TorBox"), sections[3].libraries.map { it.name })

        val moviesOnly = connectionHubSections(listOf(serverView("conn", "view-movies", "Movies", "movies", 1)))
        assertEquals(listOf("Movies"), moviesOnly.map { it.title })
    }

    @Test
    fun `favorites are recognized by id segment even without the explicit flag`() {
        val libraries = listOf(
            serverView("conn", "favorites-movies", "Favorite movies", "movies", 1, favorite = null),
            serverView("conn", "favorites-shows", "Favorite shows", "tv", 2, favorite = null),
            serverView("conn", "view-files", "TorBox", "movies", 3, inferred = true),
        )
        val sections = connectionHubSections(libraries)
        assertEquals("Favorites", sections.first().title)
        assertEquals(2, sections.first().libraries.size)
        assertEquals(listOf("Files"), sections.drop(1).map { it.title })
    }

    @Test
    fun `hub libraries come from the connection's raw visible views only`() {
        val views = listOf(
            serverView("conn", "view-movies", "Movies", "movies", 40),
            serverView("other", "view-tv", "TV", "tv", 8),
            LibrarySummary("books", "Books", "books", 12),
        )
        val state = LibraryState(
            allLibraries = listOf(
                views[0].copy(jellyfinConnectionId = "conn"),
                views[1],
                views[2],
            ),
            libraries = groupConnectedLibraries(listOf(views[0], views[2])),
            visibleSourceLibraries = listOf(views[0], views[2]),
        )
        assertEquals(listOf("jellyfin-srv:conn:view-movies"), state.connectedHubLibraries("conn").map { it.id })
    }
}
