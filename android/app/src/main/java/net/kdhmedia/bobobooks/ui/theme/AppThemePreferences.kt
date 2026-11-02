package net.kdhmedia.bobobooks.ui.theme

import android.content.Context
import net.kdhmedia.bobobooks.catalogue.ClientDeviceClass
import net.kdhmedia.bobobooks.catalogue.detectClientDeviceClass

enum class AppPalette(val label: String) { Twilight("Twilight"), BoboBooks("BoboBooks"), EInk("E-ink"), Manjaro("Manjaro-inspired"), Ubuntu("Ubuntu-inspired"), Material("Material-inspired") }
enum class AppThemeMode(val label: String) { System("Device"), Light("Light"), Dark("Dark") }
data class AppThemeSelection(val palette: AppPalette = AppPalette.Twilight, val mode: AppThemeMode = AppThemeMode.System, val reduceMotion: Boolean = false)

class AppThemePreferences(private val context: Context) {
    private val preferences = context.getSharedPreferences("appearance", Context.MODE_PRIVATE)
    /** Animations are off by default on an e-ink screen, where they only smear; elsewhere they stay on until switched off. */
    fun load() = AppThemeSelection(
        enumValueOrDefault(preferences.getString("palette", null), AppPalette.Twilight),
        enumValueOrDefault(preferences.getString("mode", null), AppThemeMode.System),
        if (preferences.contains("reduce_motion")) preferences.getBoolean("reduce_motion", false) else detectClientDeviceClass(context) == ClientDeviceClass.EInk,
    )
    fun save(selection: AppThemeSelection) { preferences.edit().putString("palette", selection.palette.name).putString("mode", selection.mode.name).putBoolean("reduce_motion", selection.reduceMotion).apply() }
    private inline fun <reified T : Enum<T>> enumValueOrDefault(value: String?, fallback: T): T = enumValues<T>().firstOrNull { it.name == value } ?: fallback
}
