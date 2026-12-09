package net.kdhmedia.mochil.jellyfin

import java.io.IOException
import java.net.ConnectException
import java.net.SocketTimeoutException
import java.net.UnknownHostException
import javax.net.ssl.SSLHandshakeException
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * The sentence a phone shows when a server cannot be reached. Reported from the phone as "the Jellyfin server could
 * not be reached" for every kind of failure, which says nothing about which end to fix, so each cause now gets its own
 * wording and this holds them apart.
 */
class JellyfinUnreachableMessageTest {
    @Test
    fun `a name that does not resolve says so`() {
        val message = jellyfinUnreachableMessage(UnknownHostException("aiostreams.example"))
        assertTrue(message, message.contains("does not exist on this network"))
    }

    @Test
    fun `a refused certificate says certificate, not silence`() {
        val message = jellyfinUnreachableMessage(SSLHandshakeException("bad chain"))
        assertTrue(message, message.contains("certificate"))
    }

    @Test
    fun `nothing listening says nothing is listening`() {
        val message = jellyfinUnreachableMessage(ConnectException("connection refused"))
        assertTrue(message, message.contains("Nothing is listening"))
    }

    @Test
    fun `a silent network reads as a timeout`() {
        val message = jellyfinUnreachableMessage(SocketTimeoutException("timeout"))
        assertTrue(message, message.contains("did not answer in time"))
    }

    /** OkHttp wraps the useful exception, so the walk has to look at the causes, not just the top one. */
    @Test
    fun `a wrapped certificate failure is still read as a certificate failure`() {
        val wrapped = IOException("connect failed", SSLHandshakeException("bad chain"))
        assertEquals(jellyfinUnreachableMessage(SSLHandshakeException("bad chain")), jellyfinUnreachableMessage(wrapped))
    }

    @Test
    fun `no cause at all keeps the plain sentence`() {
        assertEquals("The Jellyfin server could not be reached at that address.", jellyfinUnreachableMessage(null))
    }

    /** The whole point: the five failures must not read alike, or the report from a phone is useless again. */
    @Test
    fun `each failure reads differently`() {
        val messages = listOf(
            null,
            UnknownHostException("name"),
            SSLHandshakeException("tls"),
            ConnectException("refused"),
            SocketTimeoutException("timeout"),
        ).map(::jellyfinUnreachableMessage)
        assertEquals(messages.size, messages.toSet().size)
    }

    @Test
    fun `the unreachable error carries the cause and its sentence`() {
        val error = JellyfinError.Unreachable(ConnectException("refused"))
        assertEquals(jellyfinUnreachableMessage(ConnectException("refused")), error.message)
        assertTrue(error.cause is ConnectException)
    }
}
