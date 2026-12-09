package net.kdhmedia.mochil.jellyfin

import java.io.IOException
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner

/**
 * Signing in to a Jellyfin server: what goes on the wire, and what the app is told when it goes wrong.
 */
@RunWith(RobolectricTestRunner::class)
class JellyfinAuthClientTest {
    private class Call(val url: String, val headers: Map<String, String>, val body: String)

    private class FakeTransport(private val answer: () -> JellyfinResponse) : JellyfinTransport {
        val calls = mutableListOf<Call>()
        override fun post(url: String, headers: Map<String, String>, body: String): JellyfinResponse {
            calls += Call(url, headers, body)
            return answer()
        }
        override fun get(url: String, headers: Map<String, String>): JellyfinResponse {
            calls += Call(url, headers, "")
            return answer()
        }
        override fun delete(url: String, headers: Map<String, String>): JellyfinResponse {
            calls += Call(url, headers, "")
            return answer()
        }
    }

    private fun signedIn() = FakeTransport {
        JellyfinResponse(200, """{"AccessToken":"token-1","User":{"Id":"user-1","Name":"kevin"}}""")
    }

    private fun authenticate(transport: JellyfinTransport, password: String = "secret", serverUrl: String = "https://host.example") =
        JellyfinAuthClient(transport).authenticate(serverUrl, "kevin", password, "device-1", "1.28.0")

    @Test
    fun `a successful sign in returns the token and user id`() {
        val transport = signedIn()
        val connection = authenticate(transport)

        assertEquals("token-1", connection.accessToken)
        assertEquals("user-1", connection.userId)
        assertEquals("https://host.example", connection.serverUrl)
        assertEquals("device-1", connection.deviceId)
        assertEquals("host.example", connection.name)
        assertTrue(connection.id.isNotBlank())
    }

    @Test
    fun `the request carries the jellyfin authorization header and a json body`() {
        val transport = signedIn()
        authenticate(transport)
        val call = transport.calls.single()

        assertEquals("https://host.example/Users/AuthenticateByName", call.url)
        val header = call.headers.entries.single { it.key.equals("X-Emby-Authorization", ignoreCase = true) }.value
        assertTrue(header, header.startsWith("""MediaBrowser Client="Mochil""""))
        assertTrue(header, header.contains("""DeviceId="device-1""""))
        assertTrue(header, header.contains("""Version="1.28.0""""))
        assertTrue(header, !header.contains("Token="))

        val body = JSONObject(call.body)
        assertEquals("kevin", body.getString("Username"))
        assertEquals("secret", body.getString("Pw"))
    }

    @Test
    fun `a password with quotes and backslashes survives the json body`() {
        val transport = signedIn()
        authenticate(transport, password = """p"a\ss""")

        assertEquals("""p"a\ss""", JSONObject(transport.calls.single().body).getString("Pw"))
    }

    @Test
    fun `a trailing slash on the address does not double the path`() {
        val transport = signedIn()
        authenticate(transport, serverUrl = "https://host.example/jellyfin/")

        assertEquals("https://host.example/jellyfin/Users/AuthenticateByName", transport.calls.single().url)
    }

    @Test
    fun `a rejected password is an auth error carrying the server's message`() {
        val transport = FakeTransport { JellyfinResponse(401, """{"error":"Invalid username or password"}""") }
        try {
            authenticate(transport)
            fail("expected an auth failure")
        } catch (error: JellyfinError.Auth) {
            assertTrue(error.message.orEmpty().isNotBlank())
        }
    }

    @Test
    fun `a dead server is unreachable, not a bad password`() {
        val transport = FakeTransport { throw IOException("connection refused") }
        try {
            authenticate(transport)
            fail("expected an unreachable failure")
        } catch (_: JellyfinError.Unreachable) {
        }
    }

    @Test
    fun `a two hundred without a token is a bad response`() {
        val transport = FakeTransport { JellyfinResponse(200, "{}") }
        try {
            authenticate(transport)
            fail("expected a bad response")
        } catch (_: JellyfinError.BadResponse) {
        }
    }

    @Test
    fun `the authorization header omits the token until there is one`() {
        assertEquals(
            """MediaBrowser Client="Mochil", Device="Android", DeviceId="d1", Version="1.2.3"""",
            jellyfinAuthorizationHeader("d1", "1.2.3"),
        )
        assertEquals(
            """MediaBrowser Client="Mochil", Device="Android", DeviceId="d1", Version="1.2.3", Token="tok"""",
            jellyfinAuthorizationHeader("d1", "1.2.3", "tok"),
        )
    }
}
