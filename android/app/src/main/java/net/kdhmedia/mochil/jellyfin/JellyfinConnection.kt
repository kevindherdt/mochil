package net.kdhmedia.mochil.jellyfin

import java.net.URI
import java.security.MessageDigest

/**
 * One Jellyfin server this app is signed in to.
 *
 * The access token lives here and nowhere else: it travels in the `Authorization` header of every request, never in a
 * URL, a log line or a diagnostic bundle (`docs/ANDROID_STANDALONE_SOURCES.md`).
 */
internal data class JellyfinConnection(
    val id: String,
    val name: String,
    val serverUrl: String,
    val userId: String,
    val deviceId: String,
    val accessToken: String,
    val lastVerifiedAt: Long = 0L,
)

/**
 * Jellyfin's own auth header. The token is appended only once a sign-in has produced one, so the same function builds
 * the header for the password call and for every request after it.
 */
internal fun jellyfinAuthorizationHeader(deviceId: String, clientVersion: String, token: String? = null): String =
    """MediaBrowser Client="Mochil", Device="Android", DeviceId="${deviceId.sanitizedHeaderValue()}", Version="${clientVersion.sanitizedHeaderValue()}"""" +
        if (token.isNullOrBlank()) "" else """, Token="${token.sanitizedHeaderValue()}""""

/**
 * A server address as the rest of the code stores it: scheme and host lowercased, no trailing slash, no credentials.
 * Joining this with `/Users/...` must never produce a double slash.
 */
internal fun normalizedJellyfinServerUrl(raw: String): String {
    val uri = runCatching { URI(raw.trim()) }.getOrNull()
        ?: throw IllegalArgumentException("Enter the Jellyfin server address, starting with http:// or https://.")
    require(uri.scheme.equals("http", true) || uri.scheme.equals("https", true)) {
        "Enter the Jellyfin server address, starting with http:// or https://."
    }
    require(!uri.host.isNullOrBlank() && uri.userInfo == null && uri.fragment == null) {
        "Use a Jellyfin address without credentials or a fragment."
    }
    val path = uri.path.orEmpty().trimEnd('/')
    return URI(uri.scheme.lowercase(), null, uri.host.lowercase(), uri.port, path, uri.query, null).toString()
}

/** Stable across sign-ins, so a library id that names this connection keeps resolving after a re-auth. */
internal fun jellyfinConnectionId(serverUrl: String, userId: String): String = MessageDigest.getInstance("SHA-256")
    .digest("$serverUrl\u0000$userId".encodeToByteArray()).take(12).joinToString("") { "%02x".format(it) }

private fun String.sanitizedHeaderValue(): String = replace("\"", "").replace("\r", "").replace("\n", "")
