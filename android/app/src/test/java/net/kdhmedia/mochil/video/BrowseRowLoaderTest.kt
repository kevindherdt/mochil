package net.kdhmedia.mochil.video

import java.util.concurrent.atomic.AtomicInteger
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * A poster page asks for rows as they come into view, and a server with thirty catalogs must not be asked thirty things
 * at once. These pin the three rules that keep that cheap: at most three out together, an answer is kept, and a row that
 * left the screen before its turn is never fetched.
 */
class BrowseRowLoaderTest {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)

    @After fun stop() = scope.cancel()

    private fun catalog(n: Int) = VideoCatalog("jellyfin:s:$n", "Row $n", "movies", 5)

    private fun shelf(c: VideoCatalog) = VideoBrowseShelf(
        c, items = listOf(VideoItem("i${c.libraryId}", c.libraryId, "t", "", 0, 0, 0.0, "", "/s", "", 0.0, emptyList())),
    )

    private suspend fun until(what: String, check: () -> Boolean) = withTimeout(5_000) {
        while (!check()) delay(5)
    }.also { assertTrue(what, check()) }

    @Test fun `at most three requests are out at once`() = runBlocking {
        val running = AtomicInteger()
        val peak = AtomicInteger()
        val gate = CompletableDeferred<Unit>()
        val loader = BrowseRowLoader(scope) { c, _ ->
            peak.accumulateAndGet(running.incrementAndGet(), ::maxOf)
            gate.await()
            running.decrementAndGet()
            shelf(c)
        }
        val rows = (1..10).map(::catalog)

        rows.forEach { loader.request(it, false) }
        until("three are out") { running.get() == 3 }
        delay(100)
        assertEquals(3, running.get())

        gate.complete(Unit)
        until("every row landed") { loader.rows.value.values.count { it is BrowseRowLoad.Ready } == 10 }
        assertEquals(3, peak.get())
    }

    @Test fun `an answered row is kept and asked once, an empty one too`() = runBlocking {
        val asked = AtomicInteger()
        val loader = BrowseRowLoader(scope) { c, _ ->
            asked.incrementAndGet()
            if (c.libraryId.endsWith(":2")) null else shelf(c)
        }
        val one = catalog(1)
        val two = catalog(2)

        repeat(3) { loader.request(one, false); loader.request(two, false) }
        until("both answered") { loader.rows.value.size == 2 && loader.rows.value.values.none { it === BrowseRowLoad.Pending } }
        loader.request(one, false)
        loader.request(two, false)
        delay(50)

        assertEquals(2, asked.get())
        assertTrue(loader.rows.value.getValue(browseRowKey(one, false)) is BrowseRowLoad.Ready)
        assertEquals(BrowseRowLoad.Empty, loader.rows.value.getValue(browseRowKey(two, false)))
    }

    @Test fun `a row that failed is asked again the next time it is wanted`() = runBlocking {
        val asked = AtomicInteger()
        val loader = BrowseRowLoader(scope) { c, _ ->
            if (asked.incrementAndGet() == 1) error("down") else shelf(c)
        }
        val row = catalog(1)

        loader.request(row, false)
        until("failed") { loader.rows.value[browseRowKey(row, false)] === BrowseRowLoad.Failed }
        loader.request(row, false)
        until("landed") { loader.rows.value[browseRowKey(row, false)] is BrowseRowLoad.Ready }

        assertEquals(2, asked.get())
    }

    @Test fun `a row released before its turn is never fetched`() = runBlocking {
        val askedIds = java.util.Collections.synchronizedList(mutableListOf<String>())
        val gate = CompletableDeferred<Unit>()
        val loader = BrowseRowLoader(scope, parallel = 1) { c, _ ->
            askedIds += c.libraryId
            gate.await()
            shelf(c)
        }
        val first = catalog(1)
        val scrolledPast = catalog(2)

        loader.request(first, false)
        until("first is out") { askedIds.size == 1 }
        loader.request(scrolledPast, false)
        loader.release(scrolledPast, false)
        gate.complete(Unit)
        until("first landed") { loader.rows.value[browseRowKey(first, false)] is BrowseRowLoad.Ready }
        delay(100)

        assertEquals(listOf(first.libraryId), askedIds.toList())
        assertTrue(browseRowKey(scrolledPast, false) !in loader.rows.value)
    }

    @Test fun `a row already out is let finish when it scrolls away, so coming back is free`() = runBlocking {
        val gate = CompletableDeferred<Unit>()
        val loader = BrowseRowLoader(scope) { c, _ -> gate.await(); shelf(c) }
        val row = catalog(1)

        loader.request(row, false)
        delay(50)
        loader.release(row, false)
        gate.complete(Unit)

        until("landed") { loader.rows.value[browseRowKey(row, false)] is BrowseRowLoad.Ready }
    }

    @Test fun `Movies and Series rows of one catalog are cached apart`() = runBlocking {
        val asked = AtomicInteger()
        val loader = BrowseRowLoader(scope) { c, _ -> asked.incrementAndGet(); shelf(c) }
        val row = catalog(1)

        loader.request(row, false)
        loader.request(row, true)
        until("both") { loader.rows.value.size == 2 && loader.rows.value.values.all { it is BrowseRowLoad.Ready } }

        assertEquals(2, asked.get())
    }

    @Test fun `clear forgets everything so the page asks again`() = runBlocking {
        val asked = AtomicInteger()
        val loader = BrowseRowLoader(scope) { c, _ -> asked.incrementAndGet(); shelf(c) }
        val row = catalog(1)
        loader.request(row, false)
        until("landed") { loader.rows.value[browseRowKey(row, false)] is BrowseRowLoad.Ready }

        loader.clear()
        loader.request(row, false)
        until("landed again") { loader.rows.value[browseRowKey(row, false)] is BrowseRowLoad.Ready }

        assertEquals(2, asked.get())
    }
}
