package net.kdhmedia.mochil.jellyfin

import java.io.IOException
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner

/**
 * Quick Connect is the path a TV has to take: no keyboard worth the name, and accounts that may not have a password at
 * all. These tests pin the wire contract and, more importantly, that the secret goes exactly where Jellyfin's API
 * demands it and nowhere else.
 */
@RunWith(RobolectricTestRunner::class)
class JellyfinQuickConnectTest {

    private val deviceId = "device-1"
    private val version = "1.27.0"
    private val server = "https://jelly.example"

    @Test
    fun `initiate asks the server for a code with the usual auth header`() {
        val transport = RecordingTransport().then {
            JellyfinResponse(200, """{"Code":"627384","Secret":"s3cr3t","Authenticated":false}""")
        }

        val request = JellyfinQuickConnect(transport).initiate(server, deviceId, version)

        assertEquals("627384", request.code)
        assertEquals("s3cr3t", request.secret)
        val call = transport.calls.single()
        assertEquals("https://jelly.example/QuickConnect/Initiate", call.first)
        val header = call.second.getValue("X-Emby-Authorization")
        assertTrue(header.startsWith("""MediaBrowser Client="Mochil", Device="Android""""))
        assertFalse("no token exists yet", header.contains("Token="))
    }

    @Test
    fun `initiate reports a server with quick connect switched off`() {
        val transport = RecordingTransport().then { JellyfinResponse(401, "") }

        val error = capture { JellyfinQuickConnect(transport).initiate(server, deviceId, version) }

        assertTrue(error is JellyfinError.QuickConnectDisabled)
        assertEquals("Quick Connect is off on this server.", error.message)
    }

    @Test
    fun `poll puts the secret in the query and reads the approval flag`() {
        val transport = RecordingTransport()
            .then { JellyfinResponse(200, """{"Authenticated":false}""") }
            .then { JellyfinResponse(200, """{"Authenticated":true}""") }

        val connect = JellyfinQuickConnect(transport)

        assertFalse(connect.poll(server, "s3cr3t", deviceId, version))
        assertTrue(connect.poll(server, "s3cr3t", deviceId, version))
        assertEquals(
            "its the documented exception: Jellyfin requires the secret as a query parameter",
            "https://jelly.example/QuickConnect/Connect?secret=s3cr3t",
            transport.calls.first().first,
        )
    }

    @Test
    fun `poll reports quick connect being switched off mid pairing`() {
        val transport = RecordingTransport().then { JellyfinResponse(401, "") }

        val error = capture { JellyfinQuickConnect(transport).poll(server, "s3cr3t", deviceId, version) }

        assertTrue(error is JellyfinError.QuickConnectDisabled)
    }

    @Test
    fun `authorize exchanges the secret for this device's own token`() {
        val transport = RecordingTransport().then {
            JellyfinResponse(200, """{"AccessToken":"token-1","User":{"Id":"user-1"}}""")
        }

        val connection = JellyfinQuickConnect(transport).authorize(server, "s3cr3t", deviceId, version)

        assertEquals("token-1", connection.accessToken)
        assertEquals("user-1", connection.userId)
        assertEquals("https://jelly.example", connection.serverUrl)
        assertEquals("jelly.example", connection.name)
        assertEquals(deviceId, connection.deviceId)

        val call = transport.calls.single()
        assertEquals("https://jelly.example/Users/AuthenticateWithQuickConnect", call.first)
        assertEquals("s3cr3t", JSONObject(call.third).getString("Secret"))
        assertFalse("the token does not exist until this call returns", call.second.getValue("X-Emby-Authorization").contains("Token="))
    }

    @Test
    fun `a rejected pairing says so without repeating the secret`() {
        val transport = RecordingTransport().then { JellyfinResponse(401, "") }

        val error = capture { JellyfinQuickConnect(transport).authorize(server, "s3cr3t", deviceId, version) }

        assertTrue(error is JellyfinError.Auth)
        assertFalse("the secret must never surface in a message", error.message.orEmpty().contains("s3cr3t"))
    }

    @Test
    fun `a dead server is unreachable, not a rejected code`() {
        val transport = RecordingTransport().then { throw IOException("connection refused") }

        val error = capture { JellyfinQuickConnect(transport).initiate(server, deviceId, version) }

        assertTrue(error is JellyfinError.Unreachable)
        assertEquals(jellyfinUnreachableMessage(IOException("connection refused"), server), error.message)
    }

    @Test
    fun `an answer without a code is not a quick connect server`() {
        val transport = RecordingTransport().then { JellyfinResponse(200, """{"Secret":"s3cr3t"}""") }

        val error = capture { JellyfinQuickConnect(transport).initiate(server, deviceId, version) }

        assertTrue(error is JellyfinError.BadResponse)
    }

    @Test
    fun `a code is grouped in threes for reading aloud`() {
        assertEquals("627 384", formatQuickConnectCode("627384"))
        assertEquals("627 384 9", formatQuickConnectCode("6273849"))
        assertEquals("627 384", formatQuickConnectCode(" 627-384 "))
        assertEquals("62", formatQuickConnectCode("62"))
        assertEquals("", formatQuickConnectCode("   "))
    }

    @Test
    fun `what a person types is normalised before it is compared`() {
        assertEquals("ABC123", normaliseQuickConnectCode(" abc-123 "))
        assertEquals("627384", normaliseQuickConnectCode("627 384"))
        assertEquals("", normaliseQuickConnectCode("—"))
    }

    @Test
    fun `an empty body never becomes a token`() {
        val transport = RecordingTransport().then { JellyfinResponse(200, """{"AccessToken":"","User":{"Id":"user-1"}}""") }

        val error = capture { JellyfinQuickConnect(transport).authorize(server, "s3cr3t", deviceId, version) }

        assertTrue(error is JellyfinError.BadResponse)
        assertNull(error.message?.takeIf { it.contains("s3cr3t") })
    }

    private fun capture(block: () -> Unit): JellyfinError {
        try {
            block()
        } catch (error: JellyfinError) {
            return error
        }
        fail("expected a JellyfinError")
        throw IllegalStateException("unreachable")
    }
}

/** Records every request and answers from a script, so a test can prove what went on the wire. */
private class RecordingTransport : JellyfinTransport {
    val calls = mutableListOf<Triple<String, Map<String, String>, String?>>()
    private val script = mutableListOf<() -> JellyfinResponse>()

    fun then(answer: () -> JellyfinResponse): RecordingTransport = apply { script += answer }

    override fun post(url: String, headers: Map<String, String>, body: String): JellyfinResponse {
        calls += Triple(url, headers, body)
        return next()
    }

    override fun get(url: String, headers: Map<String, String>): JellyfinResponse {
        calls += Triple(url, headers, null)
        return next()
    }

    override fun delete(url: String, headers: Map<String, String>): JellyfinResponse {
        calls += Triple(url, headers, null)
        return next()
    }

    private fun next(): JellyfinResponse {
        if (script.isEmpty()) error("unexpected request #${calls.size} to ${calls.last().first}")
        return script.removeAt(0).invoke()
    }
}
