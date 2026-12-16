package net.kdhmedia.mochil.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.FilterChip
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import net.kdhmedia.mochil.playback.PlaybackQuality
import net.kdhmedia.mochil.playback.PlaybackQualityPolicy
import net.kdhmedia.mochil.playback.PlaybackQualityPreferences

@Composable
internal fun PlaybackQualitySettings(television: Boolean = false) {
    val context = LocalContext.current
    val preferences = remember(context) { PlaybackQualityPreferences(context) }
    var policy by remember { mutableStateOf(preferences.load()) }
    Column(Modifier.fillMaxWidth().padding(horizontal = if (television) 0.dp else 8.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
        Text("Streaming quality", style = MaterialTheme.typography.titleMedium)
        if (television) {
            // A television is on Ethernet or Wi-Fi, so the platform's metered flag never selects the cellular profile:
            // offering both read as two settings for one situation. One rail, writing the profile a TV actually uses.
            TvSettingsChoiceRail(
                choices = PlaybackQuality.entries,
                selected = { policy.wifi == it },
                label = PlaybackQuality::label,
                key = PlaybackQuality::name,
                onSelect = { value -> policy = policy.copy(wifi = value).also(preferences::save) },
                modifier = Modifier.fillMaxWidth(),
            )
        } else {
            QualityChoice("Wi-Fi", policy.wifi) { value -> policy = policy.copy(wifi = value).also(preferences::save) }
            QualityChoice("Mobile data", policy.mobile) { value -> policy = policy.copy(mobile = value).also(preferences::save) }
        }
        Text("Maximum keeps the original stream when supported. Lower profiles allow Mochil to reduce network use.", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}

@Composable
private fun QualityChoice(label: String, selected: PlaybackQuality, onSelected: (PlaybackQuality) -> Unit) {
    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
        Text(label, style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            PlaybackQuality.entries.forEach { quality ->
                FilterChip(selected = selected == quality, onClick = { onSelected(quality) }, label = { Text(quality.label) })
            }
        }
    }
}
