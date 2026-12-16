package net.kdhmedia.mochil.reader.epub

import android.net.Uri
import java.io.ByteArrayInputStream
import java.io.File
import java.security.MessageDigest
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.Shadows.shadowOf
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35])
class CustomFontImportTest {
    @Test fun `reimporting a font replaces a truncated partial file instead of trusting it`() {
        val context = RuntimeEnvironment.getApplication()
        val bytes = byteArrayOf(0, 1, 0, 0, 1, 2, 3, 4, 5, 6, 7, 8)
        val uri = Uri.parse("content://fonts.test/Test.ttf")
        shadowOf(context.contentResolver).registerInputStreamSupplier(uri) { ByteArrayInputStream(bytes) }
        val id = MessageDigest.getInstance("SHA-256").digest(bytes).take(12).joinToString("") { "%02x".format(it) }
        val directory = File(context.filesDir, "reader-fonts").apply { mkdirs() }
        val target = File(directory, "$id.ttf").apply { writeBytes(byteArrayOf(0)) }
        val store = CustomFontStore(context)

        val imported = store.import(uri)

        assertEquals(id, imported.id)
        assertArrayEquals(bytes, target.readBytes())
        assertArrayEquals(bytes, store.bytes(imported))
        assertTrue(store.list().any { it.id == id })
    }
}
