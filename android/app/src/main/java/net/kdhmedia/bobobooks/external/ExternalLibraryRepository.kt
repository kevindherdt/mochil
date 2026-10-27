package net.kdhmedia.bobobooks.external

import android.content.Context
import java.net.HttpURLConnection
import java.net.URI
import java.security.MessageDigest
import java.util.Base64
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import net.kdhmedia.bobobooks.auth.DeviceCredential
import net.kdhmedia.bobobooks.auth.EncryptedPayloadStore
import net.kdhmedia.bobobooks.network.requireAtMost
import org.json.JSONArray
import org.json.JSONObject

enum class ExternalExecutionLocation(val wireValue: String) { Device("device") }

data class ExternalLibraryTitle(
    val id: String,
    val providerId: String,
    val sourceId: String,
    val remoteTitleId: String,
    val name: String,
    val authors: List<String>,
    val artworkUrl: String?,
    val executionLocation: ExternalExecutionLocation,
    val pendingSync: Boolean = false,
    val localAcquisitionUrl: String? = null,
    val localMediaType: String = "",
)

class ExternalLibraryRepository(context: Context) {
    private val cache = ExternalLibraryCache(context)

    suspend fun list(credential: DeviceCredential?): List<ExternalLibraryTitle> = withContext(Dispatchers.IO) {
        val local = cache.local()
        if (credential == null) return@withContext local
        runCatching { requestList(credential) }.map { remote ->
            val account = cache.account(credential.deviceId)
            val localByID = (local + account).associateBy(ExternalLibraryTitle::id)
            val hydratedRemote = remote.map { value -> localByID[value.id]?.let { local -> mergeExternalTitle(value, local) } ?: value }
            val synchronized = hydratedRemote.toMutableList()
            val remoteIDs = hydratedRemote.mapTo(mutableSetOf(), ExternalLibraryTitle::id)
            account.filter { it.pendingSync && it.id !in remoteIDs }.forEach { pending ->
                runCatching { requestPut(credential, pending) }.onSuccess { synchronized += mergeExternalTitle(it, pending); remoteIDs += it.id }
                    .onFailure { synchronized += pending }
            }
            (synchronized + local).distinctBy(ExternalLibraryTitle::id).sortedBy { it.name.lowercase() }
        }.onSuccess { cache.replaceAccount(credential.deviceId, it) }.getOrElse {
            (cache.account(credential.deviceId) + local).distinctBy(ExternalLibraryTitle::id).sortedBy { it.name.lowercase() }
        }
    }

    suspend fun put(credential: DeviceCredential?, title: ExternalLibraryTitle): ExternalLibraryTitle = withContext(Dispatchers.IO) {
        val local = title.copy(id = externalTitleId(title.providerId, title.sourceId, title.remoteTitleId), pendingSync = credential != null)
        cache.putLocal(local.copy(pendingSync = false))
        if (credential == null) return@withContext local.copy(pendingSync = false)
        cache.putAccount(credential.deviceId, local)
        runCatching { requestPut(credential, local) }
            .map { remote -> remote.copy(artworkUrl = local.artworkUrl) }
            .getOrElse { return@withContext local }
            .also { cache.putAccount(credential.deviceId, it) }
    }

    suspend fun remove(credential: DeviceCredential?, id: String) = withContext(Dispatchers.IO) {
        if (credential != null) request(credential, "/api/android/v1/external-library/${encodePath(id)}", "DELETE", null)
        cache.removeLocal(id)
        credential?.let { cache.removeAccount(it.deviceId, id) }
    }

    suspend fun removeLocal(id: String) = withContext(Dispatchers.IO) { cache.removeLocal(id) }

    private fun requestList(credential: DeviceCredential): List<ExternalLibraryTitle> {
        val response = request(credential, "/api/android/v1/external-library", "GET", null)
        val values = (JSONObject(response).optJSONArray("items") ?: JSONArray()).requireAtMost(MAX_TITLES, "External library")
        return List(values.length()) { values.getJSONObject(it) }.mapNotNull(JSONObject::savedOpdsTitle)
    }

    private fun requestPut(credential: DeviceCredential, title: ExternalLibraryTitle): ExternalLibraryTitle {
        val body = JSONObject().apply {
            put("provider_id", title.providerId); put("source_id", title.sourceId); put("remote_title_id", title.remoteTitleId)
            put("name", title.name); put("authors", JSONArray(title.authors)); put("artwork_url", title.artworkUrl)
            put("execution_location", title.executionLocation.wireValue)
        }.toString()
        return JSONObject(request(credential, "/api/android/v1/external-library", "POST", body)).savedOpdsTitle()
            ?: error("The server returned an unsupported saved-publication type.")
    }

