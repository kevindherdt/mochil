package net.kdhmedia.bobobooks.ui

import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import net.kdhmedia.bobobooks.podcast.PodcastPolicy
import net.kdhmedia.bobobooks.podcast.PodcastDevicePolicy
import net.kdhmedia.bobobooks.podcast.PodcastShow

@Composable
internal fun PodcastPolicyDialog(show: PodcastShow, devicePolicy: PodcastDevicePolicy, busy: Boolean, dismiss: () -> Unit, save: (PodcastPolicy, PodcastDevicePolicy) -> Unit) {
    var policy by remember(show.id) { mutableStateOf(show.policy) }
    var device by remember(show.id) { mutableStateOf(devicePolicy) }
    AlertDialog(
        onDismissRequest = { if (!busy) dismiss() },
        title = { Text("Download policy") },
        text = {
            Column(Modifier.heightIn(max = 520.dp).verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(14.dp)) {
                Text(show.title, style = MaterialTheme.typography.titleSmall)
                Text("These settings manage the server's podcast cache. Device downloads remain under your manual control.", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                    Column(Modifier.weight(1f)) { Text("Automatic downloads"); Text("Cache new episodes on the server", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant) }
                    Switch(checked = policy.autoDownload, enabled = !busy, onCheckedChange = { enabled -> policy = policy.copy(autoDownload = enabled, retainDownloads = if (enabled && policy.retainDownloads == 0) 3 else policy.retainDownloads) })
                }
                PolicyChoice("Keep newest", retainOptions, policy.retainDownloads, { if (it == 0) "No retention limit" else "$it downloads" }, busy) { policy = policy.copy(retainDownloads = it, autoDownload = policy.autoDownload && it > 0) }
                PolicyChoice("Remove played", playedOptions, policy.deletePlayedAfterDays, { if (it == 0) "Never automatically" else "After $it ${if (it == 1) "day" else "days"}" }, busy) { policy = policy.copy(deletePlayedAfterDays = it) }
                HorizontalDivider()
                Text("This device", style = MaterialTheme.typography.titleSmall)
                Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                    Column(Modifier.weight(1f)) { Text("Automatic offline episodes"); Text("Download newest episodes to this device", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant) }
                    Switch(checked = device.autoDownload, enabled = !busy, onCheckedChange = { device = device.copy(autoDownload = it) })
                }
                PolicyChoice("Keep on device", deviceRetainOptions, device.retainDownloads, { "$it episodes" }, busy) { device = device.copy(retainDownloads = it) }
                Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                    Column(Modifier.weight(1f)) { Text("Wi-Fi only"); Text("Avoid metered mobile networks", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant) }
                    Switch(checked = device.unmeteredOnly, enabled = !busy, onCheckedChange = { device = device.copy(unmeteredOnly = it) })
                }
            }
        },
        confirmButton = { TextButton(enabled = !busy, onClick = { save(policy, device) }) { Text(if (busy) "Saving…" else "Save") } },
        dismissButton = { TextButton(enabled = !busy, onClick = dismiss) { Text("Cancel") } },
    )
}

@Composable
private fun PolicyChoice(label: String, choices: List<Int>, selected: Int, valueLabel: (Int) -> String, busy: Boolean, select: (Int) -> Unit) {
    var open by remember { mutableStateOf(false) }
    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
        Text(label, Modifier.weight(1f))
        Box {
            TextButton(enabled = !busy, onClick = { open = true }) { Text(valueLabel(selected)) }
            DropdownMenu(expanded = open, onDismissRequest = { open = false }) {
                choices.forEach { value -> DropdownMenuItem(text = { Text(valueLabel(value)) }, onClick = { open = false; select(value) }) }
            }
        }
    }
}

private val retainOptions = listOf(0, 1, 3, 5, 10, 20, 50)
private val playedOptions = listOf(0, 1, 3, 7, 14, 30, 90)
private val deviceRetainOptions = listOf(1, 3, 5, 10)
