package net.kdhmedia.mochil.jellyfin

import android.content.Context
import androidx.test.core.app.ApplicationProvider
import java.util.Collections
import java.util.concurrent.CyclicBarrier
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner

/**
 * The rail is the one place a wrong id shows up as a blank screen instead of an error, so the id arithmetic and the
 * cut-off between "a view the app can show" and "a view it cannot" are pinned here.
 *
 * The rail holds one entry per server, not one per view: a server's views are rows inside its own screen, and an entry
 * whose id is a view id would both crowd the rail and open a grid nobody asked for.
 */
@RunWith(RobolectricTestRunner::class)
class JellyfinLibraryDirectoryTest {

    private val connection = JellyfinConnection(
        id = "abc",
        name = "Media server",
        serverUrl = "https://jelly.example",
        userId = "user-1",
        deviceId = "device-1",
        accessToken = "token-1",
    )

    @Test
    fun `library ids carry the connection and the view`() {
        assertEquals("jellyfin:abc:view-1", jellyfinLibraryId("abc", "view-1"))
        assertEquals("jellyfin:abc", jellyfinConnectionLibraryId("abc"))
        assertEquals("abc", jellyfinConnectionIdOf("jellyfin:abc"))
    }

    @Test
    fun `only a connection id without a view is a server entry`() {
        assertTrue(jellyfinIsConnectionLibrary("jellyfin:abc"))
        assertFalse(jellyfinIsConnectionLibrary("jellyfin:abc:view-1"))
        assertFalse(jellyfinIsConnectionLibrary("jellyfin:"))
        assertFalse(jellyfinIsConnectionLibrary("server-1"))
    }

    @Test
    fun `views with no screen are dropped, and counted`() {
        assertNull(jellyfinSectionKey("music"))
        assertNull(jellyfinSectionKey("books"))
        assertNull(jellyfinSectionKey("homevideos"))

        val views = listOf(
            JellyfinView("films", "Films", "movies"),
            JellyfinView("music", "Music", "music"),
            JellyfinView("books", "Books", "books"),
        )

        assertEquals(2, jellyfinDroppedLibraries(views))
        assertEquals(listOf("films"), jellyfinDrawableViews(views).map { it.id })
    }

    @Test
    fun `a collection folder opens under the same connection with its item id as the view`() {
        assertEquals("jellyfin:abc:b1", jellyfinCollectionLibraryId("jellyfin:abc:bundles", "b1"))
        assertEquals("jellyfin:abc:b1", jellyfinCollectionLibraryId("jellyfin:abc", "b1"))
        assertEquals("b1", jellyfinCollectionLibraryId("local-library", "b1"))
    }

    @Test
    fun `a collection catalog is a screen rather than something to drop`() {
        // A `boxsets` view holds `BoxSet` folders the grid lists and opens, so discounting it would hide exactly the
        // catalogs a collections-heavy server has most of.
        val views = listOf(
            JellyfinView("bundles", "Bundles", "boxsets"),
            JellyfinView("music", "Music", "music"),
        )

        assertEquals(1, jellyfinDroppedLibraries(views))
        assertEquals(listOf("bundles"), jellyfinDrawableViews(views).map { it.id })
        assertEquals(1, jellyfinLibraries(connection, views).single().count)
    }

    @Test
    fun `a server is one rail entry named after the connection`() {
        val libraries = jellyfinLibraries(
            connection,
            listOf(
                JellyfinView("films", "Films", "movies", 41),
                JellyfinView("shows", "Shows", "tvshows", 7),
                JellyfinView("music", "Music", "music", 900),
            ),
        )

        assertEquals(1, libraries.size)
        assertEquals("jellyfin:abc", libraries.single().id)
        assertEquals("Media server", libraries.single().name)
        assertEquals(JELLYFIN_CONNECTION_KIND, libraries.single().kind)
        assertEquals(2, libraries.single().count)
    }

    @Test
    fun `a server with nothing to show is not an entry`() {
        val libraries = jellyfinLibraries(connection, listOf(JellyfinView("music", "Music", "music")))

        assertTrue(libraries.isEmpty())
    }

    @Test
    fun `a view with no name or id is not a row`() {
        val libraries = jellyfinLibraries(
            connection,
            listOf(JellyfinView("", "Films", "movies"), JellyfinView("shows", "", "tvshows")),
        )

        assertTrue(libraries.isEmpty())
    }

