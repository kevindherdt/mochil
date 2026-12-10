package net.kdhmedia.mochil.catalogue

import android.os.Looper
import com.sun.net.httpserver.HttpServer
import java.net.InetSocketAddress
import java.util.concurrent.CopyOnWriteArrayList
import kotlinx.coroutines.flow.MutableStateFlow
import net.kdhmedia.mochil.auth.DeviceCredential
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.Shadows.shadowOf
import org.robolectric.annotation.Config

/**
 * A video server is the only thing that can take the selected row off the rail from another screen, and the row that
 * replaces it is already selected: tapping it does nothing, so the shelf has to be fetched by the change itself.
 */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], shadows = [ShadowDeviceCredentialStore::class, ShadowLibraryVisibilityStore::class])
class DeviceLibrarySignOutTest {

    @Test
    fun `signing out the selected video server loads the library that replaces it`() {
        val paths = CopyOnWriteArrayList<String>()
        val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
        server.createContext("/") { exchange ->
            paths.add(exchange.requestURI.path)
            val bytes = "[]".toByteArray()
            exchange.sendResponseHeaders(200, bytes.size.toLong())
            exchange.responseBody.use { it.write(bytes) }
        }
        server.start()
        try {
            val vm = LibraryViewModel(RuntimeEnvironment.getApplication())
            LibraryViewModel::class.java.getDeclaredField("credential").apply { isAccessible = true }
                .set(vm, DeviceCredential("http://127.0.0.1:${server.address.port}", "test", "test"))
            val books = LibrarySummary("books", "Books", "books", 12)
            val films = LibrarySummary("jellyfin:abc:1", "Films", "movies", 40)
            @Suppress("UNCHECKED_CAST")
            val state = LibraryViewModel::class.java.getDeclaredField("mutableState").apply { isAccessible = true }
                .get(vm) as MutableStateFlow<LibraryState>
            state.value = LibraryState(
                allLibraries = listOf(books, films),
                libraries = listOf(books, films),
                selected = films,
                initialLoading = false,
                grouping = PublicationGrouping.Books,
            )
            shadowOf(Looper.getMainLooper()).idle()

            // The device's copy of the server's libraries is already gone: the sign-out removed it before it ticked.
            DeviceLibraryEvents.changed()

            val deadline = System.nanoTime() + 5_000_000_000L
            while (System.nanoTime() < deadline && paths.none { it.endsWith("/books") }) {
                shadowOf(Looper.getMainLooper()).idle()
                Thread.sleep(20)
            }
            assertEquals("the rail falls back to the first publication library", "books", vm.state.value.selected?.id)
            assertTrue("the replacement shelf must load, requests were $paths", paths.any { it.endsWith("/books") })
        } finally {
            server.stop(0)
        }
    }
}
