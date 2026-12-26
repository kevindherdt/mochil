package net.kdhmedia.mochil.catalogue

import com.sun.net.httpserver.HttpServer
import java.net.InetSocketAddress
import net.kdhmedia.mochil.auth.DeviceCredential
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class CatalogueClientTest {
    @Test fun `library directory follows safe Android API redirect`() {
        val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
        server.createContext("/api/android/v1/libraries") { exchange ->
            exchange.responseHeaders.add("Location", "/api/android/v1/canonical-libraries")
            exchange.sendResponseHeaders(303, -1); exchange.close()
        }
        server.createContext("/api/android/v1/canonical-libraries") { exchange ->
            val body = """[{"id":"books","name":"Books","kind":"books","count":2}]""".encodeToByteArray()
            exchange.sendResponseHeaders(200, body.size.toLong()); exchange.responseBody.use { it.write(body) }
        }
        server.start()
        try {
            val credential = DeviceCredential("http://127.0.0.1:${server.address.port}", "device", "token")
            assertEquals(listOf("Books"), CatalogueClient().libraries(credential).map(LibrarySummary::name))
        } finally { server.stop(0) }
    }

    @Test fun `library directory parses grouping metadata and keeps old payloads unchanged`() {
        val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
        server.createContext("/api/android/v1/libraries") { exchange ->
            val body = """[
                {"id":"books","name":"Books","kind":"books","count":2},
                {"id":"jellyfin-srv:c1:view-movies","name":"Movies","kind":"movies","count":3,
                 "jellyfin_connection_id":"c1","jellyfin_connection_name":"Living room","jellyfin_inferred_kind":true,
                 "jellyfin_favorite":true}
            ]""".encodeToByteArray()
            exchange.sendResponseHeaders(200, body.size.toLong()); exchange.responseBody.use { it.write(body) }
        }
        server.start()
        try {
            val credential = DeviceCredential("http://127.0.0.1:${server.address.port}", "device", "token")
            val libraries = CatalogueClient().libraries(credential)
            assertEquals(listOf("Books", "Movies"), libraries.map { it.name })
            assertEquals(LibrarySummary("books", "Books", "books", 2), libraries[0])
            assertEquals("c1", libraries[1].jellyfinConnectionId)
            assertEquals("Living room", libraries[1].jellyfinConnectionName)
            assertEquals(true, libraries[1].jellyfinInferredKind)
            assertEquals(true, libraries[1].jellyfinFavorite)
        } finally { server.stop(0) }
    }

    @Test fun `recent book request preserves bounded filters and cursor`() {
        val query = booksRequestQuery("light novels", null, "next/token", "new story", "N", "recent")
        assertEquals("?library=light+novels&limit=60&q=new+story&bucket=N&sort=recent&cursor=next%2Ftoken", query)
    }

    @Test fun `series request distinguishes an explicit standalone group`() {
        val query = booksRequestQuery("books", "", null, "", "", "")
        assertTrue(query.contains("&series="))
    }
}
