package net.kdhmedia.mochil.jellyfin

import android.content.Context
import androidx.test.core.app.ApplicationProvider
import java.io.IOException
import net.kdhmedia.mochil.catalogue.DeviceLibraryEvents
import net.kdhmedia.mochil.catalogue.LibrarySummary
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner

/**
 * The rail is drawn by a view model the settings screen never shares, so the registry has to say when the rows moved.
 * A missing tick is the "signed in, waited, restarted" bug that made people look at their server instead of the app.
 */
@RunWith(RobolectricTestRunner::class)
class JellyfinLibraryRegistryTest {
    private val context: Context = ApplicationProvider.getApplicationContext()
    private val directory = JellyfinLibraryDirectory(context)

    private val connection = JellyfinConnection(
        id = "abc",
        name = "jelly.example",
        serverUrl = "https://jelly.example",
        userId = "user-1",
        deviceId = "device-1",
        accessToken = "token-1",
    )

    private class ViewsTransport(private val answer: () -> JellyfinResponse) : JellyfinTransport {
        override fun post(url: String, headers: Map<String, String>, body: String): JellyfinResponse = error("not here")
        override fun get(url: String, headers: Map<String, String>): JellyfinResponse = answer()
        override fun delete(url: String, headers: Map<String, String>): JellyfinResponse = error("not here")
    }

    private fun registry(client: JellyfinLibraryClient) =
        JellyfinLibraryRegistry(context, client = client, directory = directory)

    @Test
    fun `a sign-in tells the rail its rows changed`() {
        val before = DeviceLibraryEvents.revision.value
        val transport = ViewsTransport {
            JellyfinResponse(200, """{"Items":[{"Id":"films","Name":"Films","CollectionType":"movies","RecursiveItemCount":7}]}""")
        }

        registry(JellyfinLibraryClient(transport)).refresh(connection)

        assertEquals(before + 1, DeviceLibraryEvents.revision.value)
        // One rail row per server; the catalog is a row inside its screen.
        assertEquals(listOf("jellyfin:abc"), directory.libraries().map { it.id })
        assertEquals(listOf("films"), directory.views("abc").map { it.id })
    }

    @Test
    fun `a server that cannot be reached leaves the rail alone`() {
        val before = DeviceLibraryEvents.revision.value

        registry(JellyfinLibraryClient(ViewsTransport { throw IOException("offline") })).refresh(connection)

        assertEquals("an unreachable server keeps its last known rows", before, DeviceLibraryEvents.revision.value)
        assertTrue(directory.libraries().isEmpty())
    }

    @Test
    fun `signing out tells the rail too`() {
        val before = DeviceLibraryEvents.revision.value
        directory.save(connection, listOf(JellyfinView("films", "Films", "movies", 7)))

        registry(JellyfinLibraryClient(ViewsTransport { JellyfinResponse(401, "") })).forget("abc")

        assertEquals(before + 1, DeviceLibraryEvents.revision.value)
        assertTrue(directory.libraries().isEmpty())
    }
}
