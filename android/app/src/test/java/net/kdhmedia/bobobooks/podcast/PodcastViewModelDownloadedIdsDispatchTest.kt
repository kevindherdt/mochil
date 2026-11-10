package net.kdhmedia.bobobooks.podcast

import android.os.Looper
import java.io.File
import net.kdhmedia.bobobooks.auth.DeviceCredential
import net.kdhmedia.bobobooks.auth.DeviceCredentialStore
import org.junit.Assert.*
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.Shadows.shadowOf
import org.robolectric.annotation.Config
import org.robolectric.annotation.Implementation
import org.robolectric.annotation.Implements
import android.content.Context

@Implements(DeviceCredentialStore::class)
class PodcastViewModelCredentialStoreShadow {
    @Implementation fun __constructor__(context: Context) {}
    @Implementation fun load(): DeviceCredential? = null
}

/**
 * downloads.ids() ultimately reads a real OfflineAudioStore entry, including a disk/Binder round
 * trip for externally-stored episodes -- it must never run synchronously on the thread that
 * constructs or re-opens the ViewModel (that thread is the UI main thread in production).
 */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], shadows = [PodcastViewModelCredentialStoreShadow::class])
class PodcastViewModelDownloadedIdsDispatchTest {
    private fun seedOneOfflineEpisode() {
        val app = RuntimeEnvironment.getApplication()
        val dir = File(app.filesDir, "music").apply { mkdirs() }
        val seeded = File(dir, "seeded.mp3").apply { writeText("fake audio bytes") }
        app.getSharedPreferences("music_downloads", Context.MODE_PRIVATE).edit()
            .putString("items", """[{"key":"seeded-episode","path":"${seeded.absolutePath}","external_uri":null}]""")
            .commit()
    }

    @Test fun constructingTheViewModelDoesNotBlockOnDownloadedIdsBeforeTheMainLooperIdles() {
        seedOneOfflineEpisode()
        val vm = PodcastViewModel(RuntimeEnvironment.getApplication())
        assertTrue(
            "downloadedIds must not be computed synchronously during construction -- that would mean " +
                "downloads.ids() (a disk/Binder call) ran on the calling (main) thread",
            vm.state.value.downloadedIds.isEmpty(),
        )
        val deadline = System.nanoTime() + java.util.concurrent.TimeUnit.SECONDS.toNanos(5)
        while (vm.state.value.downloadedIds.isEmpty() && System.nanoTime() < deadline) {
            shadowOf(Looper.getMainLooper()).idle()
            Thread.sleep(10)
        }
        assertEquals(setOf("seeded-episode"), vm.state.value.downloadedIds)
    }

    @Test fun openingALibraryDoesNotBlockOnDownloadedIdsBeforeTheMainLooperIdles() {
        seedOneOfflineEpisode()
        val vm = PodcastViewModel(RuntimeEnvironment.getApplication())
        fun waitForIds() {
            val deadline = System.nanoTime() + java.util.concurrent.TimeUnit.SECONDS.toNanos(5)
            while (vm.state.value.downloadedIds.isEmpty() && System.nanoTime() < deadline) {
                shadowOf(Looper.getMainLooper()).idle()
                Thread.sleep(10)
            }
        }
        waitForIds()
        assertEquals(setOf("seeded-episode"), vm.state.value.downloadedIds)

        vm.open("library-2")
        assertTrue(
            "open() must reset downloadedIds to empty and refresh it asynchronously, never inline",
            vm.state.value.downloadedIds.isEmpty(),
        )
        waitForIds()
        assertEquals(setOf("seeded-episode"), vm.state.value.downloadedIds)
    }
}