    @Test
    fun `the directory keeps the entry and its catalogs across a restart`() {
        val directory = directory()

        directory.save(connection, listOf(JellyfinView("films", "Films", "movies", 3), JellyfinView("shows", "Shows", "tvshows")))

        val reopened = directory()
        assertEquals(listOf("jellyfin:abc"), reopened.libraries().map { it.id })
        assertEquals(listOf("films", "shows"), reopened.views("abc").map { it.id })
        assertEquals(listOf("movies", "tvshows"), reopened.views("abc").map { it.collectionType })
        assertEquals(listOf(3, 0), reopened.views("abc").map { it.itemCount })
    }

    @Test
    fun `saving one server replaces its own entry only`() {
        val directory = directory()
        directory.save(connection, listOf(JellyfinView("films", "Films", "movies")))
        directory.save(connection.copy(id = "def", name = "Other"), listOf(JellyfinView("shows", "Shows", "tvshows")))

        directory.save(connection, listOf(JellyfinView("films", "Films", "movies"), JellyfinView("shows", "Shows", "tvshows")))

        // The saved server's entry is rewritten where it was; the other server keeps its own row and its own catalogs.
        assertEquals(listOf("jellyfin:def", "jellyfin:abc"), directory().libraries().map { it.id })
        assertEquals(listOf("films", "shows"), directory().views("abc").map { it.id })
        assertEquals(listOf("shows"), directory().views("def").map { it.id })
    }

    @Test
    fun `removing a server leaves everything else on the rail`() {
        val directory = directory()
        directory.save(connection, listOf(JellyfinView("films", "Films", "movies")))
        directory.save(connection.copy(id = "def", name = "Other"), listOf(JellyfinView("shows", "Shows", "tvshows")))

        directory.remove("abc")

        assertEquals(listOf("jellyfin:def"), directory().libraries().map { it.id })
        assertTrue(directory().views("abc").isEmpty())
    }

    @Test
    fun `concurrent saves and a removal never lose or resurrect a server`() {
        directory().save(connection.copy(id = "keep", name = "Keep"), listOf(JellyfinView("k", "Keep", "movies")))
        directory().save(connection.copy(id = "gone", name = "Gone"), listOf(JellyfinView("g", "Gone", "movies")))

        val ids = (1..12).map { "c$it" }
        val participations = ids.size + 1
        val start = CyclicBarrier(participations)
        val pool = Executors.newFixedThreadPool(participations)
        val failures = Collections.synchronizedList(mutableListOf<Throwable>())
        try {
            val tasks = ids.map { id ->
                pool.submit {
                    try {
                        start.await(10, TimeUnit.SECONDS)
                        directory().save(
                            connection.copy(id = id, name = "Server $id"),
                            listOf(JellyfinView("v-$id", "View $id", "movies")),
                        )
                    } catch (failure: Throwable) {
                        failures += failure
                    }
                }
            } + pool.submit {
                try {
                    start.await(10, TimeUnit.SECONDS)
                    directory().remove("gone")
                } catch (failure: Throwable) {
                    failures += failure
                }
            }
            tasks.forEach { it.get(30, TimeUnit.SECONDS) }
        } finally {
            pool.shutdown()
            pool.awaitTermination(10, TimeUnit.SECONDS)
        }

        assertTrue("workers should not fail: $failures", failures.isEmpty())
        val saved = directory().libraries().map { it.id }.toSet()
        assertEquals(setOf("jellyfin:keep") + ids.map { "jellyfin:$it" }, saved)
        assertFalse("a removed server must not come back", saved.contains("jellyfin:gone"))
    }

    @Test
    fun `the one-entry-per-view directory is dropped instead of shown`() {
        val context = ApplicationProvider.getApplicationContext<Context>()
        context.getSharedPreferences("jellyfin_libraries", Context.MODE_PRIVATE).edit()
            .putString(
                "libraries",
                """[{"id":"jellyfin:abc:films","name":"Films","kind":"movies","count":1}]""",
            )
            .apply()

        assertTrue(JellyfinLibraryDirectory(context).libraries().isEmpty())
    }

    @Test
    fun `an unreadable directory is an empty rail, not a crash`() {
        val context = ApplicationProvider.getApplicationContext<Context>()
        context.getSharedPreferences("jellyfin_libraries", Context.MODE_PRIVATE).edit().putString("libraries", "{oops").apply()

        assertTrue(JellyfinLibraryDirectory(context).libraries().isEmpty())
    }

    private fun directory() = JellyfinLibraryDirectory(ApplicationProvider.getApplicationContext())
}
