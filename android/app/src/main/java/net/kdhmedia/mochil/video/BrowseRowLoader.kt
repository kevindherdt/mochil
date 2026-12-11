package net.kdhmedia.mochil.video

import java.util.concurrent.ConcurrentHashMap
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Semaphore
import kotlinx.coroutines.sync.withPermit

/** Where one poster row is: asked and waiting, answered, answered with nothing, or failed. */
internal sealed interface BrowseRowLoad {
    /** Asked for and not answered yet; the row draws placeholders. */
    data object Pending : BrowseRowLoad

    data class Ready(val shelf: VideoBrowseShelf) : BrowseRowLoad

    /** The catalog holds nothing this app can draw. The row is not shown, rather than a heading over nothing. */
    data object Empty : BrowseRowLoad

    /** The request failed. Asking again is allowed the next time the row comes into view. */
    data object Failed : BrowseRowLoad
}

/** The cache key of one row: a catalog is a row on one tab only, but the tab is part of what was asked. */
internal fun browseRowKey(catalog: VideoCatalog, series: Boolean): String =
    (if (series) "series:" else "movies:") + catalog.libraryId

/**
 * Fetches poster rows on demand, a few at a time, and remembers what it fetched for as long as it lives.
 *
 * Rows are asked for by the screen as they come near the viewport, not by the page when it opens: a server with
 * thirty catalogs costs the three that are on screen, and the rest cost nothing until a person scrolls to them. Two
 * rules keep that cheap on a small box. At most [parallel] requests run together, and a row that scrolled away before
 * its turn came is dropped from the queue by [release] instead of being fetched for nobody.
 *
 * An answer is kept — including an empty one — so scrolling back, or switching Movies → Series → Movies, asks nothing
 * again. A failure is not kept, because the next look should be allowed to succeed.
 *
 * Ask and release from one thread (the main thread, from a ViewModel): the request itself runs wherever [fetch] puts it.
 */
internal class BrowseRowLoader(
    private val scope: CoroutineScope,
    private val parallel: Int = BROWSE_ROWS_IN_FLIGHT,
    private val fetch: suspend (VideoCatalog, Boolean) -> VideoBrowseShelf?,
) {
    private val turn = Semaphore(parallel)
    private val state = MutableStateFlow<Map<String, BrowseRowLoad>>(emptyMap())
    // Written from the request's own coroutine as well as the caller, so they are concurrent maps and not plain ones.
    private val jobs = ConcurrentHashMap<String, Job>()
    private val started: MutableSet<String> = ConcurrentHashMap.newKeySet()

    val rows: StateFlow<Map<String, BrowseRowLoad>> = state.asStateFlow()

    /** Asks for the row unless it is answered or already on its way. */
    fun request(catalog: VideoCatalog, series: Boolean) {
        val key = browseRowKey(catalog, series)
        when (state.value[key]) {
            is BrowseRowLoad.Ready, BrowseRowLoad.Empty, BrowseRowLoad.Pending -> return
            else -> Unit
        }
        state.update { it + (key to BrowseRowLoad.Pending) }
        jobs[key] = scope.launch {
            val outcome = turn.withPermit {
                started += key
                try {
                    val shelf = try {
                        fetch(catalog, series)
                    } catch (cancelled: CancellationException) {
                        throw cancelled
                    } catch (failure: Exception) {
                        return@withPermit BrowseRowLoad.Failed
                    }
                    if (shelf == null || (shelf.items.isEmpty() && shelf.shows.isEmpty())) BrowseRowLoad.Empty else BrowseRowLoad.Ready(shelf)
                } finally {
                    started -= key
                }
            }
            jobs -= key
            state.update { it + (key to outcome) }
        }
    }

    /**
     * The row left the viewport. A request still waiting for its turn is dropped; one already out is let finish,
     * because its answer is cached and the person may be scrolling back.
     */
    fun release(catalog: VideoCatalog, series: Boolean) {
        val key = browseRowKey(catalog, series)
        if (key in started || state.value[key] != BrowseRowLoad.Pending) return
        jobs.remove(key)?.cancel()
        state.update { it - key }
    }

    /** Forgets every answer: a pull to refresh, or a server whose catalogs changed. */
    fun clear() {
        jobs.values.forEach(Job::cancel)
        jobs.clear()
        started.clear()
        state.value = emptyMap()
    }
}
