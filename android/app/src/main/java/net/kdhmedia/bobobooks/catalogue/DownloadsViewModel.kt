package net.kdhmedia.bobobooks.catalogue

import android.app.Application
import androidx.lifecycle.AndroidViewModel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

data class DownloadsState(
    val items: List<DownloadedPublication> = emptyList(),
    val error: String? = null,
)

class DownloadsViewModel(application: Application) : AndroidViewModel(application) {
    private val store = PublicationDownloadStore(application)
    private val opener = PublicationOpener(application)
    private val mutableState = MutableStateFlow(DownloadsState())
    val state: StateFlow<DownloadsState> = mutableState.asStateFlow()

    init { refresh() }

    fun refresh() {
        mutableState.value = DownloadsState(items = store.list())
    }

    fun open(item: DownloadedPublication) {
        runCatching { getApplication<Application>().startActivity(opener.prepare(item)) }
            .onFailure { mutableState.value = mutableState.value.copy(error = "No compatible reading app could open this ${item.format.uppercase()} file.") }
    }

    fun remove(item: DownloadedPublication) {
        if (store.remove(item)) refresh()
        else mutableState.value = mutableState.value.copy(error = "Could not remove this offline publication.")
    }
}
