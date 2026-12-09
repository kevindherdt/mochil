package net.kdhmedia.mochil.jellyfin

import java.io.IOException
import java.util.concurrent.TimeUnit
import net.kdhmedia.mochil.opds.readBounded
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody

internal data class JellyfinResponse(val code: Int, val body: String)

/**
 * The one place the app makes HTTP calls to a Jellyfin server. Tests substitute a fake and assert on the exact URL,
 * headers and body, which is how the token-only-in-a-header rule is enforced.
 *
 * Transport failures surface as [IOException]; mapping them to what the user sees is the caller's job.
 */
internal interface JellyfinTransport {
    fun post(url: String, headers: Map<String, String>, body: String): JellyfinResponse
    fun get(url: String, headers: Map<String, String>): JellyfinResponse
    fun delete(url: String, headers: Map<String, String>): JellyfinResponse
}

/**
 * OkHttp, with the limits a phone needs: a short connect timeout, no silent redirect to another host, and a bounded
 * body so a hostile server cannot stream the app out of memory.
 */
internal class OkHttpJellyfinTransport : JellyfinTransport {
    override fun post(url: String, headers: Map<String, String>, body: String): JellyfinResponse =
        execute(Request.Builder().url(url).post(body.toRequestBody(JSON)).apply { headers.forEach { (name, value) -> header(name, value) } }.build())

    override fun get(url: String, headers: Map<String, String>): JellyfinResponse =
        execute(Request.Builder().url(url).get().apply { headers.forEach { (name, value) -> header(name, value) } }.build())

    override fun delete(url: String, headers: Map<String, String>): JellyfinResponse =
        execute(Request.Builder().url(url).delete().apply { headers.forEach { (name, value) -> header(name, value) } }.build())

    private fun execute(request: Request): JellyfinResponse = HTTP.newCall(request).execute().use { response ->
        JellyfinResponse(response.code, readBounded(response.body.byteStream(), MAX_BODY_BYTES).toString(Charsets.UTF_8))
    }

    private companion object {
        const val MAX_BODY_BYTES = 2 * 1024 * 1024
        val JSON = "application/json; charset=utf-8".toMediaType()
        val HTTP = OkHttpClient.Builder()
            .followRedirects(false)
            .followSslRedirects(false)
            .connectTimeout(10, TimeUnit.SECONDS)
            .readTimeout(20, TimeUnit.SECONDS)
            .build()
    }
}
