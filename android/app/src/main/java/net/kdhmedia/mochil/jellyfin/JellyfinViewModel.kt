package net.kdhmedia.mochil.jellyfin

import android.app.Application
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import java.io.IOException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.collect
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/** What the sign-in form is doing right now, so the button can spin and the error can sit under the fields. */
internal sealed interface JellyfinSignIn {
    data object Idle : JellyfinSignIn
    data object Working : JellyfinSignIn
    data class Failed(val message: String) : JellyfinSignIn

    /** Quick Connect is waiting for the code to be approved elsewhere. The code is already grouped for reading. */
    data class Pairing(val code: String, val reconnecting: Boolean = false) : JellyfinSignIn

    /** A server was added. The screen closes the form on this, then calls [JellyfinViewModel.consumeSignInResult]. */
    data class Done(val connectionId: String) : JellyfinSignIn
}

/**
 * The connections screen: sign a server in, list the ones already saved, forget one.
 *
 * Every failure the user can cause has a sentence of its own — a wrong password must not read like a dead server, and a
 * storage failure must not look like a rejected password.
 *
 * @JvmOverloads is load-bearing: JellyfinScreen builds this with viewModel(), whose factory reflects for a
 * (Application) constructor. Without it the screen threw "Cannot create an instance of JellyfinViewModel" on
 * 0.2.15 and the app died the moment Settings → Sources opened.
 */
internal class JellyfinViewModel @JvmOverloads constructor(
    application: Application,
    private val auth: JellyfinAuthClient = JellyfinAuthClient(),
    private val quickConnect: JellyfinQuickConnect = JellyfinQuickConnect(),
    private val store: JellyfinConnectionStore = JellyfinConnectionStore(application),
    private val libraries: JellyfinLibraryRegistry = JellyfinLibraryRegistry(application),
) : AndroidViewModel(application) {
    private val deviceId = jellyfinDeviceId(application)
    private var pairingJob: Job? = null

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
                    auth.authenticate(serverUrl.trim(), username.trim(), password, deviceId, jellyfinClientVersion())
                        .also { saved -> store.put(saved); libraries.refresh(saved) }
                }
            }
            outcome.onSuccess { _connections.value = store.list() }
            _signIn.value = outcome.fold(
                onSuccess = { JellyfinSignIn.Done(it.id) },
                onFailure = { JellyfinSignIn.Failed(signInMessage(it)) },
            )
        }
    }

    /**
     * Pair this device with a code instead of a password: the screen shows the code, the user approves it in a Jellyfin
     * session they are already signed in to, and this device receives its own token. Every poll is cancellable, and
     * cancelling is the only thing that stops a dead server from being retried forever.
     */
    fun startQuickConnect(serverUrl: String) {
        if (_signIn.value == JellyfinSignIn.Working || _signIn.value is JellyfinSignIn.Pairing) return
        if (serverUrl.isBlank()) {
            _signIn.value = JellyfinSignIn.Failed("Enter the server address first.")
            return
        }
        pairingJob?.cancel()
        pairingJob = viewModelScope.launch {
            JellyfinQuickConnectPoller(
                connect = quickConnect,
                deviceId = deviceId,
                clientVersion = jellyfinClientVersion(),
            ).start(serverUrl.trim()).collect { state ->
                when (state) {
                    is QuickConnectState.Waiting ->
                        _signIn.value = JellyfinSignIn.Pairing(
                            formatQuickConnectCode(state.code),
                            reconnecting = state.reconnecting,
                        )
                    is QuickConnectState.Authorized -> {
                        val saved = runCatching {
                            withContext(Dispatchers.IO) {
                                store.put(state.connection).also { libraries.refresh(it) }
                            }
                        }
                        saved.onSuccess {
                            _connections.value = store.list()
                            _signIn.value = JellyfinSignIn.Done(state.connection.id)
                        }
                        saved.onFailure {
                            _signIn.value = JellyfinSignIn.Failed("The server was approved but could not be saved.")
                        }
                    }
                    is QuickConnectState.Failed -> _signIn.value = JellyfinSignIn.Failed(state.message)
                }
            }
        }
    }

    /** Closing the pairing dialog stops the polling; nothing keeps asking the server in the background. */
    fun cancelQuickConnect() {
        pairingJob?.cancel()
        pairingJob = null
        if (_signIn.value is JellyfinSignIn.Pairing) _signIn.value = JellyfinSignIn.Idle
    }

    /** Back to idle once the screen has closed the form, so returning to it later does not reopen it. */
    fun consumeSignInResult() {
        if (_signIn.value is JellyfinSignIn.Done) _signIn.value = JellyfinSignIn.Idle
    }

    /** Libraries on this server the app has no screen for, so the row can say so once. */
    fun droppedLibraries(connectionId: String): Int = runCatching { libraries.dropped(connectionId) }.getOrDefault(0)

    fun remove(connectionId: String) {
        runCatching { store.remove(connectionId) }
        // Signing out takes that server's libraries off the rail; the other servers' rows stay.
        runCatching { libraries.forget(connectionId) }
        _connections.value = store.list()
    }

    private fun signInMessage(error: Throwable): String = when (error) {
        is JellyfinError -> error.message.orEmpty()
        is IllegalArgumentException, is IllegalStateException -> error.message.orEmpty()
        is IOException -> jellyfinUnreachableMessage(error)
        else -> "The server could not be added."
    }.ifBlank { "The server could not be added." }
}
