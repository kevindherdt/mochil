package net.kdhmedia.bobobooks.reader.epub

import com.sun.net.httpserver.HttpServer
import java.net.InetSocketAddress
import kotlinx.coroutines.runBlocking
import net.kdhmedia.bobobooks.auth.DeviceCredential
import org.junit.Assert.assertEquals
import org.junit.Test

class AnnotationClientRedirectTest {
    @Test fun `annotation read follows safe redirect while changes stay PUT`() = runBlocking {
        val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
        var mutationMethod = ""
        val response = """{"revision":1,"applied":[],"conflicts":[]}""".encodeToByteArray()
        server.createContext("/api/android/v1/annotations/books/book") { exchange ->
            if (exchange.requestMethod == "GET") {
                exchange.responseHeaders.add("Location", "/api/android/v1/canonical-annotations")
                exchange.sendResponseHeaders(303, -1); exchange.close()
            } else {
                mutationMethod = exchange.requestMethod
                exchange.requestBody.use { it.readBytes() }
                exchange.sendResponseHeaders(200, response.size.toLong()); exchange.responseBody.use { it.write(response) }
            }
        }
        server.createContext("/api/android/v1/canonical-annotations") { exchange ->
            exchange.sendResponseHeaders(200, response.size.toLong()); exchange.responseBody.use { it.write(response) }
        }
        server.start()
        try {
            val credential = DeviceCredential("http://127.0.0.1:${server.address.port}", "device", "token")
            val client = AnnotationClient()
            assertEquals(1, client.changes(credential, "books", "book", 0).revision)
            client.apply(credential, "books", "book", listOf(AnnotationChange(0, SyncedAnnotation("highlight", "highlight"))))
            assertEquals("PUT", mutationMethod)
        } finally { server.stop(0) }
    }
}
