package net.kdhmedia.mochil.video

import android.content.Context
import androidx.media3.datasource.DataSpec
import androidx.test.core.app.ApplicationProvider
import com.sun.net.httpserver.HttpServer
import java.net.InetSocketAddress
import net.kdhmedia.mochil.auth.DeviceCredential
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner

/**
 * The player's data source sends each origin's own headers and the Mochil credential only to the Mochil server.
 */
@RunWith(RobolectricTestRunner::class)
class VideoPlaybackDataSourceTest {
    private fun headersSent(
        path: String,
        credential: (String) -> DeviceCredential,
        entries: (String) -> List<VideoPlaybackEntry>,
    ): Map<String, String> {
        val captured = LinkedHashMap<String, String>()
        val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
        server.createContext("/") { exchange ->
            exchange.requestHeaders.forEach { (name, values) -> captured[name.lowercase()] = values.joinToString(", ") }
            val body = byteArrayOf(1)
            exchange.sendResponseHeaders(200, body.size.toLong())
            exchange.responseBody.use { it.write(body) }
        }
        server.start()
        try {
            val base = "http://127.0.0.1:${server.address.port}"
            val context = ApplicationProvider.getApplicationContext<Context>()
            val source = videoPlaybackDataSource(context, entries(base), credential(base)).createDataSource()
            try {
                source.open(DataSpec.Builder().setUri("$base$path").build())
                source.read(ByteArray(1), 0, 1)
            } finally {
                source.close()
            }
        } finally {
            server.stop(0)
        }
        return captured
    }

    private fun entry(url: String, headers: Map<String, String>) = VideoPlaybackEntry(
        libraryId = "jellyfin:abc:v1",
        itemId = "m1",
        title = "Blade Runner",
        url = url,
        fallbackUrl = "",
        positionMs = 0,
        durationSeconds = 100.0,
        subtitles = "",
        authorization = headers,
    )

    @Test
    fun `a third party stream gets its own header and never the mochil device bearer`() {
        val emby = mapOf("X-Emby-Authorization" to "MediaBrowser Token=\"token-1\"")
        val captured = headersSent(
            path = "/a",
            credential = { DeviceCredential("http://mochil.example", "device-1", "mochil-device-token") },
            entries = { base -> listOf(entry("$base/a", emby)) },
        )

        assertEquals("MediaBrowser Token=\"token-1\"", captured["x-emby-authorization"])
        assertNull("the Mochil device token must not reach a Jellyfin/debrid origin", captured["authorization"])
    }

    @Test
    fun `the mochil server still receives the device bearer`() {
        val captured = headersSent(
            path = "/api/stream",
            credential = { base -> DeviceCredential(base, "device-1", "mochil-device-token") },
            entries = { emptyList() },
        )

        assertEquals("Bearer mochil-device-token", captured["authorization"])
    }
}
