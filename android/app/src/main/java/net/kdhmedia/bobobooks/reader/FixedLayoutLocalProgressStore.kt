package net.kdhmedia.bobobooks.reader

import android.content.Context

internal enum class FixedLayoutReaderKind(val preferencesName: String) {
    Pdf("pdf_reader"),
    Comic("comic_reader"),
}

/** Shared exact-page persistence; remote revision reconciliation remains in PdfProgressViewModel. */
internal class FixedLayoutLocalProgressStore(context: Context, kind: FixedLayoutReaderKind) {
    private val preferences = context.getSharedPreferences(kind.preferencesName, Context.MODE_PRIVATE)

    fun load(progressKey: String, maximumPage: Int): Int =
        preferences.getInt(fixedLayoutPageKey(progressKey), 0).coerceIn(0, maximumPage.coerceAtLeast(0))

    fun save(progressKey: String, page: Int) {
        preferences.edit().putInt(fixedLayoutPageKey(progressKey), page.coerceAtLeast(0)).apply()
    }

    fun saveNow(progressKey: String, page: Int): Boolean =
        preferences.edit().putInt(fixedLayoutPageKey(progressKey), page.coerceAtLeast(0)).commit()

    fun migrateLegacyKey(legacyKey: String, progressKey: String) {
        if (legacyKey == progressKey || preferences.contains(fixedLayoutPageKey(progressKey))) return
        val editor = preferences.edit()
        var migrated = false
        listOf("page", "finished").forEach { field ->
            val old = "$field:$legacyKey"
            if (!preferences.contains(old)) return@forEach
            migrated = true
            if (field == "page") editor.putInt("$field:$progressKey", preferences.getInt(old, 0))
            else editor.putBoolean("$field:$progressKey", preferences.getBoolean(old, false))
            editor.remove(old)
        }
        if (migrated) editor.apply()
    }
}

internal fun fixedLayoutPageKey(progressKey: String) = "page:$progressKey"
