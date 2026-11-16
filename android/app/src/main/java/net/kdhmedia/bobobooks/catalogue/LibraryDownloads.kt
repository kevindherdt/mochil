package net.kdhmedia.bobobooks.catalogue

import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

/**
 * The download queue as the library sees it: add a book, remove one that has not started, clear what
 * finished. The sequencing itself lives in [DownloadQueueRunner]; this is only the wiring between
 * that runner and the view model's state and reader.
 */
internal class LibraryDownloads(private val vm: LibraryViewModel) {
    val runner = DownloadQueueRunner(
        scope = vm.viewModelScope,
        fetch = { book, onProgress -> fetch(book, onProgress) },
        onChanged = { queue -> vm.update { copy(downloadQueue = queue) } },
    )

    fun queueBook(book: BookSummary) {
        if (vm.credential == null) return vm.update { copy(openError = "This device is no longer connected.") }
        if (!runner.enqueue(book)) vm.update { copy(openError = "${book.title} is already in the queue.") }
    }

    fun removeQueued(book: BookSummary) = runner.remove(book)

    fun clearFinished() = runner.clearFinished()

    /**
     * The opener downloads and records the file; the Intent it returns is for "read now", which a
     * queued book does not need yet. Reusing it keeps one download path rather than two.
     */
    private suspend fun fetch(book: BookSummary, onProgress: (Long, Long) -> Unit): Result<Unit> {
        val saved = vm.credential ?: return Result.failure(IllegalStateException("This device is no longer connected."))
        return runCatching {
            withContext(Dispatchers.IO) {
                vm.opener.prepare(saved, book, nextBookInState(vm.mutableState.value, book), forceDownload = true, onProgress = onProgress)
            }
        }.onSuccess { vm.refreshDownloadedBooks() }.map { }
    }
}
