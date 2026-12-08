package net.kdhmedia.mochil.jellyfin

import android.app.Application
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import java.io.IOException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/** What the sign-in form is doing right now, so the button can spin and the error can sit under the fields. */
internal sealed interface JellyfinSignIn {
    data object Idle : JellyfinSignIn
    data object Working : JellyfinSignIn
    data class Failed(val message: String) : JellyfinSignIn

    /** A server was added. The screen closes the form on this, then calls [JellyfinViewModel.consumeSignInResult]. */
    data class Done(val connectionId: String) : JellyfinSignIn
}

/**
 * The connections screen: sign a server in, list the ones already saved, forget one.
 *
 * Every failure the user can cause has a sentence of its own — a wrong password must not read like a dead server, and a
 * storage failure must not look like a rejected password.
 */
internal class JellyfinViewModel(
    application: Application,
    private val auth: JellyfinAuthClient = JellyfinAuthClient(),
    private val store: JellyfinConnectionStore = JellyfinConnectionStore(application),
) : AndroidViewModel(application) {
    private val deviceId = jellyfinDeviceId(application)

    private val _connections = MutableStateFlow(store.list())
    val connections: StateFlow<List<JellyfinConnection>> = _connections.asStateFlow()

    private val _signIn = MutableStateFlow<JellyfinSignIn>(JellyfinSignIn.Idle)
    val signIn: StateFlow<JellyfinSignIn> = _signIn.asStateFlow()

    fun signIn(serverUrl: String, username: String, password: String) {
        if (_signIn.value == JellyfinSignIn.Working) return
        if (serverUrl.isBlank() || username.isBlank() || password.isEmpty()) {
            _signIn.value = JellyfinSignIn.Failed("Enter the server address, your username and your password.")
            return
        }
        _signIn.value = JellyfinSignIn.Working
        viewModelScope.launch {
            val outcome = runCatching {
                withContext(Dispatchers.IO) {
                    auth.authenticate(serverUrl.trim(), username.trim(), password, deviceId, jellyfinClientVersion()).also { store.put(it) }
                }
            }
            outcome.onSuccess { _connections.value = store.list() }
            _signIn.value = outcome.fold(
                onSuccess = { JellyfinSignIn.Done(it.id) },
                onFailure = { JellyfinSignIn.Failed(signInMessage(it)) },
            )
        }
    }

    /** Back to idle once the screen has closed the form, so returning to it later does not reopen it. */
    fun consumeSignInResult() {
        if (_signIn.value is JellyfinSignIn.Done) _signIn.value = JellyfinSignIn.Idle
    }

    fun remove(connectionId: String) {
        runCatching { store.remove(connectionId) }
        _connections.value = store.list()
    }

    private fun signInMessage(error: Throwable): String = when (error) {
        is JellyfinError -> error.message.orEmpty()
        is IllegalArgumentException, is IllegalStateException -> error.message.orEmpty()
        is IOException -> "The Jellyfin server could not be reached at that address."
        else -> "The server could not be added."
    }.ifBlank { "The server could not be added." }
}
