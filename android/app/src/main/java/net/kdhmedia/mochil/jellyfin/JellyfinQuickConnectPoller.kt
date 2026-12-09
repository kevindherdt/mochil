package net.kdhmedia.mochil.jellyfin

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.withContext

/** What the Quick Connect dialog shows while it waits. */
internal sealed interface QuickConnectState {
    /**
     * The code to type into the other Jellyfin session. [reconnecting] is set when the last poll could not reach the
     * server — the code is still good, so the dialog keeps showing it instead of ending the pairing.
     */
    data class Waiting(val code: String, val reconnecting: Boolean = false) : QuickConnectState

    /** Approved, and the token is already in hand. */
    data class Authorized(val connection: JellyfinConnection) : QuickConnectState

    /** Stopped for good; nothing retries behind the user's back. */
    data class Failed(val message: String) : QuickConnectState
}

/**
 * Drives one Quick Connect pairing: ask for a code, then ask the server every [QUICK_CONNECT_POLL_MILLIS] whether it has
 * been approved, and stop the moment it has, the server stays out of reach, or the collector is cancelled.
 *
 * The pause is injectable so a test can step the loop instead of sleeping, and a dead server ends the flow rather than
 * polling it forever.
 *
 * A poll that fails is not the pairing failing: approving the code happens in *another* session, so this one is in the
 * background while a person reads the code off the screen, and a phone that suspends a backgrounded app, drops Wi-Fi or
 * loses its resolver for a moment answers nothing at all. Ending there would ask the user to approve a second code for
 * a network blip that had nothing to do with their approval — and a phone whose resolver is blocked for this app would
 * otherwise report a name it cannot look up instead of finishing a pairing it had already been given. The code stays
 * valid for minutes, so an unreachable server is tolerated for [QUICK_CONNECT_MAX_UNREACHABLE_POLLS] polls in a row and
 * the dialog says it is still trying.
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
        } catch (error: IllegalArgumentException) {
            // An address without a scheme never reaches the network; say so instead of throwing out of the flow.
            emit(QuickConnectState.Failed(message(error)))
            return@flow
        }

        emit(QuickConnectState.Waiting(request.code))

        var unreachable = 0
        var reconnecting = false
        while (true) {
            pause(QUICK_CONNECT_POLL_MILLIS)
            val approved = try {
                withContext(Dispatchers.IO) { connect.poll(serverUrl, request.secret, deviceId, clientVersion) }
            } catch (error: JellyfinError) {
                val retryable = error is JellyfinError.Unreachable && ++unreachable <= QUICK_CONNECT_MAX_UNREACHABLE_POLLS
                if (!retryable) {
                    emit(QuickConnectState.Failed(message(error)))
                    return@flow
                }
                if (!reconnecting) {
                    reconnecting = true
                    emit(QuickConnectState.Waiting(request.code, reconnecting = true))
                }
                continue
            }
            unreachable = 0
            if (reconnecting) {
                reconnecting = false
                emit(QuickConnectState.Waiting(request.code))
            }
            if (!approved) continue

            // The secret is consumed by the exchange, so a failure here cannot be retried: it ends the pairing.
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

    private fun message(error: Throwable): String = error.message?.takeIf { it.isNotBlank() } ?: "Quick Connect stopped working."
}

/**
 * Two minutes at [QUICK_CONNECT_POLL_MILLIS]: long enough to approve a code on another screen or for a resolver to come
 * back, short enough that a server which is really gone does not hold the dialog open.
 */
internal const val QUICK_CONNECT_MAX_UNREACHABLE_POLLS = 24
