package net.kdhmedia.mochil.jellyfin

import android.content.Context
import net.kdhmedia.mochil.auth.EncryptedPayloadStore
import org.json.JSONArray
import org.json.JSONObject

/**
 * The bytes the connections are kept in. Only [EncryptedJellyfinPayloads] touches the keystore; the store itself is
 * pure, so its rules are testable without Android.
 */
internal interface JellyfinPayloadStore {
    fun save(plaintext: ByteArray): Boolean
    fun load(): ByteArray?
    fun loadStrict(): ByteArray?
    fun clear()
}

/**
 * The saved Jellyfin servers, in encrypted storage under their own key — the Mochil device credential and the Jellyfin
 * tokens are separate secrets and a sign-out from one must not touch the other.
 */
internal class EncryptedJellyfinPayloads(context: Context) : JellyfinPayloadStore {
    private val store = EncryptedPayloadStore(context, PREFERENCES, KEY_ALIAS, MAX_PLAINTEXT_BYTES)
    override fun save(plaintext: ByteArray): Boolean = store.save(plaintext)
    override fun load(): ByteArray? = store.load()
    override fun loadStrict(): ByteArray? = store.loadStrict()
    override fun clear() { store.clear() }

    private companion object {
        const val PREFERENCES = "jellyfin-connections"
        const val KEY_ALIAS = "mochil.jellyfin.connections"
        const val MAX_PLAINTEXT_BYTES = 256 * 1024
    }
}

/**
 * Read/modify/write over the whole list: there are never many servers, and a partial write would leave the rail and the
 * sign-in screens disagreeing about what exists.
 *
 * Reads are lenient — unreadable bytes mean "no servers configured" and the next sign-in replaces them. Writes are
 * strict, so a payload the app could not read is never silently discarded along with every server in it.
 */
internal class JellyfinConnectionStore(private val payloads: JellyfinPayloadStore) {
    constructor(context: Context) : this(EncryptedJellyfinPayloads(context))

    fun list(): List<JellyfinConnection> = decode(payloads.load())

    fun put(connection: JellyfinConnection): JellyfinConnection {
        val next = decodeStrict(payloads.loadStrict()).filterNot { it.id == connection.id } + connection
        require(next.size <= MAX_CONNECTIONS) { "Only $MAX_CONNECTIONS Jellyfin servers can be added." }
        check(payloads.save(encode(next))) { "The Jellyfin connection could not be saved on this device." }
        return connection
    }

    fun remove(id: String) {
        val next = decodeStrict(payloads.loadStrict()).filterNot { it.id == id }
        if (next.isEmpty()) payloads.clear() else check(payloads.save(encode(next))) {
            "The Jellyfin connection could not be removed on this device."
        }
    }

    fun token(connectionId: String): String? = list().firstOrNull { it.id == connectionId }?.accessToken

    private fun decode(bytes: ByteArray?): List<JellyfinConnection> {
        val text = bytes?.toString(Charsets.UTF_8) ?: return emptyList()
        val array = runCatching { JSONArray(text) }.getOrNull() ?: return emptyList()
        return (0 until array.length()).mapNotNull { index -> runCatching { array.getJSONObject(index).toConnection() }.getOrNull() }
    }

    private fun decodeStrict(bytes: ByteArray?): List<JellyfinConnection> {
        val text = bytes?.toString(Charsets.UTF_8) ?: return emptyList()
        val array = runCatching { JSONArray(text) }.getOrElse {
            throw IllegalStateException("The saved Jellyfin connections could not be read.", it)
        }
        return (0 until array.length()).mapNotNull { index -> runCatching { array.getJSONObject(index).toConnection() }.getOrNull() }
    }

    private fun encode(connections: List<JellyfinConnection>): ByteArray = JSONArray().apply {
        connections.forEach { connection ->
            put(
                JSONObject()
                    .put("id", connection.id)
                    .put("name", connection.name)
                    .put("url", connection.serverUrl)
                    .put("user", connection.userId)
                    .put("device", connection.deviceId)
                    .put("token", connection.accessToken)
                    .put("verified", connection.lastVerifiedAt),
            )
        }
    }.toString().encodeToByteArray()

    private fun JSONObject.toConnection(): JellyfinConnection? {
        val id = optString("id")
        val token = optString("token")
        val url = optString("url")
        val user = optString("user")
        if (id.isBlank() || token.isBlank() || url.isBlank() || user.isBlank()) return null
        return JellyfinConnection(
            id = id,
            name = optString("name").ifBlank { url },
            serverUrl = url,
            userId = user,
            deviceId = optString("device"),
            accessToken = token,
            lastVerifiedAt = optLong("verified"),
        )
    }

    internal companion object { const val MAX_CONNECTIONS = 20 }
}
