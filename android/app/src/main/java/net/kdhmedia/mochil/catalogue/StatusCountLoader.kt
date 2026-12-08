package net.kdhmedia.mochil.catalogue

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.launch

/**
 * Loads the size of every status tab once per library and search, so a tab change keeps the chips it already has.
 * A probe that fails leaves its chip bare, and one that lands after the shelf moved on is dropped.
 */
internal class StatusCountLoader {
    private var key: Pair<String, String>? = null

    fun load(
        scope: CoroutineScope,
        libraryId: String,
        query: String,
        probe: suspend (BookStatusFilter) -> Int?,
        publish: (filter: BookStatusFilter?, count: Int?) -> Unit,
    ) {
        val mine = libraryId to query
        if (mine == key) return
        key = mine
        publish(null, null)
        BookStatusFilter.entries.forEach { filter ->
            scope.launch {
                val count = runCatching { probe(filter) }.getOrNull() ?: return@launch
                if (key == mine) publish(filter, count)
            }
        }
    }
}
