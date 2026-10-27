package net.kdhmedia.bobobooks.external

import android.app.Application
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import net.kdhmedia.bobobooks.auth.DeviceCredentialStore

data class ExternalLibraryState(
    val items: List<ExternalLibraryTitle> = emptyList(),
    val loading: Boolean = true,
    val removingIds: Set<String> = emptySet(),
    val message: String? = null,
)

class ExternalLibraryViewModel(application: Application) : AndroidViewModel(application) {
    private val repository = ExternalLibraryRepository(application)
    private val credential = DeviceCredentialStore(application).load()
    private val mutableState = MutableStateFlow(ExternalLibraryState())
    val state = mutableState.asStateFlow()

    init { refresh() }

    fun refresh() {
        if (mutableState.value.loading && mutableState.value.items.isNotEmpty()) return
        mutableState.value = mutableState.value.copy(loading = true, message = null)
        viewModelScope.launch {
            runCatching { repository.list(credential) }
                .onSuccess { mutableState.value = mutableState.value.copy(items = it, loading = false) }
                .onFailure { mutableState.value = mutableState.value.copy(loading = false, message = "Could not refresh the saved library. Device copies remain available.") }
        }
    }

    fun remove(title: ExternalLibraryTitle) {
        if (title.id in mutableState.value.removingIds) return
        mutableState.value = mutableState.value.copy(removingIds = mutableState.value.removingIds + title.id, message = null)
        viewModelScope.launch {
			runCatching { repository.remove(credential, title.id) }
                .onSuccess { mutableState.value = mutableState.value.copy(items = mutableState.value.items.filterNot { it.id == title.id }, removingIds = mutableState.value.removingIds - title.id) }
                .onFailure { mutableState.value = mutableState.value.copy(removingIds = mutableState.value.removingIds - title.id, message = "Could not remove ${title.name}. Check the connection and try again.") }
        }
    }
}
