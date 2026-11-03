package net.kdhmedia.bobobooks.hermes

import java.io.BufferedReader
import java.io.IOException
import java.io.InputStreamReader
import java.net.HttpURLConnection
import java.net.URI
import java.net.URLEncoder
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.withContext
import net.kdhmedia.bobobooks.auth.DeviceCredential
import net.kdhmedia.bobobooks.network.MAX_ERROR_RESPONSE_BYTES
import net.kdhmedia.bobobooks.network.readBoundedResponseText
import org.json.JSONObject

/** The server refused or failed a chat request; the message is safe to show. */
class HermesException(message: String, val status: Int = 0) : IOException(message)

/**
 * Talks to the chat under /api/android/v1/hermes/. Only an administrator's paired device is allowed in; for anyone else
 * [status] returns null and the app simply does not offer the chat. The Hermes key never reaches the phone.
 */
class HermesClient {
    /** Null when the chat is not available to this device (module off, or not an administrator). */
    suspend fun status(credential: DeviceCredential): HermesStatus? = withContext(Dispatchers.IO) {
        val connection = open(credential, "GET", "status")
        try {
            when (connection.responseCode) {
                403, 404 -> null
                in 200..299 -> parseHermesStatus(JSONObject(connection.inputStream.use { it.readBoundedResponseText() }))
                else -> throw failure(connection)
            }
        } finally { connection.disconnect() }
    }

    suspend fun chats(credential: DeviceCredential): List<HermesChat> = withContext(Dispatchers.IO) {
        parseHermesChats(getJson(credential, "chats"))
    }

    suspend fun messages(credential: DeviceCredential, chatId: String): List<HermesMessage> = withContext(Dispatchers.IO) {
        parseHermesMessages(getJson(credential, "chats/${segment(chatId)}"))
    }

    suspend fun rename(credential: DeviceCredential, chatId: String, title: String) = withContext(Dispatchers.IO) {
        send(credential, "PATCH", "chats/${segment(chatId)}", JSONObject().put("title", title))
    }

    suspend fun delete(credential: DeviceCredential, chatId: String) = withContext(Dispatchers.IO) {
        send(credential, "DELETE", "chats/${segment(chatId)}", null)
    }

    /** What she remembers, or null when memory is not set up on the server. */
    suspend fun memories(credential: DeviceCredential): List<HermesMemory>? = withContext(Dispatchers.IO) {
        val root = getJson(credential, "memories")
        if (!root.optBoolean("enabled")) null else parseHermesMemories(root)
    }

    suspend fun remember(credential: DeviceCredential, text: String) = withContext(Dispatchers.IO) {
        send(credential, "POST", "remember", JSONObject().put("text", text))
    }

    /**
     * Sends one message and calls [onUpdate] for each piece of the answer as it arrives. Returns when the answer is
     * complete. Cancelling the coroutine closes the connection; the server still lets Hermes finish and save the reply.
     */
    suspend fun chat(
        credential: DeviceCredential,
        chatId: String,
        message: String,
        spoken: Boolean,
        interrupted: Boolean,
        onUpdate: (HermesStreamUpdate) -> Unit,
    ) = withContext(Dispatchers.IO) {
        val body = JSONObject().put("session", chatId).put("message", message).put("spoken", spoken).put("interrupted", interrupted)
        val connection = open(credential, "POST", "chat", readTimeoutMillis = 90_000, accept = "text/event-stream")
        try {
            connection.doOutput = true
            connection.outputStream.use { it.write(body.toString().encodeToByteArray()) }
            if (connection.responseCode !in 200..299) throw failure(connection)
            val reader = HermesStreamReader()
            BufferedReader(InputStreamReader(connection.inputStream, Charsets.UTF_8)).use { lines ->
                while (true) {
                    currentCoroutineContext().ensureActive()
                    val line = lines.readLine() ?: break
                    reader.feed(line)?.let(onUpdate)
                }
            }
        } finally { connection.disconnect() }
    }

    private fun getJson(credential: DeviceCredential, path: String): JSONObject {
        val connection = open(credential, "GET", path)
        return try {
            if (connection.responseCode !in 200..299) throw failure(connection)
            JSONObject(connection.inputStream.use { it.readBoundedResponseText() })
        } finally { connection.disconnect() }
    }

    private fun send(credential: DeviceCredential, method: String, path: String, body: JSONObject?) {
        val connection = open(credential, method, path)
        try {
            if (body != null) {
                connection.doOutput = true
                connection.outputStream.use { it.write(body.toString().encodeToByteArray()) }
            }
            if (connection.responseCode !in 200..299) throw failure(connection)
        } finally { connection.disconnect() }
    }

    private fun open(
        credential: DeviceCredential,
        method: String,
        path: String,
        readTimeoutMillis: Int = 20_000,
        accept: String = "application/json",
    ): HttpURLConnection = (URI(credential.serverUrl.trimEnd('/') + "/api/android/v1/hermes/" + path).toURL().openConnection() as HttpURLConnection).apply {
        requestMethod = method
        connectTimeout = 10_000
        readTimeout = readTimeoutMillis
        instanceFollowRedirects = false
        setRequestProperty("Authorization", "Bearer ${credential.token}")
        setRequestProperty("Accept", accept)
        if (method != "GET" && method != "DELETE") setRequestProperty("Content-Type", "application/json")
    }

    private fun failure(connection: HttpURLConnection): HermesException {
        val status = connection.responseCode
        val detail = runCatching {
            JSONObject(connection.errorStream?.use { it.readBoundedResponseText(MAX_ERROR_RESPONSE_BYTES) }.orEmpty()).optString("error")
        }.getOrDefault("")
        return HermesException(detail.ifBlank { "The server answered $status" }, status)
    }

    private fun segment(value: String) = URLEncoder.encode(value, "UTF-8").replace("+", "%20")
}
