package net.kdhmedia.mochil.ui.theme

import android.content.Context
import net.kdhmedia.mochil.catalogue.ClientDeviceClass
import net.kdhmedia.mochil.catalogue.detectClientDeviceClass

enum class AppThemeMode(val label: String) { System("Device"), Light("Light"), Dark("Dark") }

/**
 * A palette is a row of [GeneratedTokens.palettes] — the same ids the web and the server use. There is deliberately no
 * hand-written enum: adding a palette is an edit to design/tokens.json plus `npm run tokens:gen`, and the phone picks it
 * up with no Kotlin change. The old four-value enum left the phone three palettes behind the web, and a fifth would have
 * needed another edit in Theme.kt's two `when`s.
 */
data class AppPalette internal constructor(val id: String, val label: String, val tokens: GeneratedTokens.Palette) {
    /** Kept so existing call sites (`palette.name`, `SwatchItem(it.name, …)`) read the id. */
    val name: String get() = id
    val definesDark: Boolean get() = tokens.definesDark
    val definesLight: Boolean get() = tokens.definesLight
    /** The modes this palette has colours for, in the order a Mode row lists them. Mocha is dark-only, Latte light-only. */
    val modes: List<AppThemeMode> get() = buildList {
        if (tokens.definesDark) add(AppThemeMode.Dark)
        if (tokens.definesLight) add(AppThemeMode.Light)
        if (isEmpty()) add(AppThemeMode.Dark)
    }
    val isEInk: Boolean get() = id == EINK_ID
    override fun toString(): String = id

    companion object {
        private const val EINK_ID = "eink"
        val entries: List<AppPalette> = GeneratedTokens.palettes.map { AppPalette(it.id, it.label, it) }
        val Ember: AppPalette get() = byId("mochil")
        val Tide: AppPalette get() = byId("kiln")
        val MagentaCream: AppPalette get() = byId("magenta-cream")
        val Dusk: AppPalette get() = byId("dusk")
        val Mocha: AppPalette get() = byId("mocha")
        val Latte: AppPalette get() = byId("latte")
        val EInk: AppPalette get() = byId(EINK_ID)

        fun byId(id: String): AppPalette =
            entries.firstOrNull { it.id == id } ?: entries.first { it.id == GeneratedTokens.defaultId }

        /** A value from SharedPreferences, however old it is, as a palette. Unknown values land on the default. */
        fun fromStored(value: String?): AppPalette = byId(storedId(value))

        internal fun storedId(value: String?): String {
            val raw = value?.trim() ?: return GeneratedTokens.defaultId
            GeneratedTokens.legacyIds[raw]?.let { return it }
            if (GeneratedTokens.palette(raw) != null) return raw
            val lower = raw.lowercase()
            GeneratedTokens.legacyIds[lower]?.let { return it }
            if (GeneratedTokens.palette(lower) != null) return lower
            // Names the app itself wrote before it keyed palettes by the web's ids (and the one older spelling of the
            // magenta family). Resolved here rather than in a second hand-kept table so a stale install keeps its look.
            return when (lower) {
                "espresso" -> "mochil"
                "nocturne" -> "kiln"
                "magenta", "magentacream", "magenta_cream" -> "magenta-cream"
                "paper", "ink" -> EINK_ID
                else -> GeneratedTokens.defaultId
            }
        }
    }
}

data class AppThemeSelection(
    val palette: AppPalette = AppPalette.byId(GeneratedTokens.defaultId),
    val mode: AppThemeMode = AppThemeMode.System,
    val reduceMotion: Boolean = false,
)

class AppThemePreferences(private val context: Context) {
    private val preferences = context.getSharedPreferences("appearance", Context.MODE_PRIVATE)
    /** Animations are off by default on an e-ink screen, where they only smear; elsewhere they stay on until switched off. */
    fun load() = AppThemeSelection(
        AppPalette.fromStored(preferences.getString("palette", null)),
        enumValueOrDefault(preferences.getString("mode", null), AppThemeMode.System),
        if (preferences.contains("reduce_motion")) preferences.getBoolean("reduce_motion", false) else detectClientDeviceClass(context) == ClientDeviceClass.EInk,
    )
    /** True once a palette was ever written here; a fresh install has none and simply adopts the account's. */
    fun hasChosenPalette(): Boolean = preferences.contains("palette")
    fun save(selection: AppThemeSelection) { preferences.edit().putString("palette", selection.palette.id).putString("mode", selection.mode.name).putBoolean("reduce_motion", selection.reduceMotion).apply() }
    private inline fun <reified T : Enum<T>> enumValueOrDefault(value: String?, fallback: T): T = enumValues<T>().firstOrNull { it.name == value } ?: fallback
}
