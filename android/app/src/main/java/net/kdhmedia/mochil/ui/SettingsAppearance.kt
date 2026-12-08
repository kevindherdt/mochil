package net.kdhmedia.mochil.ui

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.selection.toggleable
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.Role
import net.kdhmedia.mochil.ui.kit.PillItem
import net.kdhmedia.mochil.ui.kit.PillRow
import net.kdhmedia.mochil.ui.kit.SwatchItem
import net.kdhmedia.mochil.ui.kit.SwatchRow
import net.kdhmedia.mochil.ui.theme.AppPalette
import net.kdhmedia.mochil.ui.theme.AppThemeMode
import net.kdhmedia.mochil.ui.theme.AppThemeSelection
import net.kdhmedia.mochil.ui.theme.MochilSpace
import net.kdhmedia.mochil.ui.theme.MochilTheme
import net.kdhmedia.mochil.ui.theme.backdrop
import net.kdhmedia.mochil.ui.theme.swatch

/**
 * Settings → Appearance: the themes as round swatches (Kevin's 21 Nov ruling, sheet 6), the mode as pills, and the
 * motion switch. "Device" stays here though the web has no such mode: on a phone, following the system is expected.
 *
 * The palette list and the modes each one defines both come from GeneratedTokens, so this screen cannot fall behind the
 * web's switcher again (it listed four palettes while the browser offered seven) and cannot offer a Light pill on a
 * dark-only palette, which would repaint identical pixels and read as a broken control.
 */
@Composable
internal fun AppearanceSettings(selection: AppThemeSelection, onSelection: (AppThemeSelection) -> Unit) {
    val dark = when (selection.mode) { AppThemeMode.System -> isSystemInDarkTheme(); AppThemeMode.Dark -> true; AppThemeMode.Light -> false }
    SettingsCard("Theme") {
        SwatchRow(
            AppPalette.entries.map { SwatchItem(it.id, it.label, it.backdrop(dark), it.swatch(dark)) },
            selectedId = selection.palette.id,
            onSelect = { id -> AppPalette.byId(id).let { onSelection(selection.copy(palette = it)) } },
            modifier = Modifier.padding(vertical = MochilSpace.s4),
        )
    }
    SettingsCard("Mode") {
        val modes = selection.palette.modes
        // A single-mode palette has one pill, so the pill that is shown must be the one highlighted — otherwise the row
        // offers "Light" with nothing selected and reads as a broken control.
        val activeMode = if (modes.size == 1) modes[0] else selection.mode
        PillRow(
            modes.map { PillItem(it.name, it.label) },
            activeId = activeMode.name,
            onSelect = { name -> modes.firstOrNull { it.name == name }?.let { onSelection(selection.copy(mode = it)) } },
            modifier = Modifier.padding(horizontal = MochilSpace.s8),
        )
        Text(
            if (modes.size == 1) {
                "${selection.palette.label} has one mode, so it ignores this setting."
            } else {
                "E-ink uses maximum contrast and restrained surfaces."
            },
            Modifier.padding(horizontal = MochilSpace.s8, vertical = MochilSpace.s4),
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
    // The swatches are painted in the mode a reader would actually see, so the preview follows the choice rather than
    // always showing one half of the palette.
    SettingsCard("Motion") {
        Row(
            Modifier.fillMaxWidth().toggleable(value = selection.reduceMotion, role = Role.Switch, onValueChange = { onSelection(selection.copy(reduceMotion = it)) })
                .padding(horizontal = MochilSpace.s8),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Column(Modifier.weight(1f).padding(end = MochilSpace.s12)) {
                Text("Reduce animations", style = MaterialTheme.typography.bodyLarge, color = MaterialTheme.colorScheme.onSurface)
                Text("Lists, panels and search open at once instead of sliding. On by default on e-ink screens.", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            // The row is the control; the switch only shows its state, so TalkBack reads the text and the state as one.
            Switch(checked = selection.reduceMotion, onCheckedChange = null)
        }
    }
}
