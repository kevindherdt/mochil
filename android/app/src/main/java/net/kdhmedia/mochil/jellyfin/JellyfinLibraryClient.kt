package net.kdhmedia.mochil.jellyfin

import java.io.IOException
import org.json.JSONObject

/** The user's view list — Jellyfin's word for the libraries the rail shows. */
internal class JellyfinLibraryClient(private val transport: JellyfinTransport = OkHttpJellyfinTransport()) {

    fun views(connection: JellyfinConnection): List<JellyfinView> {
        val response = try {
            transport.get(
                "${normalizedJellyfinServerUrl(connection.serverUrl)}/Users/${connection.userId}/Views",
                mapOf(
                    "X-Emby-Authorization" to jellyfinAuthorizationHeader(
                        connection.deviceId,
                        // The stored connection was made by this build; the version only affects server logs.
                        clientVersion = "Mochil",
                        token = connection.accessToken,
                    ),
                ),
            )
        } catch (io: IOException) {
            throw JellyfinError.Unreachable(io, connection.serverUrl)
        }

        if (response.code == 401 || response.code == 403) throw JellyfinError.Auth("Jellyfin refused that server's key.")
        if (response.code !in 200..299) throw JellyfinError.BadResponse()

        val json = runCatching { JSONObject(response.body) }.getOrNull() ?: throw JellyfinError.BadResponse()
        val items = json.optJSONArray("Items") ?: throw JellyfinError.BadResponse()
        return List(items.length()) { index ->
            val item = items.optJSONObject(index) ?: return@List JellyfinView(id = "", name = "", collectionType = null)
            JellyfinView(
                id = item.optString("Id"),
                name = item.optString("Name"),
                collectionType = item.optString("CollectionType").takeIf { it.isNotBlank() && it != "null" },
                itemCount = item.optInt("RecursiveItemCount", item.optInt("ChildCount", 0)),
            )
        }
    }
}
