package net.kdhmedia.mochil.jellyfin

import java.io.IOException
import java.net.URI
import java.net.URLEncoder
import org.json.JSONObject

/** The code a person reads off the screen and the secret that proves the pairing. */
internal data class QuickConnectRequest(val code: String, val secret: String)

/** How often the dialog asks the server whether the code has been approved. */
internal const val QUICK_CONNECT_POLL_MILLIS = 5_000L

/**
 * Quick Connect: Mochil asks the server for a code, a session that is already signed in approves it, and Mochil
 * receives its own token. No password ever exists on this device, which is what makes it the only workable way in on a
 * TV remote.
 *
 * `secret` is the single value Jellyfin's API insists on in a query string. It is short-lived, useless without an
 * approving session, and must never reach a log line or an error message — the tests assert both.
 */
internal class JellyfinQuickConnect(private val transport: JellyfinTransport = OkHttpJellyfinTransport()) {

    fun initiate(serverUrl: String, deviceId: String, clientVersion: String): QuickConnectRequest {
        val base = normalizedJellyfinServerUrl(serverUrl)
        val response = call(base) { transport.get("$base/QuickConnect/Initiate", authHeader(deviceId, clientVersion)) }
        if (response.code == 401 || response.code == 403) throw JellyfinError.QuickConnectDisabled()
        val json = json(response)
        val code = json.optString("Code")
        val secret = json.optString("Secret")
        if (code.isBlank() || secret.isBlank()) throw JellyfinError.BadResponse()
        return QuickConnectRequest(code, secret)
    }

    /** True once the code has been approved in the other session. */
    fun poll(serverUrl: String, secret: String, deviceId: String, clientVersion: String): Boolean {
        val base = normalizedJellyfinServerUrl(serverUrl)
        val response = call(base) {
            transport.get(
                "$base/QuickConnect/Connect?secret=${URLEncoder.encode(secret, "UTF-8")}",
                authHeader(deviceId, clientVersion),
            )
        }
        if (response.code == 401 || response.code == 403) throw JellyfinError.QuickConnectDisabled()
        return json(response).optBoolean("Authenticated", false)
    }

    /** Exchanges an approved secret for this device's own access token. */
    fun authorize(serverUrl: String, secret: String, deviceId: String, clientVersion: String): JellyfinConnection {
        val base = normalizedJellyfinServerUrl(serverUrl)
        val payload = JSONObject().put("Secret", secret).toString()
        // No Token in the header: the approved secret is the credential for this one call, so there is nothing to leak.
        val response = call(base) {
            transport.post(
                "$base/Users/AuthenticateWithQuickConnect",
                mapOf(
                    "X-Emby-Authorization" to jellyfinAuthorizationHeader(deviceId, clientVersion),
                    "Content-Type" to JSON_CONTENT_TYPE,
                ),
                payload,
            )
        }
        if (response.code == 401 || response.code == 403) {
            throw JellyfinError.Auth("Jellyfin did not accept that pairing.")
        }
        val json = json(response)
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

    private fun authHeader(deviceId: String, clientVersion: String) =
        mapOf("X-Emby-Authorization" to jellyfinAuthorizationHeader(deviceId, clientVersion))

    private fun call(serverUrl: String, block: () -> JellyfinResponse): JellyfinResponse =
        try {
            block()
        } catch (io: IOException) {
            throw JellyfinError.Unreachable(io, serverUrl)
        }

    private fun json(response: JellyfinResponse): JSONObject {
        if (response.code !in 200..299) throw JellyfinError.BadResponse()
        return runCatching { JSONObject(response.body) }.getOrNull() ?: throw JellyfinError.BadResponse()
    }

    private companion object {
        const val JSON_CONTENT_TYPE = "application/json; charset=utf-8"
    }
}

/**
 * `627384` → `627 384`. Grouped in threes because the code is read off a phone and typed on a remote, and a screen full
 * of digits with no grouping is where typos come from.
 */
internal fun formatQuickConnectCode(raw: String): String = normaliseQuickConnectCode(raw).chunked(3).joinToString(" ")

/** What a person actually types: spaces, dashes and case are noise, everything that is not a letter or digit is noise. */
internal fun normaliseQuickConnectCode(input: String): String = input.filter { it.isLetterOrDigit() }.uppercase()
