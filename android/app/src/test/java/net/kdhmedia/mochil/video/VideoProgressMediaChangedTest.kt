package net.kdhmedia.mochil.video

import com.sun.net.httpserver.HttpServer
import java.net.InetSocketAddress
import java.util.Collections
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import net.kdhmedia.mochil.auth.DeviceCredential
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * A 412 means the video file's media revision moved on, so that checkpoint can never be accepted for
 * this file version. It must stop being retried, and it must not disturb another title's checkpoint.
 */
class VideoProgressMediaChangedTest {
    @Test
    fun `a media changed answer drops only that pending entry and is never retried`() = runBlocking {
        val requests = Collections.synchronizedList(mutableListOf<String>())
        val otherReceived = java.util.concurrent.CountDownLatch(1)
        val acceptOther = java.util.concurrent.atomic.AtomicBoolean(false)
        val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
        server.createContext("/api/android/v1/video-progress/") { exchange ->
            try {
                val body = JSONObject(exchange.requestBody.use { it.readBytes().decodeToString() })
                val media = body.optString("expected_media_revision")
                requests += media
                when {
                    media == "file-v1" -> exchange.sendResponseHeaders(412, -1)
                    acceptOther.get() -> {
                        val response = """{"revision":9,"position_seconds":${body.getDouble("position_seconds")},"finished":false}""".toByteArray()
                        exchange.sendResponseHeaders(200, response.size.toLong())
                        exchange.responseBody.use { it.write(response) }
                        otherReceived.countDown()
                    }
                    else -> {
                        otherReceived.countDown()
                        exchange.sendResponseHeaders(503, -1)
                    }
                }
            } finally {
                exchange.close()
            }
        }
        server.start()
        val firstJob = SupervisorJob()
        val firstScope = CoroutineScope(firstJob + Dispatchers.Default)
        val secondJob = SupervisorJob()
        val secondScope = CoroutineScope(secondJob + Dispatchers.Default)
        try {
            val credential = DeviceCredential("http://127.0.0.1:${server.address.port}", "tv", "fixture")
            val owner = videoProgressOwner(credential)
            var bytes: ByteArray? = null
            val journal = VideoProgressJournal(owner, { bytes }, { bytes = it; true })
            journal.put(PendingVideoProgress(owner, "lib", "stale", 12.0, 600.0, 7, false, mediaRevision = "file-v1"))
            journal.put(PendingVideoProgress(owner, "lib", "other", 20.0, 600.0, 8, false, mediaRevision = "file-v2"))

            VideoProgressReporter(firstScope, { 100 }, { 1000 }, journal).replay(credential)
            withTimeout(5_000) {
                while (journal.entries().any { it.itemId == "stale" }) delay(10)
            }
            assertEquals("the changed-file entry is gone and the other entry stays",
                listOf("other"), journal.entries().map { it.itemId })
            assertTrue("the other title was requested once", otherReceived.await(5, TimeUnit.SECONDS))
            firstScope.cancel(); firstJob.join()

            acceptOther.set(true)
            // A fresh player session replays what is left; the 412 entry must not be requested again.
            val second = VideoProgressReporter(secondScope, { 100 }, { 1000 }, journal)
            second.replay(credential)
            withTimeout(5_000) {
                while (journal.entries().isNotEmpty()) delay(10)
            }
            assertEquals("a final 412 entry is not retried", 1, requests.count { it == "file-v1" })
            assertEquals("the surviving entry is retried and then cleared", 2, requests.count { it == "file-v2" })
            assertTrue(journal.entries().isEmpty())
        } finally {
            firstScope.cancel(); secondScope.cancel()
            server.stop(0)
            firstJob.join(); secondJob.join()
        }
    }
}
