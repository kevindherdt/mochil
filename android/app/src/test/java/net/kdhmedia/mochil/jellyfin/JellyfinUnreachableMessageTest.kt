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
        assertTrue(message, message.contains("does not resolve on this network"))
    }

    /** The host the app tried belongs in the sentence: otherwise a mangled address reads like a name that is gone. */
    @Test
    fun `the failing host is named, so the report can be checked against what was typed`() {
        val message = jellyfinUnreachableMessage(
            UnknownHostException("unable to resolve host"),
            "https://aiostreams.example/jellyfin",
        )
        assertEquals(
            "The name aiostreams.example does not resolve on this network. " +
                "Check the spelling, or whether this phone can look names up right now.",
            message,
        )
    }

    /** A server typed without a scheme never reaches the network layer, so a bad URL must not throw in the message. */
    @Test
    fun `an unparseable server url still produces a sentence`() {
        val message = jellyfinUnreachableMessage(UnknownHostException("name"), "not a url")
        assertTrue(message, message.contains("does not resolve"))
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
        val error = JellyfinError.Unreachable(ConnectException("refused"), "https://jellyfin.example")
        assertEquals(
            jellyfinUnreachableMessage(ConnectException("refused"), "https://jellyfin.example"),
            error.message,
        )
        assertTrue(error.cause is ConnectException)
    }
}
