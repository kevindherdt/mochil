package net.kdhmedia.mochil.video

import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.channelFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Semaphore
import kotlinx.coroutines.sync.withPermit

/**
 * How one tab of a server's browse screen is cached: the tab and the catalogs under it, in order.
 *
 * The key carries the catalogs, not just the tab, because a server's views can change between refreshes and rows
 * fetched for `Popular, Trending, Netflix` would be the wrong rows under `Popular, Recently Added, Netflix`.
 */
fun browseShelfKey(catalogs: List<VideoCatalog>, series: Boolean): String =
    (if (series) "series:" else "movies:") + catalogs.joinToString("|") { it.libraryId }

/**
 * A server's browse rows, emitted while they land: one request per catalog, one row per catalog that answered with
 * something, in the order the catalogs were given.
 *
 * The rows are deliberately independent. Nine catalogs is nine requests, and a page that waits for all of them is a
 * spinner over an empty screen, so every row is asked on its own and the first one that answers is drawn while the
 * rest are still in flight. A row that fails or comes back empty is missing from the list instead of being drawn as a
 * heading over nothing — one dead view must not leave a hole in the page or an error over the rows that worked.
 *
 * At most [parallel] requests are out at once: a server with thirty catalogs asked all at once is thirty sockets
 * against one small box, and the later rows are the ones nobody is looking at yet.
 *
 * Emitted lists only ever grow and stay in catalog order, so a collector can replace what it draws with each one.
 */
internal fun videoBrowseShelves(
    catalogs: List<VideoCatalog>,
    parallel: Int = BROWSE_ROWS_IN_FLIGHT,
    fetch: suspend (VideoCatalog) -> VideoBrowseShelf?,
): Flow<List<VideoBrowseShelf>> = channelFlow {
    val landed = arrayOfNulls<VideoBrowseShelf>(catalogs.size)
    val turn = Semaphore(parallel)
    coroutineScope {
        catalogs.forEachIndexed { index, catalog ->
            launch {
                val row = turn.withPermit { runCatching { fetch(catalog) }.getOrNull() } ?: return@launch
                if (row.items.isEmpty() && row.shows.isEmpty()) return@launch
                val rows = synchronized(landed) {
                    landed[index] = row
                    catalogs.indices.mapNotNull { landed[it] }
                }
                send(rows)
            }
        }
    }
}
