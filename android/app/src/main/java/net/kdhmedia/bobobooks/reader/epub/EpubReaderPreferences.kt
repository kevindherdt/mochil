package net.kdhmedia.bobobooks.reader.epub

import android.content.Context
import org.readium.r2.navigator.epub.EpubPreferences
import org.readium.r2.navigator.preferences.Color
import org.readium.r2.navigator.preferences.Theme
import org.readium.r2.navigator.preferences.FontFamily
import org.readium.r2.shared.ExperimentalReadiumApi

enum class ReaderFont(val label: String) {
    Publisher("Publisher font"), Serif("Serif"), SansSerif("Sans serif"), Monospace("Monospace"), OpenDyslexic("OpenDyslexic"), Accessible("Accessible"), Custom("Custom")
}

/**
 * Darker, heavier text for screens that show thin strokes faintly (e-ink). Anything above Off draws
 * text in pure black on pure white (or white on black) and thickens each stroke by [stroke] pixels.
 */
enum class TextSharpness(val label: String, val stroke: Double) {
    Off("off", 0.0), Light("light", 0.12), Medium("medium", 0.2), Strong("strong", 0.3);

    fun next(): TextSharpness = entries[(ordinal + 1) % entries.size]
}

/** Which parts of the page turn it when tapped; a tap in the middle always opens the menu. */
enum class TapZones(val label: String) {
    Off("off"), Edges("edges"), OneHand("one hand");

    fun next(): TapZones = entries[(ordinal + 1) % entries.size]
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
    val sharpness: TextSharpness = TextSharpness.Off,
    val tapZones: TapZones = TapZones.Edges,
) {
    @OptIn(ExperimentalReadiumApi::class)
    fun toReadium(customFontFamily: String? = null) = EpubPreferences(
        fontSize = fontSize,
        theme = theme,
        scroll = scroll,
        textColor = sharpColor(text = true),
        backgroundColor = sharpColor(text = false),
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

    private fun sharpColor(text: Boolean): Color? =
        sharpTextColors(sharpness, dark = theme == Theme.DARK, sepia = theme == Theme.SEPIA)?.let { Color(if (text) it.first else it.second) }
}

/** Text and background (ARGB) for sharp text: pure black on white, or white on black. Null when colours stay the theme's own (Off, or sepia). */
internal fun sharpTextColors(sharpness: TextSharpness, dark: Boolean, sepia: Boolean): Pair<Int, Int>? = when {
    sharpness == TextSharpness.Off || sepia -> null
    dark -> 0xFFFFFFFF.toInt() to 0xFF000000.toInt()
    else -> 0xFF000000.toInt() to 0xFFFFFFFF.toInt()
}

class EpubReaderPreferencesStore(context: Context) {
    private val preferences = context.getSharedPreferences("epub_reader_preferences", Context.MODE_PRIVATE)

    fun update(transform: (ReaderPreferences) -> ReaderPreferences): ReaderPreferences = synchronized(updateLock) {
        transform(load()).also(::save)
    }

    private companion object { val updateLock = Any() }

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
        sharpness = runCatching { TextSharpness.valueOf(preferences.getString("text_sharpness", TextSharpness.Off.name)!!) }.getOrDefault(TextSharpness.Off),
        tapZones = runCatching { TapZones.valueOf(preferences.getString("tap_zones", TapZones.Edges.name)!!) }.getOrDefault(TapZones.Edges),
    )

    private fun save(value: ReaderPreferences) {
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
            .putString("text_sharpness", value.sharpness.name)
            .putString("tap_zones", value.tapZones.name)
            .apply()
    }
}
