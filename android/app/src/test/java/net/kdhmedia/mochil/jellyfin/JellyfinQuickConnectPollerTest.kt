package net.kdhmedia.mochil.jellyfin

import java.io.IOException
import java.net.UnknownHostException
import kotlinx.coroutines.flow.take
import kotlinx.coroutines.flow.toList
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner

/**
 * The poller is a loop against a server the user is not watching, so what matters is that it stops: on approval, on a
 * dead server, and when the dialog closes.
 */
@RunWith(RobolectricTestRunner::class)
class JellyfinQuickConnectPollerTest {

    private val server = "https://jelly.example"

    @Test
    fun `waits, then completes with the token once approved`() = runBlocking {
        val transport = approvedOnSecondPoll()
        var pauses = 0
        val poller = poller(transport) { pauses++ }

        val states = poller.start(server).toList()

        assertEquals(2, states.size)
        assertEquals("627 384", formatQuickConnectCode((states[0] as QuickConnectState.Waiting).code))
        val authorized = states[1] as QuickConnectState.Authorized
        assertEquals("token-1", authorized.connection.accessToken)
        assertEquals("user-1", authorized.connection.userId)
        assertEquals("one pause per poll", 2, pauses)
    }

    @Test
    fun `a poll that cannot reach the server keeps the code instead of ending the pairing`() = runBlocking {
        val transport = RecordingPollerTransport()
            .then { JellyfinResponse(200, """{"Code":"627384","Secret":"s3cr3t"}""") }
            .then { throw UnknownHostException("Unable to resolve host \"jelly.example\"") }
            .then { JellyfinResponse(200, """{"Authenticated":true}""") }
            .then { JellyfinResponse(200, """{"AccessToken":"token-1","User":{"Id":"user-1"}}""") }
        var pauses = 0
        val poller = poller(transport) { pauses++ }

        val states = poller.start(server).toList()

        assertEquals(4, states.size)
        assertEquals("the code never changes", "627384", (states[0] as QuickConnectState.Waiting).code)
        val reconnecting = states[1] as QuickConnectState.Waiting
        assertEquals("627384", reconnecting.code)
        assertTrue("the dialog says it is still trying", reconnecting.reconnecting)
        assertEquals("and says so only once", false, (states[2] as QuickConnectState.Waiting).reconnecting)
        assertEquals("token-1", (states[3] as QuickConnectState.Authorized).connection.accessToken)
        assertEquals("one pause per poll, including the failed one", 2, pauses)
    }

    @Test
    fun `a server that stays down ends the wait after the retry allowance`() = runBlocking {
        val transport = RecordingPollerTransport()
            .then { JellyfinResponse(200, """{"Code":"627384","Secret":"s3cr3t"}""") }
        repeat(QUICK_CONNECT_MAX_UNREACHABLE_POLLS + 1) {
            transport.then { throw IOException("connection refused") }
        }
        var polls = 0
        val poller = poller(transport) { polls++ }

        val states = poller.start(server).toList()

        assertTrue(states[0] is QuickConnectState.Waiting)
        val failed = states.last() as QuickConnectState.Failed
        assertEquals(jellyfinUnreachableMessage(IOException("connection refused"), server), failed.message)
        assertEquals("every tolerated poll went out, then one more", QUICK_CONNECT_MAX_UNREACHABLE_POLLS + 1, polls)
    }

    @Test
    fun `an address without a scheme is a message, not a crash`() = runBlocking {
        val transport = RecordingPollerTransport()

        val states = poller(transport) { }.start("jelly.example").toList()

        assertEquals(1, states.size)
        assertTrue((states[0] as QuickConnectState.Failed).message.contains("http:// or https://"))
        assertEquals("nothing was sent", 0, transport.calls.size)
    }

    @Test
    fun `a server with quick connect switched off never shows a code`() = runBlocking {
        val transport = RecordingPollerTransport().then { JellyfinResponse(401, "") }
        var pauses = 0
        val poller = poller(transport) { pauses++ }

        val states = poller.start(server).toList()

        assertEquals(1, states.size)
        assertEquals("Quick Connect is off on this server.", (states[0] as QuickConnectState.Failed).message)
        assertEquals("nothing to wait for", 0, pauses)
    }

    @Test
    fun `closing the dialog stops the polling`() = runBlocking {
        val transport = RecordingPollerTransport()
            .then { JellyfinResponse(200, """{"Code":"627384","Secret":"s3cr3t"}""") }
            .then { JellyfinResponse(200, """{"Authenticated":false}""") }
        val poller = poller(transport) { }

        val first = poller.start(server).take(1).toList()

        assertEquals(1, first.size)
        assertEquals("only the code request went out", 1, transport.calls.size)
    }

    @Test
    fun `an approval that cannot be exchanged fails rather than hanging`() = runBlocking {
        val transport = RecordingPollerTransport()
            .then { JellyfinResponse(200, """{"Code":"627384","Secret":"s3cr3t"}""") }
            .then { JellyfinResponse(200, """{"Authenticated":true}""") }
            .then { JellyfinResponse(200, """{"AccessToken":"","User":{"Id":"user-1"}}""") }

        val states = poller(transport) { }.start(server).toList()

        assertEquals(2, states.size)
        assertTrue(states[1] is QuickConnectState.Failed)
    }

    private fun poller(transport: JellyfinTransport, onPause: () -> Unit) = JellyfinQuickConnectPoller(
        connect = JellyfinQuickConnect(transport),
        deviceId = "device-1",
        clientVersion = "1.27.0",
        pause = { onPause() },
    )

    private fun approvedOnSecondPoll() = RecordingPollerTransport()
        .then { JellyfinResponse(200, """{"Code":"627384","Secret":"s3cr3t"}""") }
        .then { JellyfinResponse(200, """{"Authenticated":false}""") }
        .then { JellyfinResponse(200, """{"Authenticated":true}""") }
        .then { JellyfinResponse(200, """{"AccessToken":"token-1","User":{"Id":"user-1"}}""") }
}

private class RecordingPollerTransport : JellyfinTransport {
    val calls = mutableListOf<String>()
    private val script = mutableListOf<() -> JellyfinResponse>()

    fun then(answer: () -> JellyfinResponse): RecordingPollerTransport = apply { script += answer }

    override fun post(url: String, headers: Map<String, String>, body: String): JellyfinResponse {
        calls += url
        return next()
    }

    override fun get(url: String, headers: Map<String, String>): JellyfinResponse {
        calls += url
        return next()
    }

    override fun delete(url: String, headers: Map<String, String>): JellyfinResponse {
        calls += url
        return next()
    }

    private fun next(): JellyfinResponse {
        if (script.isEmpty()) error("unexpected request to ${calls.last()}")
        return script.removeAt(0).invoke()
    }
}
