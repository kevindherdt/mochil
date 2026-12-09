package net.kdhmedia.mochil.catalogue

import android.content.Context
import android.os.Looper
import androidx.test.core.app.ApplicationProvider
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.update
import net.kdhmedia.mochil.jellyfin.JellyfinLibraryDirectory
import net.kdhmedia.mochil.jellyfin.JellyfinLibraryRegistry
import org.junit.Assert.assertEquals
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.Shadows.shadowOf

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

    /** [VideoLibraries.refreshInto] the way the view model runs it, and the shelf it left on screen. */
    private fun refreshedShelf(state: LibraryState, video: VideoLibraries = shelf()): LibraryState {
        val onScreen = MutableStateFlow(state)
        val written = CountDownLatch(1)
        video.refreshInto(CoroutineScope(Dispatchers.Main)) { transform ->
            onScreen.update { it.transform() }
            written.countDown()
        }
        val deadline = System.nanoTime() + TimeUnit.SECONDS.toNanos(5)
        while (written.count > 0L && System.nanoTime() < deadline) {
            shadowOf(Looper.getMainLooper()).idle()
            Thread.sleep(5)
        }
        assertEquals("the refresh writes the rail back", 0L, written.count)
        return onScreen.value
    }

    @Test
    fun `a library added after the rail was drawn is on the next refresh`() {
        // The rail as it was composed a moment ago, before the server answered.
        val drawn = LibraryState(allLibraries = listOf(books), libraries = listOf(books), selected = books, initialLoading = false)
        directory.save("abc", listOf(films, shows))

        val refreshed = refreshedShelf(drawn)

        assertEquals(listOf(books, films, shows), refreshed.allLibraries)
        assertEquals(listOf(books, films, shows), refreshed.libraries)
        assertEquals(books, refreshed.selected)
    }

    @Test
    fun `a rail that already carries the device's rows is left alone`() {
        directory.save("abc", listOf(films, shows))
        val rail = listOf(books, films, shows)
        val drawn = LibraryState(allLibraries = rail, libraries = rail, selected = books, initialLoading = false)

        assertEquals(drawn, refreshedShelf(drawn))
    }

    @Test
    fun `a hidden library stays on the shelf while leaving the rail`() {
        directory.save("abc", listOf(films, shows))
        val hidden = shelf { libraries -> libraries.filterNot { it.id == shows.id } }
        val drawn = LibraryState(allLibraries = listOf(books), libraries = listOf(books), selected = books, initialLoading = false)

        val refreshed = refreshedShelf(drawn, hidden)

        assertEquals(listOf(books, films, shows), refreshed.allLibraries)
        assertEquals(listOf(books, films), refreshed.libraries)
    }

    @Test
    fun `signing out takes the server's rows off the rail`() {
        directory.save("abc", listOf(films, shows))
        val drawn = LibraryState(
            allLibraries = listOf(books, films, shows),
            libraries = listOf(books, films, shows),
            selected = books,
            initialLoading = false,
        )
        directory.remove("abc")

        assertEquals(listOf(books), refreshedShelf(drawn).allLibraries)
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
    fun `a first sign-in lands while a page is still loading`() {
        // Every first-page load sets initialLoading, so a tick that arrives while the reader is opening a library must
        // still draw the new rows: the tick is consumed and nothing composes again while that load is in flight.
        val onScreen = LibraryState(
            allLibraries = listOf(books),
            libraries = listOf(books),
            selected = books,
            initialLoading = true,
        )
        directory.save("abc", listOf(films, shows))

        val redrawn = onScreen.afterDeviceLibraryChange(shelf())

        assertEquals(listOf(books, films, shows), redrawn.allLibraries)
        assertEquals(listOf(books, films, shows), redrawn.libraries)
        assertEquals(books, redrawn.selected)
        assertEquals("the page load keeps running", true, redrawn.initialLoading)
    }

    @Test
    fun `a device change before the rail is drawn waits for the shelf`() {
        // The cold-start window: the first shelf request composes the whole rail when it lands, so there is nothing to
        // fold into yet.
        val onScreen = LibraryState(initialLoading = true)
        directory.save("abc", listOf(films, shows))

        assertEquals(onScreen, onScreen.afterDeviceLibraryChange(shelf()))
    }

    @Test
    fun `a device change keeps a field another writer changed`() {
        directory.save("abc", listOf(films))
        // What the collector read before the change.
        val read = LibraryState(
            allLibraries = listOf(books),
            libraries = listOf(books),
            selected = books,
            initialLoading = false,
            seriesLayout = PublicationLayout.Covers,
        )
        // A non-main writer (a finished download, the layout listener) moved the state on before the write landed.
        val live = MutableStateFlow(read.copy(seriesLayout = PublicationLayout.List))
        val written = CountDownLatch(1)
        CoroutineScope(Dispatchers.Main).followDeviceLibraries(
            shelf(),
            { read },
            { transform ->
                live.update { it.transform() }
                written.countDown()
            },
        ) { }
        // Let the collector subscribe before the tick, or drop(1) takes the tick as its first value.
        shadowOf(Looper.getMainLooper()).idle()
        DeviceLibraryEvents.changed()

        val deadline = System.nanoTime() + TimeUnit.SECONDS.toNanos(5)
        while (written.count > 0L && System.nanoTime() < deadline) {
            shadowOf(Looper.getMainLooper()).idle()
            Thread.sleep(5)
        }

        assertEquals("the device change writes the rail back", 0L, written.count)
        assertEquals(listOf(books, films), live.value.allLibraries)
        assertEquals("the newer layout survives the write", PublicationLayout.List, live.value.seriesLayout)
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
