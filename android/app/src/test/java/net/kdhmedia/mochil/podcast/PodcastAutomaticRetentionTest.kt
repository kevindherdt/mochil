package net.kdhmedia.mochil.podcast

import android.content.Context
import android.os.Looper
import com.sun.net.httpserver.HttpServer
import java.io.File
import java.net.InetSocketAddress
import java.util.concurrent.atomic.AtomicInteger
import net.kdhmedia.mochil.audio.AudioDownloadMetadata
import net.kdhmedia.mochil.audio.AudioTrack
import net.kdhmedia.mochil.audio.OfflineAudioStore
import net.kdhmedia.mochil.audio.identityKey
import net.kdhmedia.mochil.auth.DeviceCredential
import net.kdhmedia.mochil.auth.DeviceCredentialStore
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.Shadows.shadowOf
import org.robolectric.annotation.Config
import org.robolectric.annotation.Implementation
import org.robolectric.annotation.Implements

@Implements(DeviceCredentialStore::class)
class PodcastRetentionCredentialShadow {
    @Implementation fun __constructor__(context: Context) {}
    @Implementation fun load(): DeviceCredential? = credential

    companion object {
        @Volatile var credential: DeviceCredential? = null
    }
}

/**
 * Automatic podcast retention must pick the newest episodes of the show, whatever sort/filter the
 * visible episode list is using. Otherwise opening a show sorted Oldest (or filtered) treats that
 * page as the "newest" list and deletes the newer downloads the user already has.
 */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], shadows = [PodcastRetentionCredentialShadow::class])
class PodcastAutomaticRetentionTest {
    private fun episode(id: String, title: String, modified: String): JSONObject = JSONObject()
        .put("id", id)
        .put("library_id", "podcasts")
        .put("title", title)
        .put("duration_seconds", 60.0)
        .put("modified", modified)
        .put("feed_id", "show1")
        .put("media_type", "audio/mpeg")

    private fun waitUntil(message: String, timeoutMs: Long = 10_000, condition: () -> Boolean) {
        val deadline = System.nanoTime() + timeoutMs * 1_000_000
        while (System.nanoTime() < deadline) {
            shadowOf(Looper.getMainLooper()).idle()
            if (condition()) return
            Thread.sleep(10)
        }
        shadowOf(Looper.getMainLooper()).idle()
        assertTrue(message, condition())
    }

    @Test fun openingAShowSortedOldestStillRetainsTheNewestDownloadedEpisode() {
        val app = RuntimeEnvironment.getApplication()
        val now = java.time.Instant.now().toEpochMilli()
        val old = AudioTrack("old", "podcasts", "Old", "Show", "Show", 60.0, libraryKind = "podcasts", feedId = "show1", publishedAtMillis = now - 30_000)
        val middle = AudioTrack("middle", "podcasts", "Middle", "Show", "Show", 60.0, libraryKind = "podcasts", feedId = "show1", publishedAtMillis = now - 20_000)
        val new = AudioTrack("new", "podcasts", "New", "Show", "Show", 60.0, libraryKind = "podcasts", feedId = "show1", publishedAtMillis = now - 10_000)
        val newestRequests = AtomicInteger(0)

        val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
        val newest = JSONArray(listOf(episode("new", "New", "2026-12-01T00:00:10Z"), episode("middle", "Middle", "2026-12-01T00:00:20Z"), episode("old", "Old", "2026-12-01T00:00:30Z")))
        val oldest = JSONArray(listOf(episode("old", "Old", "2026-12-01T00:00:30Z"), episode("middle", "Middle", "2026-12-01T00:00:20Z"), episode("new", "New", "2026-12-01T00:00:10Z")))
        server.createContext("/api/android/v1/audio") { exchange ->
            val query = exchange.requestURI.rawQuery.orEmpty()
            val sortOldest = query.contains("sort=oldest")
            if (!sortOldest) newestRequests.incrementAndGet()
            val body = (if (sortOldest) oldest else newest).toString().encodeToByteArray()
            exchange.sendResponseHeaders(200, body.size.toLong())
            exchange.responseBody.use { it.write(body) }
            exchange.close()
        }
        server.createContext("/api/android/v1/podcast-stream/") { exchange ->
            val body = "downloadable audio".encodeToByteArray()
            exchange.sendResponseHeaders(200, body.size.toLong())
            exchange.responseBody.use { it.write(body) }
            exchange.close()
        }
        server.start()
        try {
            PodcastRetentionCredentialShadow.credential = DeviceCredential("http://127.0.0.1:${server.address.port}", "device", "token")
            // The show already has the newest episode downloaded locally.
            val musicDir = File(app.filesDir, "music").apply { mkdirs() }
            val local = File(musicDir, "new.mp3").apply { writeText("new audio bytes") }
            val entry = JSONObject()
                .put("key", new.identityKey)
                .put("path", local.absolutePath)
                .put("track", AudioDownloadMetadata.encode(new))
            app.getSharedPreferences("music_downloads", Context.MODE_PRIVATE).edit()
                .putString("items", JSONArray().put(entry).toString())
                .commit()
            app.getSharedPreferences("podcast_device_policies", Context.MODE_PRIVATE).edit()
                .putString("show1", JSONObject().put("auto_download", true).put("retain_downloads", 1).put("unmetered_only", false).toString())
                .commit()

            val vm = PodcastViewModel(app)
            vm.setEpisodeSort(PodcastEpisodeSort.Oldest)
            vm.openShow(PodcastShow("show1", "Show", "", 3))
            // Before the fix the oldest page is applied directly: either the newest local file is
            // removed or the old one is downloaded. After the fix a Newest/All page is fetched instead.
            waitUntil("the show's episode page and automatic retention should settle") {
                newestRequests.get() > 0 || !OfflineAudioStore(app).contains(new) || OfflineAudioStore(app).contains(old)
            }
            if (newestRequests.get() > 0) Thread.sleep(300)

            val stored = OfflineAudioStore(app).tracks(null).map(AudioTrack::id).toSet()
            assertTrue("the newest downloaded episode must be kept, stored=$stored", "new" in stored)
            assertFalse("the oldest episode must not be downloaded over the retained newest one, stored=$stored", "old" in stored)
            assertTrue(old.id !in vm.state.value.downloadedIds)
        } finally {
            server.stop(0)
        }
    }
}
