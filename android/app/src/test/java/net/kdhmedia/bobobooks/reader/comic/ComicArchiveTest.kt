package net.kdhmedia.bobobooks.reader.comic

import java.io.File
import java.util.zip.ZipEntry
import java.util.zip.ZipOutputStream
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Test

class ComicArchiveTest {
    @Test
    fun pagesAreNaturallyOrderedAndNonImagesAreIgnored() {
        val file = File.createTempFile("comic", ".cbz")
        try {
            ZipOutputStream(file.outputStream()).use { archive ->
                listOf("page10.jpg" to byteArrayOf(10), "notes.txt" to byteArrayOf(99), "page2.jpg" to byteArrayOf(2)).forEach { (name, data) ->
                    archive.putNextEntry(ZipEntry(name))
                    archive.write(data)
                    archive.closeEntry()
                }
            }
            ComicArchive(file).use { comic ->
                assertEquals(2, comic.pageCount)
                assertArrayEquals(byteArrayOf(2), comic.page(0))
                assertArrayEquals(byteArrayOf(10), comic.page(1))
            }
        } finally {
            file.delete()
        }
    }
}
