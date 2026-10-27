package net.kdhmedia.bobobooks.sync

import java.io.File
import java.io.RandomAccessFile
import java.security.MessageDigest

/** Computes the binary document identifier used by KOReader's progress sync. */
object KoReaderDocumentId {
    fun partialMd5(file: File): String {
        val digest = MessageDigest.getInstance("MD5")
        val buffer = ByteArray(1024)
        RandomAccessFile(file, "r").use { input ->
            var offset = 256L
            repeat(12) {
                if (offset >= input.length()) return@repeat
                input.seek(offset)
                val count = input.read(buffer)
                if (count <= 0) return@repeat
                digest.update(buffer, 0, count)
                if (count < buffer.size) return@use
                offset *= 4
            }
        }
        return digest.digest().joinToString("") { "%02x".format(it.toInt() and 0xff) }
    }
}
