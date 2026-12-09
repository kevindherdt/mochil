package net.kdhmedia.mochil.catalogue

import android.content.Context
import androidx.test.core.app.ApplicationProvider
import net.kdhmedia.mochil.jellyfin.JellyfinLibraryDirectory
import net.kdhmedia.mochil.jellyfin.JellyfinLibraryRegistry
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner

/**
 * What the rail does when the device learns about a video server while the shelf is already drawn.
 *
 * The rows are read from disk, so a sign-in that finished after the shelf was composed leaves the rail one refresh
 * behind. That refresh used to answer "nothing changed" — it compared the registry with itself instead of with the rail
 * — and the new libraries only appeared after the app was restarted.
 */
@RunWith(RobolectricTestRunner::class)
class VideoLibrariesTest {
    private val context: Context = ApplicationProvider.getApplicationContext()
    private val directory = JellyfinLibraryDirectory(context)

    private val books = LibrarySummary(id = "books", name = "Books", kind = "books", count = 12)
    private val films = LibrarySummary(id = "jellyfin:abc:1", name = "Films", kind = "movies", count = 40)
    private val shows = LibrarySummary(id = "jellyfin:abc:2", name = "Shows", kind = "tv", count = 90)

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
        directory.save("abc", listOf(films, shows))

        val merged = shelf().refresh(drawn)

        assertNotNull("the refresh has a shelf to hand back", merged)
        assertEquals(listOf(books, films, shows), merged!!.first)
    }

    @Test
    fun `a rail that already carries the device's rows is left alone`() {
        directory.save("abc", listOf(films, shows))

        assertNull(shelf().refresh(listOf(books, films, shows)))
    }

    @Test
    fun `a hidden library stays on the shelf while leaving the rail`() {
        directory.save("abc", listOf(films, shows))
        val hidden = shelf { libraries -> libraries.filterNot { it.id == shows.id } }

        assertNull("a rail that already carries the rows is left alone", hidden.refresh(listOf(books, films, shows)))
        val changed = hidden.refresh(listOf(books))
        assertEquals(listOf(books, films, shows), changed!!.first)
        assertEquals(listOf(books, films), changed.second)
    }

    @Test
    fun `signing out takes the server's rows off the rail`() {
        directory.save("abc", listOf(films, shows))
        directory.remove("abc")

        assertNull("nothing follows a server that is gone", shelf().refresh(listOf(books)))
    }

    @Test
    fun `a summary refresh keeps the device's rows behind the server's`() {
        directory.save("abc", listOf(films, shows))
        val onScreen = LibraryState(
            allLibraries = listOf(books, films, shows),
            libraries = listOf(books, films, shows),
            selected = books,
        )

        // A summary refresh on resume answers with the server's own list only; assigning it straight into the rail
        // dropped every jellyfin:* row until the app was restarted.
        val (all, visible) = shelf().afterSummaries(listOf(books))
        val refreshed = onScreen.withRefreshedLibraries(all, visible)

        assertEquals(listOf(books, films, shows), refreshed.allLibraries)
        assertEquals(listOf(books, films, shows), refreshed.libraries)
        assertEquals(books, refreshed.selected)
    }

    @Test
    fun `a summary refresh leaves a hidden row on the shelf but off the rail`() {
        directory.save("abc", listOf(films, shows))
        val hidden = shelf { libraries -> libraries.filterNot { it.id == shows.id } }

        val (all, visible) = hidden.afterSummaries(listOf(books))

        assertEquals(listOf(books, films, shows), all)
        assertEquals(listOf(books, films), visible)
    }

    @Test
    fun `a first sign-in reaches a rail drawn before the server answered`() {
        val onScreen = LibraryState(allLibraries = listOf(books), libraries = listOf(books), selected = books)
        directory.save("abc", listOf(films, shows))

        val (all, visible) = shelf().recompose(onScreen.allLibraries)
        val redrawn = onScreen.withDeviceLibraries(all, visible)

        assertEquals(listOf(books, films, shows), redrawn.allLibraries)
        assertEquals(listOf(books, films, shows), redrawn.libraries)
        assertEquals(books, redrawn.selected)
    }

    @Test
    fun `signing out redraws the rail without a restart`() {
        directory.save("abc", listOf(films, shows))
        val onScreen = LibraryState(
            allLibraries = listOf(books, films, shows),
            libraries = listOf(books, films, shows),
            selected = films,
        )
        directory.remove("abc")

        val (all, visible) = shelf().recompose(onScreen.allLibraries)
        val redrawn = onScreen.withDeviceLibraries(all, visible)

        assertEquals(listOf(books), redrawn.allLibraries)
        assertEquals(books, redrawn.selected)
    }

    @Test
    fun `a device change does not end an offline shelf`() {
        val offline = LibraryState(
            allLibraries = listOf(books),
            libraries = listOf(books),
            selected = books,
            offlineOnly = true,
            offlineDiagnostic = "Showing what is on this device.",
        )
        directory.save("abc", listOf(films))

        val (all, visible) = shelf().recompose(offline.allLibraries)
        val redrawn = offline.withDeviceLibraries(all, visible)

        assertEquals(listOf(books, films), redrawn.allLibraries)
        assertEquals(true, redrawn.offlineOnly)
        assertEquals("Showing what is on this device.", redrawn.offlineDiagnostic)
    }
}
