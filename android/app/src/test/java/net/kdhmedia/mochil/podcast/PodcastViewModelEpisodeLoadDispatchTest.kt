package net.kdhmedia.mochil.podcast

import android.content.Context
import android.os.Looper
import com.sun.net.httpserver.HttpServer
import java.net.InetSocketAddress
import java.util.concurrent.atomic.AtomicInteger
import net.kdhmedia.mochil.audio.AudioDownloadMetadata
import net.kdhmedia.mochil.audio.AudioTrack
import net.kdhmedia.mochil.catalogue.DownloadLocationStore
import net.kdhmedia.mochil.auth.DeviceCredential
import net.kdhmedia.mochil.auth.DeviceCredentialStore
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.assertEquals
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
class EpisodeLoadCredentialShadow {
    @Implementation fun __constructor__(context: Context) {}
    @Implementation fun load(): DeviceCredential? = credential

    companion object {
        @Volatile var credential: DeviceCredential? = null
    }
}

@Implements(DownloadLocationStore::class)
class DownloadLocationStoreThreadShadow {
    @Implementation fun __constructor__(context: Context) {}

    @Implementation fun writeAudioIndex(value: String): Boolean = false
    @Implementation fun owns(uri: String?): Boolean { record(); return true }
    @Implementation fun canRead(uri: String?): Boolean { record(); return true }
    @Implementation fun delete(uri: String?): Boolean = true

    companion object {
        @Volatile var mainThreadId: Long = -1
        val mainThreadCalls = AtomicInteger(0)
        val backgroundCalls = AtomicInteger(0)

        private fun record() {
            if (Thread.currentThread().id == mainThreadId) mainThreadCalls.incrementAndGet()
            else backgroundCalls.incrementAndGet()
        }

        fun reset() {
            mainThreadCalls.set(0)
            backgroundCalls.set(0)
        }
    }
}

/**
 * Runs queued work only when pumped, on a real worker thread so a store/Binder lookup made by the
 * main continuation is distinguishable from the same lookup wrapped in withContext(IO).
 */
private class BackgroundPumpDispatcher : kotlinx.coroutines.CoroutineDispatcher() {
    private val queued = ArrayDeque<Runnable>()
    override fun dispatch(context: kotlin.coroutines.CoroutineContext, block: Runnable) {
        synchronized(queued) { queued.addLast(block) }
    }
    fun queuedCount(): Int = synchronized(queued) { queued.size }
    fun pump() {
        while (true) {
            val next = synchronized(queued) { queued.removeFirstOrNull() } ?: return
            var failure: Throwable? = null
            val worker = Thread({ runCatching { next.run() }.onFailure { failure = it } }, "pumped-io")
            worker.start()
            worker.join()
            failure?.let { throw it }
        }
    }
}

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], shadows = [EpisodeLoadCredentialShadow::class, DownloadLocationStoreThreadShadow::class])
class PodcastViewModelEpisodeLoadDispatchTest {
    private val io = BackgroundPumpDispatcher()

    private fun drain() {
        repeat(60) {
            io.pump()
            shadowOf(Looper.getMainLooper()).idle()
            if (io.queuedCount() == 0) {
                shadowOf(Looper.getMainLooper()).idle()
                if (io.queuedCount() == 0) return
            }
        }
    }

    private fun seedExternalEntry(withTrack: AudioTrack? = null) {
        val app = RuntimeEnvironment.getApplication()
        val entry = JSONObject()
            .put("key", withTrack?.let { "podcasts:${it.id}" } ?: "seeded-episode")
            .put("path", "")
            .put("external_uri", "content://com.example.tree/audio/1.mp3")
        if (withTrack != null) entry.put("track", AudioDownloadMetadata.encode(withTrack))
        app.getSharedPreferences("music_downloads", Context.MODE_PRIVATE).edit()
            .putString("items", JSONArray().put(entry).toString())
            .commit()
    }

