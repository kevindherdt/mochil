package net.kdhmedia.mochil.webdav

import androidx.media3.datasource.DataSpec
import java.io.IOException
import java.net.HttpURLConnection
import java.net.URL
import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

private class FakeConnection(
    private val code: Int,
    private val location: String? = null,
    private val failResponseCode: Boolean = false,
) : HttpURLConnection(URL("https://cloud.example/audio.mp3")) {
    var disconnected = 0

    override fun connect() = Unit
    override fun disconnect() { disconnected++ }
    override fun usingProxy(): Boolean = false
    override fun getResponseCode(): Int {
        if (failResponseCode) throw IOException("connect timed out")
        return code
    }
    override fun getHeaderField(name: String?): String? = if (name == "Location") location else null
}

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35])
class WebDavMediaDataSourceCleanupTest {
    private val app = RuntimeEnvironment.getApplication()
    private val connection = WebDavConnection("conn", "Cloud", "https://cloud.example/", "user", "pass", "generation")
    private val href = "https://cloud.example/audio.mp3"
    private val token = webDavStreamToken(webDavCredentialKey(connection), href)
    private val reference = WebDavStreamReference(token, connection.id, webDavCredentialKey(connection), href, 0)
    private val dataSpec = DataSpec.Builder().setUri(webDavStreamUri(token)).build()

    private fun source(fakes: ArrayDeque<FakeConnection>) = WebDavMediaDataSource(
        context = app,
        openConnection = { fakes.removeFirst() },
        resolveReference = { if (it == token) reference else null },
        listConnections = { listOf(connection) },
    )

    @Test fun responseCodeFailureDisconnectsTheConnection() {
        val fake = FakeConnection(200, failResponseCode = true)
        val source = source(ArrayDeque(listOf(fake)))

        assertThrows(IOException::class.java) { source.open(dataSpec) }

        assertEquals("a connection whose responseCode threw must be disconnected", 1, fake.disconnected)
    }

    @Test fun redirectLimitFailureDisconnectsEveryConnectionItOpened() {
        val all = List(4) { FakeConnection(302, "/next") }
        val source = source(ArrayDeque(all))

        val failure = assertThrows(WebDavRequestException::class.java) { source.open(dataSpec) }

        assertEquals("redirect", failure.category)
        assertEquals("all four redirect responses, including the one over the limit, must be disconnected", 4, all.sumOf { it.disconnected })
    }
}
