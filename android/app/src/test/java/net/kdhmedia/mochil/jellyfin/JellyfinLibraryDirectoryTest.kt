package net.kdhmedia.mochil.jellyfin

import android.content.Context
import androidx.test.core.app.ApplicationProvider
import net.kdhmedia.mochil.catalogue.LibrarySummary
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner

/**
 * The rail is the one place a wrong id shows up as a blank screen instead of an error, so the id arithmetic and the
 * cut-off between "a library the app can show" and "a library it cannot" are pinned here.
 */
@RunWith(RobolectricTestRunner::class)
class JellyfinLibraryDirectoryTest {

    private val connection = JellyfinConnection(
        id = "abc",
        name = "jelly.example",
        serverUrl = "https://jelly.example",
        userId = "user-1",
        deviceId = "device-1",
        accessToken = "token-1",
    )

    @Test
    fun `library ids carry the connection and the view`() {
        assertEquals("jellyfin:abc:view-1", jellyfinLibraryId("abc", "view-1"))
    }

    @Test
    fun `only the two kinds with a screen are kept`() {
        assertEquals("movies", jellyfinLibraryKind("movies"))
        assertEquals("movies", jellyfinLibraryKind("Movies"))
        assertEquals("tv", jellyfinLibraryKind("tvshows"))
        assertNull(jellyfinLibraryKind("music"))
        assertNull(jellyfinLibraryKind("books"))
        assertNull(jellyfinLibraryKind("homevideos"))
        assertNull(jellyfinLibraryKind(null))
    }

    @Test
    fun `views become rail entries in server order`() {
        val libraries = jellyfinLibraries(
            connection,
            listOf(
                JellyfinView("films", "Films", "movies", 41),
                JellyfinView("music", "Music", "music", 900),
                JellyfinView("shows", "Shows", "tvshows", 7),
            ),
        )

        assertEquals(listOf("Films", "Shows"), libraries.map { it.name })
        assertEquals(listOf("jellyfin:abc:films", "jellyfin:abc:shows"), libraries.map { it.id })
        assertEquals(listOf("movies", "tv"), libraries.map { it.kind })
        assertEquals(listOf(41, 7), libraries.map { it.count })
    }

    @Test
    fun `dropped libraries are counted, not silently ignored`() {
        val views = listOf(
            JellyfinView("films", "Films", "movies"),
            JellyfinView("music", "Music", "music"),
            JellyfinView("books", "Books", "books"),
        )

        assertEquals(2, jellyfinDroppedLibraries(views))
        assertEquals(0, jellyfinDroppedLibraries(views.take(1)))
    }

    @Test
    fun `the composed rail keeps the server first and Jellyfin after it`() {
        val directory = directory()
        directory.save("abc", jellyfinLibraries(connection, listOf(JellyfinView("films", "Films", "movies"))))
        val server = listOf(mochil("server-1", "Books", "publication"), mochil("server-2", "Films", "movies"))

        val rail = server + directory.libraries()

        assertEquals(listOf("server-1", "server-2", "jellyfin:abc:films"), rail.map { it.id })
        assertEquals(rail.size, rail.map { it.id }.distinct().size)
    }

    @Test
    fun `a view with no name or id is not an entry`() {
        val libraries = jellyfinLibraries(
            connection,
            listOf(JellyfinView("", "Films", "movies"), JellyfinView("shows", "", "tvshows")),
        )

        assertTrue(libraries.isEmpty())
    }

    @Test
    fun `the directory survives a restart and keeps servers apart`() {
        val directory = directory()

        directory.save("abc", jellyfinLibraries(connection, listOf(JellyfinView("films", "Films", "movies", 3))))
        directory.save("def", listOf(mochil("jellyfin:def:shows", "Shows", "tv")))

        val reopened = directory()
        assertEquals(listOf("jellyfin:abc:films", "jellyfin:def:shows"), reopened.libraries().map { it.id })
        assertEquals(3, reopened.libraries().first().count)
    }

    @Test
    fun `saving one server replaces its own entries only`() {
        val directory = directory()
        directory.save("abc", listOf(mochil("jellyfin:abc:films", "Films", "movies")))
        directory.save("def", listOf(mochil("jellyfin:def:shows", "Shows", "tv")))

        directory.save("abc", listOf(mochil("jellyfin:abc:films", "Films", "movies"), mochil("jellyfin:abc:shows", "Shows", "tv")))

        // The saved server's rows replace its old ones and are written after the servers that were left alone.
        assertEquals(
            listOf("jellyfin:def:shows", "jellyfin:abc:films", "jellyfin:abc:shows"),
            directory().libraries().map { it.id },
        )
    }

    @Test
    fun `removing a server leaves everything else on the rail`() {
        val directory = directory()
        directory.save("abc", listOf(mochil("jellyfin:abc:films", "Films", "movies")))
        directory.save("def", listOf(mochil("jellyfin:def:shows", "Shows", "tv")))

        directory.remove("abc")

        assertEquals(listOf("jellyfin:def:shows"), directory().libraries().map { it.id })
    }

    @Test
    fun `an unreadable directory is an empty rail, not a crash`() {
        val context = ApplicationProvider.getApplicationContext<Context>()
        context.getSharedPreferences("jellyfin_libraries", Context.MODE_PRIVATE).edit().putString("libraries", "{oops").apply()

        assertTrue(JellyfinLibraryDirectory(context).libraries().isEmpty())
    }

    private fun directory() = JellyfinLibraryDirectory(ApplicationProvider.getApplicationContext())

    private fun mochil(id: String, name: String, kind: String) = LibrarySummary(id = id, name = name, kind = kind, count = 1)
}
