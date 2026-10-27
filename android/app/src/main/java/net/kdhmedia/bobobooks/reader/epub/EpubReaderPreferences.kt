package net.kdhmedia.bobobooks.reader.epub

import android.content.Context
import org.readium.r2.navigator.epub.EpubPreferences
import org.readium.r2.navigator.preferences.Theme
import org.readium.r2.navigator.preferences.FontFamily
import org.readium.r2.shared.ExperimentalReadiumApi

enum class ReaderFont(val label: String) {
    Publisher("Publisher font"), Serif("Serif"), SansSerif("Sans serif"), Monospace("Monospace"), OpenDyslexic("OpenDyslexic"), Accessible("Accessible"), Custom("Custom")
}

data class ReaderPreferences(
    val fontSize: Double = 1.0,
    val theme: Theme = Theme.LIGHT,
    val scroll: Boolean = false,
    val font: ReaderFont = ReaderFont.Publisher,
    val customFontId: String? = null,
    val showProgressBar: Boolean = false,
    val showChapterTimeRemaining: Boolean = false,
    val showBookTimeRemaining: Boolean = false,
    val showSystemStatusBar: Boolean = false,
) {
    @OptIn(ExperimentalReadiumApi::class)
    fun toReadium(customFontFamily: String? = null) = EpubPreferences(
        fontSize = fontSize,
        theme = theme,
        scroll = scroll,
        publisherStyles = font == ReaderFont.Publisher,
        fontFamily = when (font) {
            ReaderFont.Publisher -> null
            ReaderFont.Serif -> FontFamily.SERIF
            ReaderFont.SansSerif -> FontFamily.SANS_SERIF
            ReaderFont.Monospace -> FontFamily.MONOSPACE
            ReaderFont.OpenDyslexic -> FontFamily.OPEN_DYSLEXIC
            ReaderFont.Accessible -> FontFamily.ACCESSIBLE_DFA
            ReaderFont.Custom -> customFontFamily?.let(::FontFamily)
        },
    )
}

class EpubReaderPreferencesStore(context: Context) {
    private val preferences = context.getSharedPreferences("epub_reader_preferences", Context.MODE_PRIVATE)

    fun load() = ReaderPreferences(
        fontSize = preferences.getFloat("font_size", 1f).toDouble().coerceIn(0.7, 2.0),
        theme = runCatching { Theme.valueOf(preferences.getString("theme", Theme.LIGHT.name)!!) }.getOrDefault(Theme.LIGHT),
        scroll = preferences.getBoolean("scroll", false),
        font = runCatching { ReaderFont.valueOf(preferences.getString("font", ReaderFont.Publisher.name)!!) }.getOrDefault(ReaderFont.Publisher),
        customFontId = preferences.getString("custom_font_id", null),
        showProgressBar = preferences.getBoolean("show_progress_bar", false),
        showChapterTimeRemaining = preferences.getBoolean("show_chapter_time_remaining", false),
        showBookTimeRemaining = preferences.getBoolean("show_book_time_remaining", false),
        showSystemStatusBar = preferences.getBoolean("show_system_status_bar", false),
    )

    fun save(value: ReaderPreferences) {
        preferences.edit()
            .putFloat("font_size", value.fontSize.toFloat())
            .putString("theme", value.theme.name)
            .putBoolean("scroll", value.scroll)
            .putString("font", value.font.name)
            .putString("custom_font_id", value.customFontId)
            .putBoolean("show_progress_bar", value.showProgressBar)
            .putBoolean("show_chapter_time_remaining", value.showChapterTimeRemaining)
            .putBoolean("show_book_time_remaining", value.showBookTimeRemaining)
            .putBoolean("show_system_status_bar", value.showSystemStatusBar)
            .apply()
    }
}