    @Test fun loadingEpisodesComputesDownloadedIdsOffTheMainThread() {
        DownloadLocationStoreThreadShadow.mainThreadId = Thread.currentThread().id
        val app = RuntimeEnvironment.getApplication()
        seedExternalEntry()
        val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
        server.createContext("/api/android/v1/audio") { exchange ->
            val body = """[{"id":"ep1","library_id":"podcasts","title":"Episode 1","duration_seconds":60.0,"modified":"2026-01-01T00:00:00Z","feed_id":"show1","media_type":"audio/mpeg"}]""".encodeToByteArray()
            exchange.sendResponseHeaders(200, body.size.toLong())
            exchange.responseBody.use { it.write(body) }
            exchange.close()
        }
        server.start()
        try {
            EpisodeLoadCredentialShadow.credential = DeviceCredential("http://127.0.0.1:${server.address.port}", "device", "token")
            val vm = PodcastViewModel(app, io)
            drain() // initial downloadedIds refresh
            assertTrue(DownloadLocationStoreThreadShadow.backgroundCalls.get() > 0)
            DownloadLocationStoreThreadShadow.reset()

            vm.openShow(PodcastShow("show1", "Show", "", 1))
            assertTrue("the episode request should be queued on IO", io.queuedCount() > 0)
            io.pump() // network page
            shadowOf(Looper.getMainLooper()).idle() // success continuation on main

            assertEquals(
                "downloadedIds must not look up the download store or Binder on the main thread",
                0, DownloadLocationStoreThreadShadow.mainThreadCalls.get(),
            )
            assertEquals("the store lookup is now queued for IO", 0, DownloadLocationStoreThreadShadow.backgroundCalls.get())

            drain()
            assertEquals(0, DownloadLocationStoreThreadShadow.mainThreadCalls.get())
            assertTrue(DownloadLocationStoreThreadShadow.backgroundCalls.get() > 0)
            assertTrue("seeded-episode" in vm.state.value.downloadedIds)
            assertEquals(listOf("ep1"), vm.state.value.episodes.map(AudioTrack::id))
        } finally {
            server.stop(0)
        }
    }

    @Test fun offlineShowFallbackLooksUpDownloadsOffTheMainThread() {
        DownloadLocationStoreThreadShadow.mainThreadId = Thread.currentThread().id
        val app = RuntimeEnvironment.getApplication()
        val offlineTrack = AudioTrack(
            id = "ep1", libraryId = "podcasts", title = "Episode 1", artist = "Show", album = "Show",
            durationSeconds = 60.0, libraryKind = "podcasts", feedId = "show1",
        )
        seedExternalEntry(offlineTrack)
        val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
        server.createContext("/api/android/v1/podcast-shows") { exchange ->
            exchange.sendResponseHeaders(503, -1)
            exchange.close()
        }
        server.start()
        try {
            EpisodeLoadCredentialShadow.credential = DeviceCredential("http://127.0.0.1:${server.address.port}", "device", "token")
            val vm = PodcastViewModel(app, io)
            drain()
            DownloadLocationStoreThreadShadow.reset()

            vm.open("podcasts")
            assertTrue("the shows request should be queued on IO", io.queuedCount() > 0)
            io.pump() // ids refresh and failing shows page
            val backgroundBeforeMain = DownloadLocationStoreThreadShadow.backgroundCalls.get()
            shadowOf(Looper.getMainLooper()).idle() // failure continuation on main

            assertEquals(
                "offlineShows must not look up the download store or Binder on the main thread",
                0, DownloadLocationStoreThreadShadow.mainThreadCalls.get(),
            )
            assertEquals("the offline lookup is queued for IO, not run during the main continuation", backgroundBeforeMain, DownloadLocationStoreThreadShadow.backgroundCalls.get())

            drain()
            assertEquals(0, DownloadLocationStoreThreadShadow.mainThreadCalls.get())
            assertTrue(DownloadLocationStoreThreadShadow.backgroundCalls.get() > backgroundBeforeMain)
            assertEquals(listOf("show1"), vm.state.value.shows.map(PodcastShow::id))
            assertTrue(vm.state.value.offlineOnly)
        } finally {
            server.stop(0)
        }
    }
}
