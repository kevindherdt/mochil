package net.kdhmedia.bobobooks.hermes

import android.app.Application
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import java.util.UUID
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import net.kdhmedia.bobobooks.auth.DeviceCredential
import net.kdhmedia.bobobooks.auth.DeviceCredentialStore

data class HermesChatState(
    val loading: Boolean = true,
    val available: Boolean = true,
    val name: String = "Hermes",
    val memoryOn: Boolean = false,
    val chats: List<HermesChat> = emptyList(),
    val currentId: String = newHermesChatId(),
    val messages: List<HermesMessage> = emptyList(),
    val steps: List<HermesStep> = emptyList(),
    val busy: Boolean = false,
    val error: String? = null,
    val notice: String? = null,
    val memories: List<HermesMemory>? = null,
    val memoriesError: String? = null,
)

internal fun newHermesChatId(): String = "c" + UUID.randomUUID().toString().replace("-", "").take(24)

class HermesChatViewModel(application: Application) : AndroidViewModel(application) {
    private val credentials = DeviceCredentialStore(application)
    private val client = HermesClient()
    private val mutable = MutableStateFlow(HermesChatState())
    val state: StateFlow<HermesChatState> = mutable.asStateFlow()
    private var sending: Job? = null

    private fun credential(): DeviceCredential? = credentials.load()

    fun load() {
        viewModelScope.launch {
            val credential = credential() ?: return@launch mutable.update { it.copy(loading = false, available = false) }
            runCatching { client.status(credential) }
                .onSuccess { status ->
                    if (status == null) mutable.update { it.copy(loading = false, available = false) }
                    else {
                        mutable.update { it.copy(loading = false, name = status.name, memoryOn = status.memory,
                            error = if (!status.configured) "Not set up on the server yet" else if (!status.reachable) "${status.name} is not reachable right now" else null) }
                        refreshChats()
                    }
                }
                .onFailure { error -> mutable.update { it.copy(loading = false, error = error.message ?: "Could not reach the server") } }
        }
    }

    fun refreshChats() {
        viewModelScope.launch {
            val credential = credential() ?: return@launch
            runCatching { client.chats(credential) }.onSuccess { chats -> mutable.update { it.copy(chats = chats) } }
        }
    }

    fun newChat() {
        if (mutable.value.busy) return
        mutable.update { it.copy(currentId = newHermesChatId(), messages = emptyList(), steps = emptyList(), error = null) }
    }

    fun openChat(id: String) {
        if (mutable.value.busy) return
        viewModelScope.launch {
            val credential = credential() ?: return@launch
            mutable.update { it.copy(currentId = id, messages = emptyList(), steps = emptyList(), error = null) }
            runCatching { client.messages(credential, id) }
                .onSuccess { messages -> mutable.update { if (it.currentId == id) it.copy(messages = messages) else it } }
                .onFailure { error -> mutable.update { it.copy(error = error.message) } }
        }
    }

    fun send(text: String, spoken: Boolean = false, interrupted: Boolean = false) {
        val message = text.trim()
        if (message.isEmpty() || mutable.value.busy) return
        val id = mutable.value.currentId
        mutable.update { it.copy(messages = it.messages + HermesMessage("user", message) + HermesMessage("assistant", ""), steps = emptyList(), busy = true, error = null) }
        sending = viewModelScope.launch {
            val credential = credential()
            var failure: String? = null
            try {
                if (credential == null) throw HermesException("This device is not signed in")
                client.chat(credential, id, message, spoken, interrupted) { update ->
                    mutable.update { current ->
                        if (current.currentId != id) return@update current
                        var next = current
                        update.text?.let { piece ->
                            val last = next.messages.last()
                            next = next.copy(messages = next.messages.dropLast(1) + last.copy(text = last.text + piece))
                        }
                        update.steps?.let { next = next.copy(steps = it) }
                        update.error?.let { failure = it }
                        next
                    }
                }
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (error: Exception) {
                failure = error.message ?: "${mutable.value.name} did not answer"
            } finally {
                mutable.update { current ->
                    if (current.currentId != id) return@update current.copy(busy = false)
                    val empty = current.messages.lastOrNull()?.let { it.role == "assistant" && it.text.isEmpty() } == true
                    current.copy(busy = false, steps = emptyList(), error = failure,
                        messages = if (empty) current.messages.dropLast(1) else current.messages)
                }
                refreshChats()
            }
        }
    }

    fun stop() { sending?.cancel() }

    fun rename(id: String, title: String) {
        viewModelScope.launch {
            val credential = credential() ?: return@launch
            runCatching { client.rename(credential, id, title.trim()) }.onSuccess { refreshChats() }
        }
    }

    fun delete(id: String) {
        viewModelScope.launch {
            val credential = credential() ?: return@launch
            runCatching { client.delete(credential, id) }.onSuccess {
                if (mutable.value.currentId == id) newChat()
                refreshChats()
            }
        }
    }

    fun remember(text: String) {
        viewModelScope.launch {
            val credential = credential() ?: return@launch
            runCatching { client.remember(credential, text.trim()) }
                .onSuccess { mutable.update { it.copy(notice = "Sent to memory") } }
                .onFailure { error -> mutable.update { it.copy(notice = error.message ?: "Could not save it") } }
        }
    }

    fun loadMemories() {
        viewModelScope.launch {
            val credential = credential() ?: return@launch
            mutable.update { it.copy(memories = null, memoriesError = null) }
            runCatching { client.memories(credential) }
                .onSuccess { list -> mutable.update { it.copy(memories = list.orEmpty()) } }
                .onFailure { error -> mutable.update { it.copy(memoriesError = error.message ?: "Could not load her memories") } }
        }
    }

    fun clearNotice() { mutable.update { it.copy(notice = null) } }
}
