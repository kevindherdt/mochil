package net.kdhmedia.mochil.offline

import java.io.IOException
import java.io.InputStream
import java.net.HttpURLConnection
import java.net.URL
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class ResumableHttpDownloadTest {
    @Test fun `matching partial response appends at the requested byte`() {
        assertEquals(DownloadResponseMode.Append, downloadResponseMode(HttpURLConnection.HTTP_PARTIAL, 4096, "bytes 4096-8191/12000"))
    }

    @Test fun `full response restarts when the server ignores range`() {
        assertEquals(DownloadResponseMode.Restart, downloadResponseMode(HttpURLConnection.HTTP_OK, 4096, null))
    }

    @Test(expected = IOException::class)
    fun `mismatched partial range is rejected instead of corrupting the file`() {
        downloadResponseMode(HttpURLConnection.HTTP_PARTIAL, 4096, "bytes 0-8191/12000")
    }

    @Test fun `a failed restart never pairs old partial bytes with the new validator`() {
        val root = kotlin.io.path.createTempDirectory("mochil-resume-restart").toFile()
        try {
            val partial = root.resolve("book.epub.part").apply { writeText("old-bytes") }
            ResumableHttpDownload.metadataFile(partial).writeText("{\"validator\":\"etag-old\"}")
            val connection = object : HttpURLConnection(URL("http://example.test/book.epub")) {
                override fun getResponseCode(): Int = HTTP_OK
                override fun getHeaderField(name: String?): String? = when (name) {
                    "ETag" -> "\"etag-new\""
                    else -> null
                }
                override fun getHeaderFieldKey(index: Int): String? = null
                override fun getHeaderField(index: Int): String? = null
                override fun getInputStream(): InputStream = throw IOException("body unavailable")
                override fun disconnect() {}
                override fun usingProxy(): Boolean = false
                override fun connect() {}
            }
            try {
                ResumableHttpDownload.copyResponse(
                    connection, partial, root, maximumBytes = 1024 * 1024,
                    request = DownloadResumeRequest(offset = 9, validator = "\"etag-old\""),
                )
                org.junit.Assert.fail("the failed response should throw")
            } catch (_: IOException) {
                // expected
            }
            assertFalse("old bytes must not remain resumable under the new validator", ResumableHttpDownload.isRecoverable(partial))
            if (partial.exists()) assertFalse(partial.readText().startsWith("old-bytes"))
        } finally { root.deleteRecursively() }
    }

    @Test fun `only partials with validator state survive startup cleanup`() {
        val root = kotlin.io.path.createTempDirectory("mochil-resume").toFile()
        try {
            val directory = root.resolve("music").apply { mkdirs() }
            val resumable = directory.resolve("valid.mp3.part").apply { writeText("some bytes") }
            ResumableHttpDownload.metadataFile(resumable).writeText("{\"validator\":\"etag-1\"}")
            val orphan = directory.resolve("orphan.mp3.part").apply { writeText("old bytes") }
            val removed = PartialDownloadCleanup.clean(root)
            assertEquals(1, removed)
            assertTrue(resumable.exists())
            assertTrue(ResumableHttpDownload.metadataFile(resumable).exists())
            assertFalse(orphan.exists())
        } finally { root.deleteRecursively() }
    }
}
