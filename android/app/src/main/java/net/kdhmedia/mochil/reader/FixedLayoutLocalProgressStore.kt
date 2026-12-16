package net.kdhmedia.mochil.reader

import android.content.Context
import java.io.File
import java.io.FileOutputStream
import org.json.JSONObject

internal enum class FixedLayoutReaderKind(val preferencesName: String, val fileName: String) {
    Pdf("pdf_reader", "fixed-layout-progress-pdf.json"),
    Comic("comic_reader", "fixed-layout-progress-comic.json"),
}

/**
 * Shared exact-page persistence; remote revision reconciliation remains in
 * PdfProgressViewModel.
 *
 * Backed by a single JSON file written with the codebase's staged-file
 * pattern (see LocalMediaIndexStore, the Go reading-state store, and the
 * KOReader plugin's staged writes): every write goes to a unique temporary
 * file, fsyncs its bytes, atomically renames it over the live file, and
 * fsyncs the parent directory. An interruption mid-write (backgrounded,
 * crashed, killed, power loss) can leave at most the previous complete file
 * in place, never a partial one.
 * A missing/corrupt/truncated file degrades to "page 0" (read at the start
 * of the book) rather than poisoning the store the way a zero-length
 * SharedPreferences XML file does (NotCommitWrittenException on every
 * later edit for the rest of the process).
 */
internal class FixedLayoutLocalProgressStore(private val context: Context, private val kind: FixedLayoutReaderKind) {
    private val file = File(context.noBackupFilesDir, kind.fileName)

    fun load(progressKey: String, maximumPage: Int): Int =
        read().optInt(fixedLayoutPageKey(progressKey), 0).coerceIn(0, maximumPage.coerceAtLeast(0))

    fun save(progressKey: String, page: Int) {
        write(read().put(fixedLayoutPageKey(progressKey), page.coerceAtLeast(0)))
    }

    fun saveNow(progressKey: String, page: Int): Boolean =
        write(read().put(fixedLayoutPageKey(progressKey), page.coerceAtLeast(0)))

    /** One-time lift of a page (and the old, now-unused "finished" flag) out of the legacy SharedPreferences file. */
    fun migrateLegacyKey(legacyKey: String, progressKey: String) {
        val current = read()
        if (legacyKey == progressKey || current.has(fixedLayoutPageKey(progressKey))) return

        val legacyPreferences = legacyPreferences()
        val legacyPage = legacyPreferences.getInt("page:$legacyKey", Int.MIN_VALUE).takeIf { it != Int.MIN_VALUE }
        val legacyFinished = if (legacyPreferences.contains("finished:$legacyKey")) {
            legacyPreferences.getBoolean("finished:$legacyKey", false)
        } else null
        if (legacyPage == null && legacyFinished == null) return

        if (legacyPage != null) current.put(fixedLayoutPageKey(progressKey), legacyPage)
        if (write(current)) {
            legacyPreferences.edit().remove("page:$legacyKey").remove("finished:$legacyKey").apply()
        }
    }

    private fun read(): JSONObject = runCatching {
        val raw = file.takeIf { it.isFile && it.length() in 1..MAX_STATE_BYTES }?.readText()
        if (raw != null) JSONObject(raw) else JSONObject()
    }.getOrDefault(JSONObject())

    /**
     * Writes [values] to a unique sibling temp file, fsyncs it, atomically
     * renames it over [file], and fsyncs the parent directory. "Saved" means
     * "on storage", not just "in the kernel page cache" -- matching the Go
     * reading-state store's temporary.Sync() before os.Rename().
     */
    private fun write(values: JSONObject): Boolean {
        val parent = file.parentFile ?: return false
        if (!parent.isDirectory) parent.mkdirs()
        val temporary = runCatching { File.createTempFile(".${file.name}.", ".part", parent) }.getOrElse { return false }
        return try {
            FileOutputStream(temporary).use { stream ->
                stream.write(values.toString().toByteArray())
                stream.flush()
                stream.fd.sync()
            }
            if (!temporary.renameTo(file)) {
                try {
                    java.nio.file.Files.move(temporary.toPath(), file.toPath(), java.nio.file.StandardCopyOption.REPLACE_EXISTING, java.nio.file.StandardCopyOption.ATOMIC_MOVE)
                } catch (_: java.nio.file.AtomicMoveNotSupportedException) {
                    java.nio.file.Files.move(temporary.toPath(), file.toPath(), java.nio.file.StandardCopyOption.REPLACE_EXISTING)
                }
            }
            syncDirectory(parent)
            true
        } catch (_: Throwable) {
            false
        } finally {
            temporary.delete()
        }
    }

    private fun syncDirectory(directory: File) {
        runCatching {
            java.nio.channels.FileChannel.open(directory.toPath(), java.nio.file.StandardOpenOption.READ).use { it.force(true) }
        }
    }

    private fun legacyPreferences() = context.getSharedPreferences(kind.preferencesName, Context.MODE_PRIVATE)

    private companion object {
        const val MAX_STATE_BYTES = 1 shl 20 // 1 MiB; this file only ever holds small page-number entries.
    }
}

internal fun fixedLayoutPageKey(progressKey: String) = "page:$progressKey"
