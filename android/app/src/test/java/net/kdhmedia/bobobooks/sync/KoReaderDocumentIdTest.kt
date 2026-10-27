package net.kdhmedia.bobobooks.sync

import java.io.File
import org.junit.Assert.assertEquals
import org.junit.Test

class KoReaderDocumentIdTest {
    @Test
    fun matchesKoReaderSamplingFixture() {
        val file = File.createTempFile("kosync-document", ".epub")
        try {
            file.outputStream().buffered().use { output ->
                val block = ByteArray(8192)
                var written = 0
                while (written < 6_000_000) {
                    val count = minOf(block.size, 6_000_000 - written)
                    for (index in 0 until count) block[index] = ((written + index) * 37 + 11).toByte()
                    output.write(block, 0, count)
                    written += count
                }
            }
            assertEquals("1daee1dda42da9fda27309a6e824a846", KoReaderDocumentId.partialMd5(file))
        } finally {
            file.delete()
        }
    }
}
