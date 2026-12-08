package net.kdhmedia.mochil.jellyfin

/**
 * What can go wrong talking to Jellyfin, in the only three shapes the screens need to tell apart: the credentials were
 * refused, the server was not there, or the reply made no sense. Everything else is the caller's own bug.
 */
internal sealed class JellyfinError(message: String, cause: Throwable? = null) : Exception(message, cause) {
    /** The server answered and said no. The message is safe to show under the fields. */
    class Auth(message: String) : JellyfinError(message)

    /** Nothing answered: wrong address, server down, phone offline, TLS refused. */
    class Unreachable(cause: Throwable? = null) : JellyfinError("The Jellyfin server could not be reached at that address.", cause)

    /** Something answered, but not a Jellyfin sign-in reply the app understands. */
    class BadResponse : JellyfinError("That address did not answer like a Jellyfin server.")
}
