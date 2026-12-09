package net.kdhmedia.mochil.jellyfin

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.withContext

/** What the Quick Connect dialog shows while it waits. */
internal sealed interface QuickConnectState {
    /** The code to type into the other Jellyfin session. */
    data class Waiting(val code: String) : QuickConnectState

    /** Approved, and the token is already in hand. */
    data class Authorized(val connection: JellyfinConnection) : QuickConnectState

    /** Stopped for good; nothing retries behind the user's back. */
    data class Failed(val message: String) : QuickConnectState
}

/**
 * Drives one Quick Connect pairing: ask for a code, then ask the server every [QUICK_CONNECT_POLL_MILLIS] whether it has
 * been approved, and stop the moment it has, the server stops answering, or the collector is cancelled.
 *
 * The pause is injectable so a test can step the loop instead of sleeping, and a dead server ends the flow rather than
 * polling it forever.
 */
internal class JellyfinQuickConnectPoller(
    private val connect: JellyfinQuickConnect,
    private val deviceId: String,
    private val clientVersion: String,
    private val pause: suspend (Long) -> Unit = { delay(it) },
) {
    fun start(serverUrl: String): Flow<QuickConnectState> = flow {
        val request = try {
            withContext(Dispatchers.IO) { connect.initiate(serverUrl, deviceId, clientVersion) }
        } catch (error: JellyfinError) {
            emit(QuickConnectState.Failed(message(error)))
            return@flow
        }

        emit(QuickConnectState.Waiting(request.code))

        while (true) {
            pause(QUICK_CONNECT_POLL_MILLIS)
            val approved = try {
                withContext(Dispatchers.IO) { connect.poll(serverUrl, request.secret, deviceId, clientVersion) }
            } catch (error: JellyfinError) {
                emit(QuickConnectState.Failed(message(error)))
                return@flow
            }
            if (!approved) continue

            val connection = try {
                withContext(Dispatchers.IO) { connect.authorize(serverUrl, request.secret, deviceId, clientVersion) }
            } catch (error: JellyfinError) {
                emit(QuickConnectState.Failed(message(error)))
                return@flow
            }
            emit(QuickConnectState.Authorized(connection))
            return@flow
        }
    }

    private fun message(error: JellyfinError): String = error.message ?: "Quick Connect stopped working."
}
