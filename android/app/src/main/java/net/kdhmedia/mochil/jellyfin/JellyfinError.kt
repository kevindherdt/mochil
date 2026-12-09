package net.kdhmedia.mochil.jellyfin

import java.io.IOException
import java.net.ConnectException
import java.net.SocketTimeoutException
import java.net.UnknownHostException
import javax.net.ssl.SSLHandshakeException

/**
 * What can go wrong talking to Jellyfin, in the only three shapes the screens need to tell apart: the credentials were
 * refused, the server was not there, or the reply made no sense. Everything else is the caller's own bug.
 */
internal sealed class JellyfinError(message: String, cause: Throwable? = null) : Exception(message, cause) {
    /** The server answered, but said no to this pairing. */
    class Auth(message: String) : JellyfinError(message)

    /** The server has Quick Connect switched off, so the code path is not available at all. */
    class QuickConnectDisabled : JellyfinError("Quick Connect is off on this server.")

    /**
     * Nothing answered: wrong address, server down, phone offline, TLS refused. The sentence names which, because
     * "could not be reached" is the same text for a misspelt name and for a port the network will not route, and the
     * two have different fixes.
     */
    class Unreachable(cause: Throwable? = null) : JellyfinError(jellyfinUnreachableMessage(cause), cause)

    /** Something answered, but not a Jellyfin sign-in reply the app understands. */
    class BadResponse : JellyfinError("That address did not answer like a Jellyfin server.")
}

/**
 * The sentence a failed connection deserves. A phone fails here in five ways, and only one of them means the server
 * is wrong: the name does not resolve, nothing listens on the port, the certificate is refused, the network silently
 * drops the packets, or the app never got that far. OkHttp nests the interesting part, so the whole cause chain counts.
 */
internal fun jellyfinUnreachableMessage(cause: Throwable?): String {
    val chain = generateSequence(cause) { it.cause }.take(6).toList()
    fun isA(type: Class<out Throwable>) = chain.any { type.isInstance(it) }
    return when {
        isA(UnknownHostException::class.java) ->
            "That address does not exist on this network. Check the spelling, or whether the phone is on a network that knows the name."
        isA(SSLHandshakeException::class.java) ->
            "The address answered but its certificate was refused. Use the https:// address the server was set up with."
        isA(ConnectException::class.java) ->
            "Nothing is listening at that address. Check the port, and that the server is running."
        isA(SocketTimeoutException::class.java) ->
            "The server did not answer in time. The address looks right but this network cannot reach it."
        isA(IOException::class.java) ->
            "The connection to that address was refused before the server could answer."
        else -> "The Jellyfin server could not be reached at that address."
    }
}
