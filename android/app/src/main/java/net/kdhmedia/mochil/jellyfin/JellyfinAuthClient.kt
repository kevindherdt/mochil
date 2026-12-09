package net.kdhmedia.mochil.jellyfin

import java.io.IOException
import java.net.URI
import org.json.JSONObject

/**
 * Password sign-in against a Jellyfin server.
 *
 * The password is sent once, in the request body, and never stored: what comes back is a token bound to this device
 * id, which is what the connection keeps.
 */
internal class JellyfinAuthClient(private val transport: JellyfinTransport = OkHttpJellyfinTransport()) {
    fun authenticate(serverUrl: String, username: String, password: String, deviceId: String, clientVersion: String): JellyfinConnection {
        val base = normalizedJellyfinServerUrl(serverUrl)
        val body = JSONObject().put("Username", username).put("Pw", password).toString()
        val response = try {
            transport.post(
                "$base/Users/AuthenticateByName",
                mapOf(
                    "X-Emby-Authorization" to jellyfinAuthorizationHeader(deviceId, clientVersion),
                    "Content-Type" to JSON_CONTENT_TYPE,
                ),
                body,
            )
        } catch (io: IOException) {
            throw JellyfinError.Unreachable(io, base)
        }
        if (response.code == 401 || response.code == 403) throw JellyfinError.Auth(jellyfinAuthMessage(response.body))
        if (response.code !in 200..299) throw JellyfinError.BadResponse()

        val json = runCatching { JSONObject(response.body) }.getOrNull() ?: throw JellyfinError.BadResponse()
        val token = json.optString("AccessToken")
        val userId = json.optJSONObject("User")?.optString("Id").orEmpty()
        if (token.isBlank() || userId.isBlank()) throw JellyfinError.BadResponse()

        return JellyfinConnection(
            id = jellyfinConnectionId(base, userId),
            name = URI(base).host,
            serverUrl = base,
            userId = userId,
            deviceId = deviceId,
            accessToken = token,
            lastVerifiedAt = System.currentTimeMillis(),
        )
    }

    private companion object {
        const val JSON_CONTENT_TYPE = "application/json; charset=utf-8"
    }
}

/**
 * Jellyfin sends a plain sentence on a bad password, sometimes wrapped in `{"error": …}`. Anything unrecognised becomes
 * the app's own wording rather than raw server text.
 */
internal fun jellyfinAuthMessage(body: String): String {
    val server = runCatching { JSONObject(body).optString("error") }.getOrNull().orEmpty().ifBlank { body }.trim()
    return server.takeIf { it.isNotEmpty() && it.length <= 200 && !it.startsWith("<") && !it.startsWith("{") }
        ?: "Jellyfin rejected that username or password."
}
