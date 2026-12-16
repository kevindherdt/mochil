package net.kdhmedia.mochil.local

import android.net.Uri
import java.io.ByteArrayInputStream
import java.io.File
import kotlinx.coroutines.runBlocking
import net.kdhmedia.mochil.reader.epub.EpubReaderActivity
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.Shadows.shadowOf
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35])
class LocalMediaIdentityTest {
    private val context = RuntimeEnvironment.getApplication()

    @After fun cleanup() {
        File(context.filesDir, "publications").deleteRecursively()
    }

    private fun item(name: String) = LocalMediaItem(
        sourceUri = "content://tree.test/root",
        documentUri = "content://tree.test/root/$name",
        name = name,
        extension = "epub",
        mimeType = "application/epub+zip",
        size = 4,
        kind = LocalMediaKind.Publications,
    )

    @Test fun `document URIs with colliding String hash codes get distinct stable ids targets and progress keys`() {
        val first = item("Aa.epub")
        val second = item("BB.epub")
        assertEquals(first.documentUri.hashCode(), second.documentUri.hashCode())
        assertNotEquals(first.stableId, second.stableId)

        shadowOf(context.contentResolver).registerInputStreamSupplier(Uri.parse(first.documentUri)) { ByteArrayInputStream("aaaa".toByteArray()) }
        shadowOf(context.contentResolver).registerInputStreamSupplier(Uri.parse(second.documentUri)) { ByteArrayInputStream("bbbb".toByteArray()) }
        val opener = LocalPublicationOpener(context)
        val firstIntent = runBlocking { opener.prepare(first) }
        val secondIntent = runBlocking { opener.prepare(second) }

        val firstPath = requireNotNull(firstIntent.getStringExtra(EpubReaderActivity.EXTRA_PATH))
        val secondPath = requireNotNull(secondIntent.getStringExtra(EpubReaderActivity.EXTRA_PATH))
        assertNotEquals(firstPath, secondPath)
        assertNotEquals(
            firstIntent.getStringExtra(EpubReaderActivity.EXTRA_PROGRESS_KEY),
            secondIntent.getStringExtra(EpubReaderActivity.EXTRA_PROGRESS_KEY),
        )
        assertEquals("aaaa", File(firstPath).readText())
        assertEquals("bbbb", File(secondPath).readText())
    }
}
