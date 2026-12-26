package net.kdhmedia.mochil.video

import android.os.Looper
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.runBlocking
import net.kdhmedia.mochil.playback.PlaybackQuality
import net.kdhmedia.mochil.video.source.VideoPlaybackPreparation
import net.kdhmedia.mochil.video.source.VideoPlaybackVersion
import net.kdhmedia.mochil.video.source.VideoSource
import net.kdhmedia.mochil.video.source.VideoSourceRegistry
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.Shadows.shadowOf
import org.robolectric.annotation.Config

/**
 * Pressing Play on a source that resolves streams on the server starts a background job. If the viewer
 * leaves the catalogue (clears it or picks another library) before that job answers, the player must not
 * open later on top of whatever they are looking at now.
 */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35])
class VideoPendingPlayCancellationTest {
    private val sourceKey = "jellyfin:conn"

    private class BlockingSource(override val key: String) : VideoSource {
        val started = CountDownLatch(1)
        val release = CountDownLatch(1)

        override fun videos(libraryId: String, show: VideoShow?, season: Int?, query: String, offset: Int) = VideoPage(emptyList<VideoItem>(), null)
        override fun shows(libraryId: String, query: String, offset: Int) = VideoPage(emptyList<VideoShow>(), null)
        override fun details(libraryId: String, show: String?, itemId: String?) = VideoTitleDetails()
        override fun continueWatching(libraryId: String) = emptyList<VideoItem>()
        override fun dismissContinueWatching(item: VideoItem) = Unit
        override fun setWatched(item: VideoItem, watched: Boolean) = Unit
        override fun artworkUrl(path: String) = path
        override val artworkAuthorization: String? = null
        override fun streamUrl(item: VideoItem, quality: PlaybackQuality) = "https://example.invalid/stream/${item.id}"
        override fun fallbackUrl(item: VideoItem, quality: PlaybackQuality) = ""
        override val requiresPlaybackPreparation: Boolean = true

        override fun preparePlayback(item: VideoItem, quality: PlaybackQuality, version: String?): VideoPlaybackPreparation {
            started.countDown()
            release.await(5, TimeUnit.SECONDS)
            return VideoPlaybackPreparation(url = "https://example.invalid/stream/${item.id}")
        }

        override fun listVersions(item: VideoItem, quality: PlaybackQuality): List<VideoPlaybackVersion> {
            started.countDown()
            release.await(5, TimeUnit.SECONDS)
            return listOf(VideoPlaybackVersion(id = "v1", label = "1080p"))
        }
    }

    private val item = VideoItem(
        id = "one",
        libraryId = sourceKey,
        title = "Episode",
        show = "",
        season = 0,
        episode = 0,
        durationSeconds = 600.0,
        artworkPath = "",
        streamPath = "",
        hlsPath = "",
        resumeSeconds = 0.0,
        subtitles = emptyList(),
    )

    private fun viewModel(source: BlockingSource): VideoViewModel = VideoViewModel(
        RuntimeEnvironment.getApplication(),
        VideoSourceRegistry(credential = { null }, otherSource = { key -> source.takeIf { key == source.key } }),
    )

    private fun assertNoPlayerAfter(vm: VideoViewModel, source: BlockingSource, leave: (VideoViewModel) -> Unit) {
        val app = RuntimeEnvironment.getApplication()
        vm.open(sourceKey, "video")
        vm.play(item)
        assertTrue("the pending play should start asking the source", source.started.await(5, TimeUnit.SECONDS))
        leave(vm)
        source.release.countDown()
        val deadline = System.nanoTime() + TimeUnit.SECONDS.toNanos(1)
        while (System.nanoTime() < deadline) {
            shadowOf(Looper.getMainLooper()).idle()
            Thread.sleep(20)
        }
        assertNull("leaving the catalogue must cancel the pending play; a player opened later", shadowOf(app).nextStartedActivity)
    }

    @Test
    fun `clearing the library cancels a pending play`() {
        val source = BlockingSource(sourceKey)
        assertNoPlayerAfter(viewModel(source), source) { it.clearLibrary() }
    }

    @Test
    fun `changing the library cancels a pending play`() {
        val source = BlockingSource(sourceKey)
        assertNoPlayerAfter(viewModel(source), source) { it.open("jellyfin:other", "video") }
    }

    @Test
    fun `clearing or changing the library cancels a pending version lookup`() {
        for (leave in listOf<(VideoViewModel) -> Unit>({ it.clearLibrary() }, { it.open("jellyfin:other", "video") })) {
            val source = BlockingSource(sourceKey)
            val vm = viewModel(source)
            vm.open(sourceKey, "video")
            vm.openVersions(item)
            assertTrue("the version lookup should start", source.started.await(5, TimeUnit.SECONDS))
            val job = VideoViewModel::class.java.getDeclaredField("versionJob").apply { isAccessible = true }.get(vm) as kotlinx.coroutines.Job
            assertTrue("the version lookup should be active before leaving", job.isActive)
            leave(vm)
            assertTrue("a pending version lookup must be cancelled when the library changes", !job.isActive)
            source.release.countDown()
        }
    }
}
