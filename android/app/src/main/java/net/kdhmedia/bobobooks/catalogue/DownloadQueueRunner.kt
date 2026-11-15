package net.kdhmedia.bobobooks.catalogue

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch

/**
 * Runs the download queue: one book at a time, in the order the reader added them.
 *
 * It owns the sequencing and the queue state; the caller supplies how to fetch a book and what to do
 * when the list changes. Keeping it out of the view model makes the part that can actually go wrong
 * — a failed book stalling everything behind it — testable without a server or a Compose host.
 */
class DownloadQueueRunner(
    private val scope: CoroutineScope,
    private val fetch: suspend (BookSummary, (done: Long, total: Long) -> Unit) -> Result<Unit>,
    private val onChanged: (List<DownloadQueueItem>) -> Unit,
) {
    private val items = MutableStateFlow<List<DownloadQueueItem>>(emptyList())
    val queue: StateFlow<List<DownloadQueueItem>> = items.asStateFlow()
    private var running = false

    /** Adds a book and starts it if nothing else is downloading. False when it is already queued. */
    fun enqueue(book: BookSummary): Boolean {
        if (isQueued(items.value, book)) return false
        update { it + DownloadQueueItem(book) }
        pump()
        return true
    }

    fun remove(book: BookSummary) {
        val key = "${book.libraryId}:${book.id}"
        update { list -> list.filterNot { it.key == key && it.state == DownloadQueueState.Waiting } }
    }

    fun clearFinished() = update { withoutFinishedDownloads(it) }

    /** Fetches the first waiting book and calls itself when that finishes, success or failure. */
    private fun pump() {
        if (running) return
        val next = nextWaitingDownload(items.value) ?: return
        running = true
        update { list ->
            withDownloadUpdate(list, next.key) {
                it.copy(state = DownloadQueueState.Downloading, done = 0, total = 0, error = null)
            }
        }
        scope.launch {
            var reported = 0L
            fetch(next.book) { done, total ->
                // A few updates a second are plenty for a progress line.
                val now = System.currentTimeMillis()
                if (now - reported >= 250) {
                    reported = now
                    update { list -> withDownloadUpdate(list, next.key) { it.copy(done = done, total = total) } }
                }
            }
                .onSuccess {
                    update { list -> withDownloadUpdate(list, next.key) { item -> item.copy(state = DownloadQueueState.Done, done = item.total) } }
                }
                .onFailure { failure ->
                    // One refused book must not take the rest of the queue with it.
                    val reason = failure.message ?: "Could not download this book."
                    update { list -> withDownloadUpdate(list, next.key) { item -> item.copy(state = DownloadQueueState.Failed, error = reason) } }
                }
            running = false
            pump()
        }
    }

    private fun update(transform: (List<DownloadQueueItem>) -> List<DownloadQueueItem>) {
        items.value = transform(items.value)
        onChanged(items.value)
    }
}
