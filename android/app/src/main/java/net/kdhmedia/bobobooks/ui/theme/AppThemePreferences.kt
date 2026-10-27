package net.kdhmedia.bobobooks.ui.theme

import android.content.Context

enum class AppPalette(val label: String) { BoboBooks("BoboBooks"), EInk("E-ink"), Manjaro("Manjaro-inspired"), Ubuntu("Ubuntu-inspired"), Material("Material-inspired") }
enum class AppThemeMode(val label: String) { System("Device"), Light("Light"), Dark("Dark") }
data class AppThemeSelection(val palette: AppPalette = AppPalette.BoboBooks, val mode: AppThemeMode = AppThemeMode.System)

class AppThemePreferences(context: Context) {
    private val preferences = context.getSharedPreferences("appearance", Context.MODE_PRIVATE)
    fun load() = AppThemeSelection(enumValueOrDefault(preferences.getString("palette", null), AppPalette.BoboBooks), enumValueOrDefault(preferences.getString("mode", null), AppThemeMode.System))
    fun save(selection: AppThemeSelection) { preferences.edit().putString("palette", selection.palette.name).putString("mode", selection.mode.name).apply() }
    private inline fun <reified T : Enum<T>> enumValueOrDefault(value: String?, fallback: T): T = enumValues<T>().firstOrNull { it.name == value } ?: fallback
}
