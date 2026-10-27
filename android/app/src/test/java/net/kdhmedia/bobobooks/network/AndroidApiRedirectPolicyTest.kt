package net.kdhmedia.bobobooks.network

import com.sun.net.httpserver.HttpServer
import java.net.InetSocketAddress
import java.net.URI
import net.kdhmedia.bobobooks.auth.DeviceCredential
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidApiRedirectPolicyTest {
    @Test fun `safe redirect keeps bearer token inside Android API origin`() {
        val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
        var authorization = ""
        server.createContext("/api/android/v1/start") { exchange ->
            exchange.responseHeaders.add("Location", "/api/android/v1/final")
            exchange.sendResponseHeaders(303, -1)
            exchange.close()
        }
        server.createContext("/api/android/v1/final") { exchange ->
            authorization = exchange.requestHeaders.getFirst("Authorization").orEmpty()
            exchange.sendResponseHeaders(204, -1)
            exchange.close()
        }
        server.start()
        try {
            val base = "http://127.0.0.1:${server.address.port}"
            val connection = openAndroidApiGet(DeviceCredential(base, "device", "secret-token"), "/api/android/v1/start")
            try { assertEquals(204, connection.responseCode) } finally { connection.disconnect() }
            assertEquals("Bearer secret-token", authorization)
        } finally { server.stop(0) }
    }

    @Test fun `redirect policy rejects login pages and credential exfiltration`() {
        val api = URI("https://books.example/api/android/v1/documents?library=wiki")
        assertFalse(isSafeAndroidApiRedirect(api, URI("https://books.example/login")))
        assertFalse(isSafeAndroidApiRedirect(api, URI("https://attacker.example/api/android/v1/documents")))
        assertFalse(isSafeAndroidApiRedirect(api, URI("http://books.example/api/android/v1/documents")))
        assertTrue(isSafeAndroidApiRedirect(api, URI("https://books.example/api/android/v1/documents")))
    }
}