    private fun request(credential: DeviceCredential, path: String, method: String, body: String?): String {
        val origin = URI(credential.serverUrl)
        require(origin.scheme.equals("https", true) && !origin.host.isNullOrBlank()) { "The connected server address is invalid." }
        val target = origin.resolve(path)
        require(target.host.equals(origin.host, true) && effectivePort(target) == effectivePort(origin))
        val connection = target.toURL().openConnection() as HttpURLConnection
        connection.requestMethod = method; connection.connectTimeout = 15_000; connection.readTimeout = 30_000
        connection.instanceFollowRedirects = false
        connection.setRequestProperty("Authorization", "Bearer ${credential.token}")
        connection.setRequestProperty("Accept", "application/json")
        if (body != null) {
            connection.doOutput = true; connection.setRequestProperty("Content-Type", "application/json")
            connection.outputStream.use { it.write(body.encodeToByteArray()) }
        }
        try {
            val status = connection.responseCode
            if (status == 204) return ""
            val stream = if (status in 200..299) connection.inputStream else connection.errorStream
            val bytes = stream?.use { readExternalBounded(it, MAX_RESPONSE_BYTES) } ?: byteArrayOf()
            require(status in 200..299) { runCatching { JSONObject(bytes.decodeToString()).optString("error") }.getOrDefault("").ifBlank { "The server returned $status." } }
            return bytes.decodeToString()
        } finally { connection.disconnect() }
    }
}

private class ExternalLibraryCache(context: Context) {
    private val encrypted = EncryptedPayloadStore(context, "external_library_cache", "bobobooks_external_library_cache")
    @Synchronized fun local(): List<ExternalLibraryTitle> = state().local
    @Synchronized fun account(deviceId: String): List<ExternalLibraryTitle> = state().accountFor(deviceId)
    @Synchronized fun putLocal(title: ExternalLibraryTitle) = update { it.copy(local = replaceTitle(it.local, title)) }
    @Synchronized fun putAccount(deviceId: String, title: ExternalLibraryTitle) = update {
        it.forAccount(deviceId, replaceTitle(it.accountFor(deviceId), title))
    }
    @Synchronized fun removeLocal(id: String) = update { it.copy(local = it.local.filterNot { title -> title.id == id }) }
    @Synchronized fun removeAccount(deviceId: String, id: String) = update {
        it.forAccount(deviceId, it.accountFor(deviceId).filterNot { title -> title.id == id })
    }
    @Synchronized fun replaceAccount(deviceId: String, titles: List<ExternalLibraryTitle>) = update { it.forAccount(deviceId, titles) }

    private fun state(): ExternalLibraryCacheState = decodeExternalLibraryCache(encrypted.load()?.decodeToString())
    private fun update(change: (ExternalLibraryCacheState) -> ExternalLibraryCacheState) {
        val bytes = encodeExternalLibraryCache(change(state())).encodeToByteArray()
        require(bytes.size <= MAX_CACHE_BYTES)
        encrypted.save(bytes)
    }
}

internal data class ExternalLibraryCacheState(
    val local: List<ExternalLibraryTitle> = emptyList(),
    val owner: String = "",
    val account: List<ExternalLibraryTitle> = emptyList(),
) {
    fun accountFor(deviceId: String): List<ExternalLibraryTitle> = account.takeIf { owner == externalCacheOwner(deviceId) }.orEmpty()
    fun forAccount(deviceId: String, values: List<ExternalLibraryTitle>) = copy(owner = externalCacheOwner(deviceId), account = boundedTitles(values))
}

/** Legacy unowned rows migrate to device-local only and are never uploaded to a later account. */
internal fun decodeExternalLibraryCache(payload: String?): ExternalLibraryCacheState = runCatching {
    val text = payload?.takeIf(String::isNotBlank) ?: return@runCatching ExternalLibraryCacheState()
    if (text.trimStart().startsWith("[")) return@runCatching ExternalLibraryCacheState(local = decodeExternalTitles(JSONArray(text)))
    val value = JSONObject(text)
    if (value.optInt("version") != 2) return@runCatching ExternalLibraryCacheState()
    ExternalLibraryCacheState(
        local = decodeExternalTitles(value.optJSONArray("local") ?: JSONArray()),
        owner = value.optString("owner").take(64),
        account = decodeExternalTitles(value.optJSONArray("account") ?: JSONArray()),
    )
}.getOrDefault(ExternalLibraryCacheState())

