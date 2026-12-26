package net.kdhmedia.mochil.video

import android.os.Looper
import java.util.Collections
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.runBlocking
import net.kdhmedia.mochil.auth.DeviceCredential
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/**
 * The progress outbox encrypts and writes on disk. That must happen off the UI thread, in submission
 * order, and the last save taken as the player closes must still reach disk after its scope is cancelled.
 */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35])
class VideoProgressOffMainThreadTest {
    @Test
    fun `saves write off the main thread in order and the closing save survives scope cancellation`() = runBlocking {
        assertSame("the test must exercise submission from the main thread", Looper.getMainLooper(), Looper.myLooper())
        val writes = Collections.synchronizedList(mutableListOf<Pair<Double, Boolean>>())
        val written = CountDownLatch(3)
        var bytes: ByteArray? = null
        val job = SupervisorJob()
        val scope = CoroutineScope(job + Dispatchers.Main.immediate)
        val credential = DeviceCredential("http://127.0.0.1:1", "tv", "fixture")
        val owner = videoProgressOwner(credential)
        // The journal's owner must match the reporter's credential-derived owner.
        val realJournal = VideoProgressJournal(owner, { bytes }, { data ->
            val pending = JSONObject(data.decodeToString()).getJSONArray("pending").getJSONObject(0)
            writes += pending.getDouble("position") to (Looper.myLooper() == Looper.getMainLooper())
            if (writes.size == 1) Thread.sleep(250)
            bytes = data
            written.countDown()
            true
        })
        val reporter = VideoProgressReporter(scope, now = { 100 }, epochNow = { 1000 }, journal = realJournal)
        val entry = VideoPlaybackEntry("lib", "item", "Episode", "", "", 0, 600.0, "")

        val started = System.nanoTime()
        reporter.submit(credential, entry, 10_000, 600_000, false, false)
        val submitMillis = TimeUnit.NANOSECONDS.toMillis(System.nanoTime() - started)
        assertTrue("submit blocked the main thread for ${submitMillis}ms while encryption/disk write ran", submitMillis < 150)
        reporter.submit(credential, entry, 20_000, 600_000, false, false)
        reporter.submit(credential, entry, 30_000, 600_000, false, false)

        // The player is closed and its lifecycle scope cancelled before the writer finishes.
        job.cancelAndJoin()
        assertTrue("the final save was dropped when the player closed", written.await(5, TimeUnit.SECONDS))
        val saved = synchronized(writes) { writes.toList() }
        assertTrue("a journal save ran on the main thread: $saved", saved.none { it.second })
        assertEquals("saves must be applied in submission order", listOf(10.0, 20.0, 30.0), saved.map { it.first })
        assertEquals("the last save is the durable one", 30.0, realJournal.entries().single().positionSeconds, 0.0)
        reporter.close()
    }
}
