package net.kdhmedia.mochil.video

import android.os.Looper
import com.sun.net.httpserver.HttpServer
import java.net.InetSocketAddress
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import net.kdhmedia.mochil.auth.DeviceCredential
import net.kdhmedia.mochil.catalogue.ShadowDeviceCredentialStore
import net.kdhmedia.mochil.video.source.VideoSourceRegistry
import org.junit.Assert.assertEquals
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.Shadows.shadowOf
import org.robolectric.annotation.Config

/**
 * Home fills itself with one row per video library. Two things matter and both were wrong the first time Home only
 * had resume rails: a library that comes back empty must not leave a heading over nothing, and asking again with the
 * same libraries must not put a network round trip behind every focus move.
 */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], shadows = [ShadowDeviceCredentialStore::class])
class VideoShelvesTest {
    @Test fun `home rows keep each library's newest titles and drop libraries that come back empty`() {
        val requests = AtomicInteger()
        val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
        server.createContext("/") { exchange ->
            requests.incrementAndGet()
            val query = exchange.requestURI.query.orEmpty()
            val body = if (query.contains("library=movies")) {
                """[{"id":"m1","library_id":"movies","title":"Heat","stream_url":"/stream"},{"id":"m2","library_id":"movies","title":"Ronin","stream_url":"/stream"}]"""
            } else {
                "[]"
            }.toByteArray()
            exchange.sendResponseHeaders(200, body.size.toLong())
            exchange.responseBody.use { it.write(body) }
        }
        server.start()
        try {
            val credential = DeviceCredential("http://127.0.0.1:${server.address.port}", "test", "test")
            val vm = VideoViewModel(RuntimeEnvironment.getApplication(), VideoSourceRegistry({ credential }))
            val libraries = listOf(VideoShelfRequest("movies", "Movies"), VideoShelfRequest("tv", "TV Series"))
            vm.loadShelves(libraries)
            val deadline = System.nanoTime() + TimeUnit.SECONDS.toNanos(5)
            while (vm.shelves.value.isEmpty() && System.nanoTime() < deadline) {
                shadowOf(Looper.getMainLooper()).idle()
                Thread.sleep(10)
            }
            val shelves = vm.shelves.value
            assertEquals(1, shelves.size)
            assertEquals("Movies", shelves.single().title)
            assertEquals(listOf("Heat", "Ronin"), shelves.single().items.map { it.title })

            // The same request list is the same question: Home recomposes on every D-pad step and must not re-ask.
            val asked = requests.get()
            vm.loadShelves(listOf(VideoShelfRequest("movies", "Movies"), VideoShelfRequest("tv", "TV Series")))
            shadowOf(Looper.getMainLooper()).idle()
            Thread.sleep(150)
            assertEquals(asked, requests.get())
        } finally {
            server.stop(0)
        }
    }
}
