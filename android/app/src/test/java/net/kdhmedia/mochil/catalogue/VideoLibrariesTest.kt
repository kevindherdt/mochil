package net.kdhmedia.mochil.catalogue

import android.content.Context
import androidx.test.core.app.ApplicationProvider
import net.kdhmedia.mochil.jellyfin.JellyfinConnection
import net.kdhmedia.mochil.jellyfin.JellyfinLibraryDirectory
import net.kdhmedia.mochil.jellyfin.JellyfinLibraryRegistry
import net.kdhmedia.mochil.jellyfin.JellyfinView
import org.junit.Assert.assertEquals
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner

/**
 * What the rail does when the device learns about a video server while the shelf is already drawn.
 *
 * The rows are read from disk, so a sign-in that finished after the shelf was composed leaves the rail one refresh
 * behind. That refresh used to answer "nothing changed" — it compared the registry with itself instead of with the rail
 * — and the new libraries only appeared after the app was restarted.
 *
 * A server contributes one row however many catalogs it exposes, so the rail gains one entry per sign-in, not one per
 * catalog. The catalogs live inside that entry's screen, which is why the count is a number of catalogs.
 */
@RunWith(RobolectricTestRunner::class)
class VideoLibrariesTest {
    private val context: Context = ApplicationProvider.getApplicationContext()
    private val directory = JellyfinLibraryDirectory(context)

    private val books = LibrarySummary(id = "books", name = "Books", kind = "books", count = 12)
    private val server = LibrarySummary(id = "jellyfin:abc", name = "Media server", kind = "video", count = 2)
    private val connection = JellyfinConnection(
        id = "abc",
        name = "Media server",
        serverUrl = "https://jelly.example",
        userId = "user-1",
        deviceId = "device-1",
        accessToken = "token-1",
    )
    private val views = listOf(JellyfinView("1", "Films", "movies", 40), JellyfinView("2", "Shows", "tvshows", 90))

    private fun shelf(visible: (List<LibrarySummary>) -> List<LibrarySummary> = { it }) =
        VideoLibraries(
            context,
            visible,
            JellyfinLibraryRegistry(context, directory = directory),
        )

    @Test
    fun `a library added after the rail was drawn is on the next refresh`() {
        // The rail as it was composed a moment ago, before the server answered.
        val drawn = listOf(books)
        directory.save(connection, views)

        val (all, _) = shelf().afterSummaries(drawn)

        assertEquals(listOf(books, server), all)
    }

    @Test
    fun `a server with ten catalogs still adds one row`() {
        directory.save(connection, (1..10).map { JellyfinView("$it", "Catalog $it", "movies") })

        val (all, _) = shelf().afterSummaries(listOf(books))

        assertEquals(listOf(books, server.copy(count = 10)), all)
    }

    @Test
    fun `a rail that already carries the device's rows is left alone`() {
        directory.save(connection, views)

        val (all, visible) = shelf().recompose(listOf(books, server))

        assertEquals(listOf(books, server), all)
        assertEquals(listOf(books, server), visible)
    }

    @Test
    fun `a hidden server stays on the shelf while leaving the rail`() {
        directory.save(connection, views)
        val hidden = shelf { libraries -> libraries.filterNot { it.id == server.id } }

        val unchanged = hidden.recompose(listOf(books, server))
        assertEquals("a rail that already carries the rows is left alone", listOf(books, server), unchanged.first)

        val (all, visible) = hidden.afterSummaries(listOf(books))
        assertEquals(listOf(books, server), all)
        assertEquals(listOf(books), visible)
    }

    @Test
    fun `signing out takes the server's row off the rail`() {
        directory.save(connection, views)
        directory.remove("abc")

        val (all, _) = shelf().afterSummaries(listOf(books))

        assertEquals("nothing follows a server that is gone", listOf(books), all)
    }
}
