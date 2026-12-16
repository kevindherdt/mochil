package net.kdhmedia.mochil.hermes

import com.sun.net.httpserver.HttpServer
import java.net.InetSocketAddress
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import net.kdhmedia.mochil.auth.DeviceCredential
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35])
class HermesSpeakerPrefetchTest {
    @Test fun aLongReplyFetchesAtMostTwoSentencesAndBoundsBufferedAudio() {
        val sentenceCount = 8
        val pcm = ByteArray(64 * 1024)
        val active = AtomicInteger(0)
        val maxActive = AtomicInteger(0)
        val started = CountDownLatch(sentenceCount)
        val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
        val handlers = Executors.newCachedThreadPool()
        server.executor = handlers
        server.createContext("/api/android/v1/narration/stream") { exchange ->
            exchange.requestBody.use { it.readBytes() }
            val now = active.incrementAndGet()
            maxActive.accumulateAndGet(now, ::maxOf)
            started.countDown()
            try {
                exchange.responseHeaders.add("X-Sample-Rate", "24000")
                exchange.sendResponseHeaders(200, pcm.size.toLong())
                exchange.responseBody.use { output ->
                    var offset = 0
                    while (offset < pcm.size) {
                        val count = minOf(4096, pcm.size - offset)
                        output.write(pcm, offset, count)
                        output.flush()
                        offset += count
                        Thread.sleep(1)
                    }
                }
            } catch (_: Exception) {
                // The speaker stops after the test has observed the prefetch window.
            } finally {
                active.decrementAndGet()
                exchange.close()
            }
        }
        server.start()
        val speaker = HermesSpeaker(
            client = HermesClient(),
            credential = { DeviceCredential("http://127.0.0.1:${server.address.port}", "device", "token") },
            voice = { null },
            onChange = {},
            prebufferSeconds = 0.0,
        )
        try {
            speaker.begin()
            val text = buildString {
                repeat(sentenceCount) { index -> append("Sentence $index ${"word ".repeat(8)}. ") }
            }
            speaker.push(text)
            speaker.end()
            assertTrue("all sentences should eventually be spoken", started.await(10, TimeUnit.SECONDS))
            speaker.stop()

            assertTrue("at most two sentence requests may be open at once, saw ${maxActive.get()}", maxActive.get() <= 2)
            assertTrue(
                "retained PCM must be bounded by two sentences, peak=${speaker.peakBufferedPcmBytes()} limit=${2 * pcm.size}",
                speaker.peakBufferedPcmBytes() <= 2 * pcm.size,
            )
        } finally {
            speaker.stop()
            server.stop(0)
            handlers.shutdownNow()
        }
    }
}
