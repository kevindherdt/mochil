package net.kdhmedia.bobobooks.reader.comic

import java.io.Closeable
import java.io.File
import java.io.ByteArrayOutputStream
import java.util.zip.ZipEntry
import java.util.zip.ZipFile

class ComicArchive(file: File) : Closeable {
    private val archive = ZipFile(file)
    private val pages: List<ZipEntry> = archive.entries().asSequence()
        .filter { !it.isDirectory && extension(it.name) in supportedExtensions && it.size in 1..maximumPageBytes }
        .sortedWith(compareBy(::naturalKey))
        .take(maximumPages)
        .toList()

    val pageCount: Int get() = pages.size

    @Synchronized
    fun page(index: Int): ByteArray {
        val entry = pages.getOrNull(index) ?: error("Comic page is unavailable.")
        if (entry.size !in 1..maximumPageBytes) error("Comic page is too large.")
        return archive.getInputStream(entry).use { input ->
            val output = ByteArrayOutputStream(entry.size.toInt())
            val buffer = ByteArray(32 * 1024)
            var total = 0L
            while (true) {
                val read = input.read(buffer)
                if (read < 0) break
                total += read
                if (total > maximumPageBytes) error("Comic page is too large.")
                output.write(buffer, 0, read)
            }
            output.toByteArray()
        }
    }

    override fun close() = archive.close()

    private companion object {
        const val maximumPages = 20_000
        const val maximumPageBytes = 64L shl 20
        val supportedExtensions = setOf("jpg", "jpeg", "png", "webp", "gif", "avif")

        fun extension(name: String) = name.substringAfterLast('.', "").lowercase()

        fun naturalKey(entry: ZipEntry): String = Regex("(\\d+|\\D+)").findAll(entry.name.lowercase()).joinToString("\u0000") { match ->
            match.value.toLongOrNull()?.toString()?.padStart(20, '0') ?: match.value
        }
    }
}