internal fun encodeExternalLibraryCache(state: ExternalLibraryCacheState): String = JSONObject().apply {
    put("version", 2)
    put("local", encodeExternalTitles(state.local))
    put("owner", state.owner.take(64))
    put("account", encodeExternalTitles(state.account))
}.toString()

private fun decodeExternalTitles(values: JSONArray): List<ExternalLibraryTitle> =
    List(minOf(values.length(), MAX_TITLES)) { values.optJSONObject(it) }.mapNotNull { it?.savedOpdsTitle() }.sortedBy { it.name.lowercase() }

private fun encodeExternalTitles(titles: List<ExternalLibraryTitle>) = JSONArray().apply {
    boundedTitles(titles).forEach { title -> put(JSONObject().apply {
        put("id", title.id); put("provider_id", title.providerId); put("source_id", title.sourceId); put("remote_title_id", title.remoteTitleId)
        put("name", title.name); put("authors", JSONArray(title.authors)); put("artwork_url", title.artworkUrl)
        put("execution_location", title.executionLocation.wireValue); put("pending_sync", title.pendingSync)
        put("local_acquisition_url", title.localAcquisitionUrl); put("local_media_type", title.localMediaType)
    }) }
}

private fun boundedTitles(titles: List<ExternalLibraryTitle>) = titles.distinctBy(ExternalLibraryTitle::id).takeLast(MAX_TITLES).sortedBy { it.name.lowercase() }
private fun replaceTitle(titles: List<ExternalLibraryTitle>, title: ExternalLibraryTitle) = boundedTitles(titles.filterNot { it.id == title.id } + title)
internal fun externalCacheOwner(deviceId: String): String = MessageDigest.getInstance("SHA-256").digest(deviceId.encodeToByteArray()).take(16).joinToString("") { "%02x".format(it) }

internal fun JSONObject.savedOpdsTitle(): ExternalLibraryTitle? {
    if (optString("provider_id") != "opds" || optString("execution_location") != ExternalExecutionLocation.Device.wireValue) return null
    return ExternalLibraryTitle(
        id = optString("id"), providerId = "opds", sourceId = getString("source_id"), remoteTitleId = getString("remote_title_id"),
        name = getString("name"), authors = optJSONArray("authors")?.let { values -> List(minOf(values.length(), 32)) { values.optString(it).take(300) } }.orEmpty(),
        artworkUrl = optString("artwork_url").takeIf(String::isNotBlank), executionLocation = ExternalExecutionLocation.Device,
        pendingSync = optBoolean("pending_sync"), localAcquisitionUrl = optString("local_acquisition_url").takeIf(String::isNotBlank),
        localMediaType = optString("local_media_type").take(160),
    )
}

internal fun externalTitleId(providerId: String, sourceId: String, remoteTitleId: String): String = MessageDigest.getInstance("SHA-256")
    .digest("$providerId\u0000$sourceId\u0000$remoteTitleId".encodeToByteArray()).copyOf(18).let { Base64.getUrlEncoder().withoutPadding().encodeToString(it) }
internal fun mergeExternalTitle(remote: ExternalLibraryTitle, local: ExternalLibraryTitle): ExternalLibraryTitle = remote.copy(
    artworkUrl = remote.artworkUrl ?: local.artworkUrl,
    localAcquisitionUrl = local.localAcquisitionUrl,
    localMediaType = local.localMediaType,
)
private fun encodePath(value: String) = java.net.URLEncoder.encode(value, "UTF-8").replace("+", "%20")
private fun effectivePort(uri: URI) = if (uri.port >= 0) uri.port else 443
private fun readExternalBounded(input: java.io.InputStream, maximum: Int): ByteArray {
    val output = java.io.ByteArrayOutputStream(); val buffer = ByteArray(8192); var total = 0
    while (true) { val count = input.read(buffer); if (count < 0) return output.toByteArray(); total += count; require(total <= maximum); output.write(buffer, 0, count) }
}
private const val MAX_RESPONSE_BYTES = 4 * 1024 * 1024
private const val MAX_CACHE_BYTES = 8 * 1024 * 1024
private const val MAX_TITLES = 10_000
